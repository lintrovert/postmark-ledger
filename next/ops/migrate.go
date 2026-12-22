// 迁移工具只读源库，备份写入全新目录，不执行恢复或切换操作。
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
)

const (
	catalogFile  = "offices.sqlite"
	mysqlFile    = "postmark.sql"
	manifestFile = "manifest.json"
)

type inventory struct {
	Version int           `json:"version"`
	Catalog *catalogState `json:"catalog,omitempty"`
	MySQL   *mysqlState   `json:"mysql,omitempty"`
}
type catalogState struct {
	Version  int    `json:"schema_version"`
	Offices  int    `json:"offices"`
	Edited   int    `json:"edited"`
	XLSXOnly bool   `json:"xlsx_only"`
	Content  string `json:"content_sha256"`
}
type mysqlState struct {
	Databases int    `json:"databases"`
	Tables    int    `json:"tables"`
	Members   int    `json:"member_stores"`
	Rows      int64  `json:"rows"`
	Counts    string `json:"table_counts_sha256"`
}
type manifest struct {
	Inventory inventory         `json:"inventory"`
	Created   string            `json:"created_utc"`
	SHA256    map[string]string `json:"sha256"`
}
type source struct {
	directory string
	database  string
	mysql     client
}

func regular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}
func dbURI(path, mode string) (string, error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	full = filepath.ToSlash(full)
	if !strings.HasPrefix(full, "/") {
		full = "/" + full
	}
	u := url.URL{Scheme: "file", Path: full, RawQuery: "mode=" + mode}
	if mode == "ro" {
		u.RawQuery += "&_pragma=query_only(1)"
	}
	return u.String(), nil
}
func openOffice(path string) (*sql.DB, error) {
	if !regular(path) {
		return nil, errors.New("名录源文件不存在或不是普通文件")
	}
	link, err := dbURI(path, "ro")
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", link)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// 同时核对目录视图、修订数和逐字索引。输出不包含网点明细或个人记录。
func inspectDirectory(ctx context.Context, path string) (*catalogState, error) {
	db, err := openOffice(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, errors.New("无法只读打开名录")
	}
	defer tx.Rollback()
	var info catalogState
	var check string
	if tx.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&check) != nil || check != "ok" {
		return nil, errors.New("SQLite 完整性检查未通过")
	}
	if tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&info.Version) != nil || info.Version < 11 {
		return nil, errors.New("需要第 11 版或以上、带 FTS5 的名录")
	}
	var base, indexed int
	if tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM offices").Scan(&base) != nil || base == 0 ||
		tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM offices o JOIN office_fts f ON f.rowid=o.rowid").Scan(&indexed) != nil || base != indexed {
		return nil, errors.New("逐字索引缺失或记录数异常")
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,name,region,address,postal_code,revision,edited FROM catalog ORDER BY id")
	if err != nil {
		return nil, errors.New("名录缺少兼容的 catalog 视图")
	}
	defer rows.Close()
	info.XLSXOnly = true
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	for rows.Next() {
		var id, name, region, address, postal string
		var rev int
		var edited bool
		if rows.Scan(&id, &name, &region, &address, &postal, &rev, &edited) != nil {
			return nil, errors.New("无法读取名录字段")
		}
		if !strings.HasPrefix(id, "xls-") || len(id) != 68 {
			info.XLSXOnly = false
		}
		if edited {
			info.Edited++
		}
		info.Offices++
		if err = enc.Encode([]any{id, name, region, address, postal, rev, edited}); err != nil {
			return nil, err
		}
	}
	if rows.Err() != nil || base != info.Offices {
		return nil, errors.New("名录视图与基础网点数量不一致")
	}
	info.Content = hex.EncodeToString(hash.Sum(nil))
	return &info, nil
}

func reserve(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}

// 使用 SQLite 在线备份读取已提交的 WAL 内容，不复制活动数据库及边车文件。
func copyDirectory(ctx context.Context, source, dest string) error {
	db, err := openOffice(source)
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return errors.New("名录连接失败")
	}
	defer conn.Close()
	f, err := reserve(dest)
	if err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	target, err := dbURI(dest, "rw")
	if err != nil {
		return err
	}
	return conn.Raw(func(driver any) error {
		backup, ok := driver.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("当前驱动不支持在线备份")
		}
		handle, err := backup.NewBackup(target)
		if err != nil {
			return errors.New("无法建立 SQLite 快照")
		}
		for more := true; more; {
			if err = ctx.Err(); err != nil {
				break
			}
			more, err = handle.Step(512)
			if err != nil {
				break
			}
		}
		finished := handle.Finish()
		if err != nil || finished != nil {
			return errors.New("SQLite 快照未完成，请确认源库状态后重试")
		}
		return nil
	})
}

// MySQL 客户端只通过受保护的选项文件连接。命令行不包含数据库密码。
type client interface {
	query(context.Context, string) ([]string, error)
	dump(context.Context, []string, io.Writer) error
}
type nativeClient struct{ options string }

func optionsClient(path string) (nativeClient, error) {
	path, err := filepath.Abs(path)
	if err != nil || !regular(path) {
		return nativeClient{}, errors.New("请指定受保护的 MySQL 客户端选项文件")
	}
	info, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nativeClient{}, errors.New("MySQL 选项文件应只允许所有者读取")
	}
	return nativeClient{path}, nil
}
func (c nativeClient) run(ctx context.Context, tool string, args []string, sqlText string, out io.Writer) error {
	cmd := exec.CommandContext(ctx, tool, append([]string{"--defaults-file=" + c.options, "--default-character-set=utf8mb4"}, args...)...)
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	cmd.Stdin = strings.NewReader(sqlText)
	cmd.Env = []string{}
	for _, name := range []string{"PATH", "SystemRoot", "WINDIR", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL"} {
		if v, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s 调用失败，请核对客户端安装和只读账号权限", tool)
	}
	return nil
}
func (c nativeClient) query(ctx context.Context, q string) ([]string, error) {
	var out bytes.Buffer
	err := c.run(ctx, "mysql", []string{"--batch", "--raw", "--skip-column-names", "--connect-timeout=8"},
		"START TRANSACTION READ ONLY;\n"+q+"\nROLLBACK;\n", &out)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSuffix(strings.ReplaceAll(out.String(), "\r\n", "\n"), "\n")
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}
func (c nativeClient) dump(ctx context.Context, schemas []string, out io.Writer) error {
	options := []string{"--single-transaction", "--quick", "--skip-lock-tables", "--skip-add-drop-table", "--skip-add-locks", "--skip-disable-keys",
		"--no-tablespaces", "--hex-blob", "--set-gtid-purged=OFF", "--triggers", "--databases"}
	return c.run(ctx, "mysqldump", append(options, schemas...), "", out)
}

var safeDB = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
var userID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var applicationTable = regexp.MustCompile(`^(?:u_[a-z2-7]{26}_)?(?:admin_|qsl_|postmark_)[a-z0-9_]+$`)

func inspectMySQL(ctx context.Context, c client, root string) (*mysqlState, []string, error) {
	if !safeDB.MatchString(root) || strings.HasPrefix(root, "postmark_u_") {
		return nil, nil, errors.New("请指定独立的求戳信平台库名")
	}
	members, err := c.query(ctx, "SELECT id,database_name FROM `"+root+"`.qsl_platform_users WHERE database_name IS NOT NULL AND database_name<>'' ORDER BY id;")
	if err != nil {
		return nil, nil, err
	}
	names := []string{root}
	required := map[string]bool{}
	for _, t := range []string{"qsl_admin_accounts", "qsl_platform_users", "postmark_letters", "postmark_pool_items", "postmark_atlas_shared"} {
		required[root+"."+t] = true
	}
	for _, row := range members {
		id, db, ok := strings.Cut(row, "\t")
		if !ok || !userID.MatchString(id) {
			return nil, nil, errors.New("成员记录格式异常")
		}
		var prefix string
		switch db {
		case "member_" + id:
			raw, _ := hex.DecodeString(id)
			prefix = root + ".u_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)) + "_"
		case "postmark_u_" + id:
			names = append(names, db)
			prefix = db + "."
		default:
			return nil, nil, errors.New("成员库归属与账号编号不匹配，已中止")
		}
		for _, table := range []string{"qsl_admin_accounts", "postmark_letters", "postmark_pool_items"} {
			required[prefix+table] = true
		}
	}
	rows, err := c.query(ctx, "SELECT TABLE_SCHEMA,TABLE_NAME,ENGINE FROM information_schema.tables WHERE TABLE_SCHEMA IN ('"+strings.Join(names, "','")+"') ORDER BY TABLE_SCHEMA,TABLE_NAME;")
	if err != nil {
		return nil, nil, err
	}
	allowed := map[string]bool{}
	for _, db := range names {
		allowed[db] = true
	}
	var tables []string
	for _, row := range rows {
		cols := strings.Split(row, "\t")
		if len(cols) != 3 || !allowed[cols[0]] || !applicationTable.MatchString(cols[1]) || cols[2] != "InnoDB" {
			return nil, nil, errors.New("发现混用的表、视图或非 InnoDB 表，请先人工核对迁移范围")
		}
		key := cols[0] + "." + cols[1]
		delete(required, key)
		tables = append(tables, key)
	}
	if len(required) != 0 {
		return nil, nil, errors.New("平台或成员的必需表缺失，或只读账号权限不足")
	}
	sort.Strings(tables)
	var checks strings.Builder
	for _, key := range tables {
		db, table, _ := strings.Cut(key, ".")
		fmt.Fprintf(&checks, "SELECT COUNT(*) FROM `%s`.`%s`;\n", db, table)
	}
	counts, err := c.query(ctx, checks.String())
	if err != nil || len(counts) != len(tables) {
		return nil, nil, errors.New("无法逐表核对 MySQL 行数")
	}
	info := &mysqlState{Databases: len(names), Tables: len(tables), Members: len(members)}
	hash := sha256.New()
	for i, s := range counts {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n < 0 {
			return nil, nil, errors.New("行数核对失败")
		}
		info.Rows += n
		fmt.Fprintf(hash, "%s\t%d\n", tables[i], n)
	}
	info.Counts = hex.EncodeToString(hash.Sum(nil))
	return info, names, nil
}

func inspect(ctx context.Context, src source) (inventory, []string, error) {
	report := inventory{Version: 1}
	var err error
	var names []string
	if src.directory == "" && src.mysql == nil {
		return report, nil, errors.New("至少指定一个名录或 MySQL 数据源")
	}
	if src.directory != "" {
		report.Catalog, err = inspectDirectory(ctx, src.directory)
		if err != nil {
			return report, nil, err
		}
	}
	if src.mysql != nil {
		report.MySQL, names, err = inspectMySQL(ctx, src.mysql, src.database)
	}
	return report, names, err
}

func digest(path string) (string, error) {
	if !regular(path) {
		return "", errors.New("文件不存在或包含链接")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil || n == 0 {
		return "", errors.New("备份为空或无法读取")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func outsideRepository(dir string) bool {
	cursor, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	for {
		if _, err = os.Lstat(filepath.Join(cursor, ".git")); err == nil {
			return false
		}
		next := filepath.Dir(cursor)
		if next == cursor {
			return true
		}
		cursor = next
	}
}
func snapshot(ctx context.Context, src source, dir string) (inventory, error) {
	if dir == "" || !outsideRepository(dir) {
		return inventory{}, errors.New("备份必须使用代码仓库外的新目录")
	}
	before, schemas, err := inspect(ctx, src)
	if err != nil {
		return before, err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return before, errors.New("无法新建受保护的备份目录，已有目录不会覆盖")
	}
	info := manifest{Inventory: before, Created: time.Now().UTC().Format(time.RFC3339), SHA256: map[string]string{}}
	if before.Catalog != nil {
		file := filepath.Join(dir, catalogFile)
		if err = copyDirectory(ctx, src.directory, file); err != nil {
			return before, err
		}
		copied, err := inspectDirectory(ctx, file)
		if err != nil || !reflect.DeepEqual(copied, before.Catalog) {
			return before, errors.New("名录快照和原始清单不符，暂停写入后再备份")
		}
		info.SHA256[catalogFile], err = digest(file)
		if err != nil {
			return before, err
		}
	}
	if before.MySQL != nil {
		file := filepath.Join(dir, mysqlFile)
		f, err := reserve(file)
		if err != nil {
			return before, err
		}
		dumpErr := src.mysql.dump(ctx, schemas, f)
		closed := errors.Join(f.Sync(), f.Close())
		if dumpErr != nil {
			return before, dumpErr
		}
		if closed != nil {
			return before, closed
		}
		info.SHA256[mysqlFile], err = digest(file)
		if err != nil {
			return before, err
		}
	}
	after, _, err := inspect(ctx, src)
	if err != nil || !reflect.DeepEqual(before, after) {
		return before, errors.New("备份期间数据清单发生变更，未生成有效清单，请停写后重试")
	}
	path := filepath.Join(dir, manifestFile)
	f, err := reserve(path)
	if err != nil {
		return before, err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err = errors.Join(enc.Encode(info), f.Sync(), f.Close()); err != nil {
		return before, err
	}
	return verify(ctx, dir)
}
func verify(ctx context.Context, dir string) (inventory, error) {
	var info manifest
	path := filepath.Join(dir, manifestFile)
	if dir == "" || !regular(path) {
		return inventory{}, errors.New("未找到完成的备份清单")
	}
	file, err := os.Open(path)
	if err != nil {
		return inventory{}, err
	}
	defer file.Close()
	dec := json.NewDecoder(io.LimitReader(file, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&info) != nil || dec.Decode(new(any)) != io.EOF || info.Inventory.Version != 1 || info.Created == "" ||
		info.Inventory.Catalog == nil && info.Inventory.MySQL == nil {
		return inventory{}, errors.New("清单格式不完整")
	}
	expected := []string{}
	if info.Inventory.Catalog != nil {
		expected = append(expected, catalogFile)
	}
	if info.Inventory.MySQL != nil {
		expected = append(expected, mysqlFile)
	}
	if len(expected) != len(info.SHA256) {
		return inventory{}, errors.New("清单中的文件列表不完整")
	}
	for _, name := range expected {
		sum, err := digest(filepath.Join(dir, name))
		if err != nil || info.SHA256[name] != sum {
			return inventory{}, fmt.Errorf("%s 文件校验失败", name)
		}
	}
	if info.Inventory.Catalog != nil {
		current, err := inspectDirectory(ctx, filepath.Join(dir, catalogFile))
		if err != nil || !reflect.DeepEqual(current, info.Inventory.Catalog) {
			return inventory{}, errors.New("SQLite 快照内容与备份清单不符")
		}
	}
	return info.Inventory, nil
}
func run(ctx context.Context, task string, src source, dir string) (inventory, error) {
	switch task {
	case "preflight":
		report, _, err := inspect(ctx, src)
		return report, err
	case "backup":
		return snapshot(ctx, src, dir)
	case "verify":
		if src.directory != "" || src.mysql != nil {
			return inventory{}, errors.New("verify 仅读取备份目录，目标数据核对请使用 compare")
		}
		return verify(ctx, dir)
	case "compare":
		expected, err := verify(ctx, dir)
		if err != nil {
			return inventory{}, err
		}
		got, _, err := inspect(ctx, src)
		if err != nil {
			return inventory{}, err
		}
		if !reflect.DeepEqual(got, expected) {
			return inventory{}, errors.New("目标名录内容或 MySQL 逐表行数与清单不符，请勿切换流量")
		}
		return got, nil
	default:
		return inventory{}, errors.New("仅支持 preflight、backup、verify 和 compare")
	}
}

func main() {
	task := flag.String("task", "preflight", "preflight 只读预检，backup 新建备份，verify 校验文件，compare 核对恢复结果")
	directory := flag.String("catalog", "", "SQLite 名录路径")
	config := flag.String("mysql-options", "", "MySQL 客户端专用选项文件路径")
	database := flag.String("database", "", "求戳信平台主库名")
	dir := flag.String("dir", "", "备份目录，创建时必须不存在且位于代码仓库外")
	flag.Parse()
	if flag.NArg() != 0 || (*database == "") != (*config == "") {
		fmt.Fprintln(os.Stderr, "请同时指定 -mysql-options 和 -database，勿在命令行填写凭据。")
		os.Exit(2)
	}
	src := source{directory: *directory, database: *database}
	if *config != "" {
		c, err := optionsClient(*config)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		src.mysql = c
	}
	report, err := run(context.Background(), *task, src, *dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "未完成。", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)
}
