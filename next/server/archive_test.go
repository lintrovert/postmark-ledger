package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveEncryptedRoundTrip(t *testing.T) {
	t.Setenv("POSTRACE_SCHEMA_DIR", "../../database")
	t.Setenv("POSTRACE_SITE_HOST", "")
	src, _ := isolatedMariaTarget(t)
	other, dsn := isolatedPostgres(t)
	ctx := context.Background()
	target := targetFromTestPG(t, dsn)
	dir := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pass := "internal-test-only-" + sessionToken()
	username := "owner"
	password := "FakePassword008!"
	root := strings.Repeat("8", 64)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	check(err)
	_, err = src.Exec("INSERT INTO qsl_admin_accounts(install_version,password_hash,auth_version) VALUES(?,?,?)", root, string(hash), sessionToken())
	check(err)
	_, err = src.Exec("INSERT INTO qsl_platform_settings(id) VALUES(1)")
	check(err)
	_, err = src.Exec(preferencesDDL)
	check(err)
	s := newMySQLServer(src, username, root)
	defer s.Close()
	admin := coreLogin(t, s, username, password)
	coreRequest(t, s, admin, "POST", "/api/stamp-book", `{"entry":{"type":"wish","region":"本机合成市","stamp_name":"流云风景","state":"wanted"}}`, 200)
	active := filepath.Join(dir, "active.sqlite")
	office, err := sql.Open("sqlite", active)
	check(err)
	defer office.Close()
	_, err = office.Exec("PRAGMA journal_mode=WAL; CREATE TABLE example(id integer PRIMARY KEY); INSERT INTO example VALUES(851)")
	check(err)
	saved := filepath.Join(dir, "offices.sqlite")
	check(archiveOffice(ctx, active, saved))
	conf := filepath.Join(dir, "settings")
	check(os.WriteFile(conf, []byte("SYNTHETIC=only"), 0600))
	var b bytes.Buffer
	check(writeArchive(ctx, src, &b, pass, map[string]string{"POSTRACE_ROOT_VERSION": root}, map[string]string{"offices.sqlite": saved, "site.env": conf}))
	raw := b.Bytes()
	if bytes.Contains(raw, []byte("本机合成市")) || bytes.Contains(raw, []byte("SYNTHETIC")) || bytes.Contains(raw, []byte(root)) {
		t.Fatal("未加密归档")
	}
	verify := func(data []byte, password string) error {
		return readArchive(ctx, bytes.NewReader(data), password, nil, "", "")
	}
	check(verify(raw, pass))
	broken := bytes.Clone(raw)
	broken[len(broken)-23] ^= 8
	if verify(broken, pass) == nil || verify(raw, pass+"wrong") == nil || verify(raw[:len(raw)-7], pass) == nil {
		t.Fatal("不应接受无效归档")
	}
	restore := filepath.Join(dir, "recovered")
	if e := readArchive(ctx, bytes.NewReader(raw), pass, other, target.Name+"_other", restore); e == nil {
		t.Fatal("应拒绝错误库名")
	}
	check(readArchive(ctx, bytes.NewReader(raw), pass, other, target.Name, restore))
	if e := readArchive(ctx, bytes.NewReader(raw), pass, other, target.Name, restore+"-second"); !errors.Is(e, installNotEmpty) {
		t.Fatal("应拒绝非空库", e)
	}
	content, err := os.ReadFile(filepath.Join(restore, "site.env"))
	check(err)
	if string(content) != "SYNTHETIC=only" {
		t.Fatal("配置恢复失败")
	}
	catalog, err := sql.Open("sqlite", filepath.Join(restore, "offices.sqlite"))
	check(err)
	defer catalog.Close()
	var num int
	check(catalog.QueryRow("SELECT id FROM example").Scan(&num))
	if num != 851 {
		t.Fatal("缺少 WAL 中记录")
	}
	next := newMySQLServer(other, username, root)
	defer next.Close()
	coreRequest(t, next, admin, "GET", "/api/account", "", 401)
	current := coreLogin(t, next, username, password)
	got, _ := coreRequest(t, next, current, "GET", "/api/stamp-book", "", 200)
	if len(got["records"].([]any)) != 1 {
		t.Fatal("缺少个人收藏")
	}
}
func TestArchiveGuards(t *testing.T) {
	a := archiveOptions{Action: "keygen", Key: filepath.Join(t.TempDir(), "one.key")}
	if a.run() != nil || !errors.Is(a.run(), os.ErrExist) {
		t.Fatal("密钥文件不能覆盖")
	}
	if _, e := (archiveHeader{Format: "fake"}).plan(); e == nil {
		t.Fatal("错误格式")
	}
}
