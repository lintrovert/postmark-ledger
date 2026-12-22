package main

import (
	"context"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleDirectory(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA user_version=11; PRAGMA journal_mode=WAL;
        CREATE TABLE offices(id TEXT PRIMARY KEY,name TEXT,region TEXT,address TEXT,postal_code TEXT,revision INT,edited INT);
        CREATE VIEW catalog AS SELECT * FROM offices;
        CREATE VIRTUAL TABLE office_fts USING fts5(body,postal);
        INSERT INTO offices VALUES('synthetic-1','测试邮局','示例市','示例市测试路1号','000001',1,1);
        INSERT INTO office_fts(rowid,body,postal) VALUES(1,'测 试 邮 局','000001');`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestOpsSQLiteWAL(t *testing.T) {
	dir := t.TempDir()
	sourceFile := filepath.Join(dir, "合成 样例.sqlite")
	db := sampleDirectory(t, sourceFile)
	if !regular(sourceFile + "-wal") {
		t.Fatal("测试缺少 WAL 数据")
	}
	src := source{directory: sourceFile}
	target := filepath.Join(dir, "快照")
	ctx := context.Background()
	got, err := run(ctx, "preflight", src, "")
	if err != nil || got.Catalog.Offices != 1 || got.Catalog.Edited != 1 || got.Catalog.XLSXOnly {
		t.Fatalf("预检失败 %+v %v", got, err)
	}
	before, err := digest(sourceFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = run(ctx, "backup", src, target); err != nil {
		t.Fatal(err)
	}
	after, _ := digest(sourceFile)
	if before != after {
		t.Fatal("不应改写 SQLite 源文件")
	}
	if _, err = run(ctx, "backup", src, target); err == nil {
		t.Fatal("不应覆盖旧备份")
	}
	if _, err = run(ctx, "verify", source{}, target); err != nil {
		t.Fatal(err)
	}
	if _, err = run(ctx, "compare", source{directory: filepath.Join(target, catalogFile)}, target); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE offices SET name='更改名称但不改变行数'"); err != nil {
		t.Fatal(err)
	}
	if _, err = run(ctx, "compare", src, target); err == nil {
		t.Fatal("应检测名录内容变化")
	}
	if err = os.WriteFile(filepath.Join(target, catalogFile), []byte("损坏样本"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = run(ctx, "verify", source{}, target); err == nil {
		t.Fatal("应检测快照文件损坏")
	}
}

type fakeMySQL struct {
	rows                     string
	invalid, missing, broken bool
	calls                    int
}

func (f *fakeMySQL) query(_ context.Context, q string) ([]string, error) {
	f.calls++
	if !strings.HasPrefix(q, "SELECT ") || strings.Contains(q, "DROP ") || strings.Contains(q, "UPDATE ") {
		return nil, errors.New("仅允许只读检查")
	}
	id := strings.Repeat("1", 32)
	tenant := strings.Repeat("2", 32)
	if strings.Contains(q, "FROM `site`.qsl_platform_users") {
		if f.invalid {
			return []string{id + "\tother_app"}, nil
		}
		return []string{id + "\tmember_" + id, tenant + "\tpostmark_u_" + tenant}, nil
	}
	if strings.Contains(q, "information_schema.tables") {
		data, _ := hex.DecodeString(id)
		prefix := "u_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(data)) + "_"
		tables := []string{"site\tqsl_platform_users\tInnoDB", "site\tpostmark_atlas_shared\tInnoDB"}
		for _, name := range []string{"qsl_admin_accounts", "postmark_letters", "postmark_pool_items"} {
			tables = append(tables, "site\t"+name+"\tInnoDB", "site\t"+prefix+name+"\tInnoDB", "postmark_u_"+tenant+"\t"+name+"\tInnoDB")
		}
		if f.missing {
			tables = tables[:len(tables)-1]
		}
		return tables, nil
	}
	rows := []string{}
	for i := 0; i < strings.Count(q, "SELECT COUNT(*)"); i++ {
		rows = append(rows, f.rows)
	}
	return rows, nil
}
func (f *fakeMySQL) dump(_ context.Context, names []string, out io.Writer) error {
	if f.broken || len(names) != 2 || names[0] != "site" || names[1] != "postmark_u_"+strings.Repeat("2", 32) {
		return errors.New("拒绝写入不完整的模拟备份")
	}
	_, err := io.WriteString(out, "-- 合成 SQL\nCREATE TABLE sample(id INT);\n")
	return err
}

func TestOpsMySQLMock(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	fake := &fakeMySQL{rows: "3"}
	src := source{database: "site", mysql: fake}
	report, err := run(ctx, "preflight", src, "")
	if err != nil || report.MySQL.Databases != 2 || report.MySQL.Members != 2 || report.MySQL.Tables != 11 || report.MySQL.Rows != 33 {
		t.Fatalf("模拟成员检查错误 %+v %v", report.MySQL, err)
	}
	backup := filepath.Join(dir, "offline")
	if _, err = run(ctx, "backup", src, backup); err != nil {
		t.Fatal(err)
	}
	before := fake.calls
	if _, err = run(ctx, "verify", source{}, backup); err != nil || fake.calls != before {
		t.Fatal("离线校验不得连接数据库")
	}
	if _, err = run(ctx, "compare", src, backup); err != nil {
		t.Fatal(err)
	}
	fake.rows = "4"
	if _, err = run(ctx, "compare", src, backup); err == nil {
		t.Fatal("应检测恢复后的逐表行数差异")
	}
	fake.missing = true
	if _, err = run(ctx, "preflight", src, ""); err == nil {
		t.Fatal("成员库缺失必需表须中止")
	}
	fake.missing = false
	fake.invalid = true
	if _, err = run(ctx, "preflight", src, ""); err == nil {
		t.Fatal("不应带出无关成员库")
	}
	fake.invalid = false
	fake.broken = true
	incomplete := filepath.Join(dir, "broken")
	if _, err = run(ctx, "backup", src, incomplete); err == nil || regular(filepath.Join(incomplete, manifestFile)) {
		t.Fatal("备份中断不应留下成功清单")
	}
	if err = os.Mkdir(filepath.Join(dir, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if outsideRepository(filepath.Join(dir, "backup")) {
		t.Fatal("备份目录不能写在仓库内")
	}
}
