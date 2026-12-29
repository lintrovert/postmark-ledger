package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

// CLI 专用。归档中只存表描述和数据，没有可执行 SQL 或任意输出路径。
type archiveOptions struct {
	Action, File, Key, Output, Confirm, Config string
}
type archiveHeader struct {
	Format, Edition, Version string
	Prefixes                 []string
	Tables                   []copyTable
	Files                    []string
}
type archiveExtra struct {
	Name string
	Size int64
}

var archiveInvalid = errors.New("备份不完整或与当前发行版不符")

func archiveFlags() *archiveOptions {
	a := &archiveOptions{}
	flag.StringVar(&a.Action, "archive", "", "离线整站备份操作 keygen / backup / verify / restore")
	flag.StringVar(&a.File, "archive-file", "", "加密归档绝对路径")
	flag.StringVar(&a.Key, "archive-key", "", "独立备份密钥文件绝对路径")
	flag.StringVar(&a.Output, "restore-dir", "", "恢复资料的新建私有目录，不能已存在")
	flag.StringVar(&a.Confirm, "confirm-database", "", "确认恢复到此空数据库")
	flag.StringVar(&a.Config, "archive-config", "", "可选，额外封存的站点配置文件")
	return a
}
func safeReadFile(path string, maxSize int64) (*os.File, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(path) || !fi.Mode().IsRegular() || fi.Size() > maxSize {
		return nil, archiveInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if info, e := f.Stat(); e != nil || !os.SameFile(info, fi) {
		f.Close()
		return nil, archiveInvalid
	}
	return f, nil
}
func newPrivateFile(path string, write func(*os.File) error) error {
	if !filepath.IsAbs(path) {
		return archiveInvalid
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			_ = os.Remove(path)
		}
	}()
	if err = write(f); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}
func (a archiveOptions) run() error {
	if a.Action == "keygen" {
		return newPrivateFile(a.Key, func(f *os.File) error {
			var raw [32]byte
			if _, err := rand.Read(raw[:]); err != nil {
				return err
			}
			_, err := fmt.Fprintln(f, base64.StdEncoding.EncodeToString(raw[:]))
			return err
		})
	}
	secret, err := safeReadFile(a.Key, 128)
	if err != nil {
		return err
	}
	defer secret.Close()
	if info, e := secret.Stat(); e != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return archiveInvalid
	}
	raw, err := io.ReadAll(secret)
	if err != nil {
		return err
	}
	pass := strings.TrimSpace(string(raw))
	if b, e := base64.StdEncoding.DecodeString(pass); e != nil || len(b) != 32 {
		return archiveInvalid
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	switch a.Action {
	case "backup":
		s, e := openBusiness("")
		if e != nil {
			return e
		}
		defer s.Close()
		settings := map[string]string{"POSTMARK_ROOT_USERNAME": s.rootUsername, "POSTMARK_ROOT_VERSION": s.rootVersion}
		for _, name := range []string{"POSTMARK_SITE_HOST", "POSTMARK_SITE_NAME", "POSTMARK_AI_MASTER_KEY"} {
			if x := os.Getenv(name); x != "" {
				settings[name] = x
			}
		}
		extra := map[string]string{}
		if a.Config != "" {
			extra["site.env"] = a.Config
		}
		if ref := os.Getenv("POSTMARK_GUIDE_REFERENCES"); ref != "" {
			extra["references.json"] = ref
		}
		if path := os.Getenv("POSTMARK_OFFICES_DB"); path != "" {
			dir, e := os.MkdirTemp(filepath.Dir(a.File), ".postmark-catalog-")
			if e != nil {
				return e
			}
			defer os.RemoveAll(dir)
			dest := filepath.Join(dir, "offices.sqlite")
			if e = archiveOffice(ctx, path, dest); e != nil {
				return e
			}
			extra["offices.sqlite"] = dest
		}
		return newPrivateFile(a.File, func(out *os.File) error { return writeArchive(ctx, s.accounts, out, pass, settings, extra) })
	case "restore", "verify":
		f, e := safeReadFile(a.File, 1<<42)
		if e != nil {
			return e
		}
		defer f.Close()
		if e = readArchive(ctx, f, pass, nil, "", ""); e != nil {
			return e
		}
		if a.Action == "verify" {
			log.Print("加密归档、文件和表摘要核验通过。")
			return nil
		}
		if !filepath.IsAbs(a.Output) || a.Confirm == "" || filepath.Clean(a.Output) == filepath.Dir(filepath.Clean(a.Output)) {
			return archiveInvalid
		}
		if _, e = os.Lstat(a.Output); !os.IsNotExist(e) {
			return os.ErrExist
		}
		if _, e = f.Seek(0, io.SeekStart); e != nil {
			return e
		}
		var db *sql.DB
		switch os.Getenv("POSTMARK_RESTORE_DRIVER") {
		case "mysql", "mariadb":
			db, e = configuredDatabase(os.Getenv("POSTMARK_RESTORE_DSN"))
		case "postgresql":
			db, e = openPostgres(os.Getenv("POSTMARK_RESTORE_DSN"))
		default:
			return archiveInvalid
		}
		if e != nil {
			return e
		}
		defer db.Close()
		if e = readArchive(ctx, f, pass, db, a.Confirm, a.Output); e != nil {
			return e
		}
		log.Print("已在独立目标恢复并比对，未修改运行配置。请保护解密后的资料。")
		return nil
	}
	return archiveInvalid
}

func archiveOffice(ctx context.Context, path, dest string) error {
	if st, e := os.Lstat(path); e != nil || !st.Mode().IsRegular() || !filepath.IsAbs(path) {
		return archiveInvalid
	}
	src := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		src = "/" + src
	}
	u := url.URL{Scheme: "file", Path: src, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err = db.ExecContext(ctx, "VACUUM INTO ?", dest); err != nil {
		return err
	}
	return checkOfficeFile(ctx, dest)
}
func checkOfficeFile(ctx context.Context, path string) error {
	src := filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		src = "/" + src
	}
	u := url.URL{Scheme: "file", Path: src, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	var ok string
	if err = db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&ok); err != nil || ok != "ok" {
		return archiveInvalid
	}
	return nil
}

func writeArchive(ctx context.Context, db *sql.DB, out io.Writer, pass string, settings, files map[string]string) error {
	src, done, err := utcConnection(ctx, db)
	if err != nil {
		return err
	}
	defer done()
	tx, err := src.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	plan, err := makeDatabasePlan(ctx, tx, isPostgres(db))
	if err != nil {
		return err
	}
	recipient, err := age.NewScryptRecipient(pass)
	if err != nil {
		return err
	}
	cipher, err := age.Encrypt(out, recipient)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(cipher)
	h := archiveHeader{Format: "postmark-archive-v1", Edition: hota.Edition, Version: hota.Version, Prefixes: plan.prefixes, Tables: append([]copyTable{}, plan.tables...)}
	for i := range h.Tables {
		h.Tables[i].Source = ""
	}
	for k := range files {
		h.Files = append(h.Files, k)
	}
	slices.Sort(h.Files)
	if err = enc.Encode(h); err != nil {
		return err
	}
	if err = enc.Encode(settings); err != nil {
		return err
	}
	for _, table := range plan.tables {
		cols, e := columnNames(ctx, tx, table.Source)
		if e != nil {
			return e
		}
		slices.Sort(cols)
		if e = enc.Encode(cols); e != nil {
			return e
		}
		seal, e := readCopyTable(ctx, tx, isPostgres(db), table, cols, nil, func(row []any) error {
			data := make([][]byte, len(row))
			for i, v := range row {
				switch z := v.(type) {
				case nil:
				case []byte:
					data[i] = z
				case time.Time:
					data[i] = []byte(dbTime(z))
				default:
					data[i] = []byte(fmt.Sprint(z))
				}
			}
			return enc.Encode(data)
		})
		if e != nil {
			return e
		}
		if e = enc.Encode(seal.digest); e != nil {
			return e
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, name := range h.Files {
		if err = addArchiveFile(enc, name, files[name]); err != nil {
			return err
		}
	}
	if err = enc.Encode("complete"); err != nil {
		return err
	}
	return cipher.Close()
}

func addArchiveFile(enc *json.Encoder, name, path string) error {
	limit := int64(16 << 20)
	if name == "offices.sqlite" {
		limit = 64 << 30
	}
	f, err := safeReadFile(path, limit)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if err = enc.Encode(archiveExtra{name, info.Size()}); err != nil {
		return err
	}
	hash := sha256.New()
	buf := make([]byte, 128<<10)
	for left := info.Size(); left > 0; {
		n, e := io.ReadFull(f, buf[:min(int64(len(buf)), left)])
		if e != nil {
			return e
		}
		hash.Write(buf[:n])
		if err = enc.Encode(buf[:n]); err != nil {
			return err
		}
		left -= int64(n)
	}
	if n, e := f.Read(buf[:1]); n != 0 || e != io.EOF {
		return copyChanged
	}
	return enc.Encode(hash.Sum(nil))
}
