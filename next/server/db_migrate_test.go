package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func targetFromTestPG(t *testing.T, dsn string) databaseTarget {
	t.Helper()
	u, e := url.Parse(dsn)
	if e != nil {
		t.Fatal(e)
	}
	port, _ := strconv.Atoi(u.Port())
	pass, _ := u.User.Password()
	return databaseTarget{Driver: "postgresql", Host: u.Hostname(), Port: port, Username: u.User.Username(), Password: pass, Name: strings.TrimPrefix(u.Path, "/")}
}
func TestDatabaseVaultAndValidation(t *testing.T) {
	v := databaseVault{dir: filepath.Join(t.TempDir(), "db")}
	cfg := databaseProfile{Target: databaseTarget{Driver: "postgresql", Host: "127.0.0.1", Port: 5432, Username: "test", Name: "app", Password: "示例密码A?@/#%9"}, Root: "admin", Version: sessionToken()}
	t.Setenv("POSTRACE_ROOT_VERSION", "")
	if err := v.preflight(); err != nil {
		t.Fatal(err)
	}
	if err := v.save(cfg, true); err != nil {
		t.Fatal(err)
	}
	if err := v.save(cfg, true); err == nil {
		t.Fatal("不能重复覆盖")
	}
	loaded, err := v.load()
	if err != nil || loaded != cfg {
		t.Fatal("配置未正确恢复")
	}
	raw, _ := v.read("active.bin")
	if bytes.Contains(raw, []byte(cfg.Target.Password)) {
		t.Fatal("配置泄露明文密码")
	}
	raw[len(raw)-1] ^= 1
	if err = v.writeFile("active.bin", raw); err != nil {
		t.Fatal(err)
	}
	if _, err = v.load(); !errors.Is(err, dbStorageError) {
		t.Fatal("不能接受损坏的配置")
	}
	for _, host := range []string{"", "host?a=b", "localhost:80", "/tmp/mysql.sock", "tcp(untrusted)", "bad.name,foo", "0.0.0.0", "169.254.169.254", "a/user", "foo#bad"} {
		target := cfg.Target
		target.Host = host
		if target.validate() == nil {
			t.Fatal("不应接受主机", host)
		}
	}
	external := cfg.Target
	external.Host = "db.example.invalid"
	if validateTarget(&external, false) == nil {
		t.Fatal("公网明文需单独确认")
	}
	external.TLS = true
	if err = validateTarget(&external, false); err != nil {
		t.Fatal(err)
	}
	if n, e := tableDefinitions(); e != nil || len(n) < 50 {
		t.Fatal("迁移表集无效", len(n), e)
	}
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	member := coreLogin(t, s, "demo", "Demo1234!")
	coreRequest(t, s, nil, "GET", "/api/database", "", 401)
	coreRequest(t, s, member, "GET", "/api/database", "", 403)
	coreRequest(t, s, admin, "POST", "/api/database", `{"action":"test"}`, 403)
	coreRequest(t, s, member, "GET", "/api/database/progress?job=invalid", "", 403)
}

func databaseCall(t *testing.T, s *Server, cookie *http.Cookie, route string, body any, code int) map[string]any {
	t.Helper()
	blob, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "http://127.0.0.1:8091/api/"+route, bytes.NewReader(blob))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:8091")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != code {
		t.Fatalf("%s 预期 %d，实际 %d %s", route, code, w.Code, w.Body)
	}
	var reply struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	return reply.Data
}

func TestDatabaseInstaller(t *testing.T) {
	_, dsn := isolatedPostgres(t)
	target := targetFromTestPG(t, dsn)
	for _, name := range []string{"POSTRACE_SITE_HOST", "POSTRACE_ROOT_VERSION", "POSTRACE_MYSQL_DSN", "POSTRACE_POSTGRES_DSN", "POSTRACE_ROOT_USERNAME", "POSTRACE_SMTP_ADDR"} {
		t.Setenv(name, "")
	}
	root := t.TempDir()
	web := filepath.Join(root, "web")
	t.Setenv("POSTRACE_DB_DIR", filepath.Join(root, "private"))
	os.MkdirAll(filepath.Join(web, "assets"), 0700)
	os.WriteFile(filepath.Join(web, "index.html"), []byte("fixture"), 0600)
	v := environmentVault(web)
	done := make(chan struct{})
	token := sessionToken()
	s, closeServer, err := databaseSetup(web, token, v, done)
	if err != nil {
		t.Fatal(err)
	}
	defer closeServer()
	in := setupInput{Action: "test", Target: target, Token: "bad"}
	databaseCall(t, s, nil, "setup", in, 403)
	in.Token = token
	databaseCall(t, s, nil, "setup", in, 200)
	in.Action = "install"
	in.Username = "admin"
	in.Password = "LocalFixture123!"
	databaseCall(t, s, nil, "setup", in, 422)
	in.Confirm = in.Password
	databaseCall(t, s, nil, "setup", in, 200)
	databaseCall(t, s, nil, "setup", in, 409)
	if _, _, err = databaseSetup(web, token, v, done); err == nil {
		t.Fatal("已有站点不得重复安装")
	}
	live, err := openBusiness(web)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	admin := coreLogin(t, live, in.Username, in.Password)
	data, _ := coreRequest(t, live, admin, "GET", "/api/database", "", 200)
	raw, _ := json.Marshal(data)
	if bytes.Contains(raw, []byte(target.Password)) || bytes.Contains(raw, []byte(target.Username)) || bytes.Contains(raw, []byte(in.Password)) {
		t.Fatal("数据库配置接口泄露敏感字段")
	}
}

func TestDatabaseRoundTrip(t *testing.T) {
	t.Setenv("POSTRACE_SCHEMA_DIR", "../../database")
	for _, name := range []string{"POSTRACE_ROOT_VERSION", "POSTRACE_SITE_HOST", "POSTRACE_SMTP_ADDR", "POSTRACE_MYSQL_DSN", "POSTRACE_POSTGRES_DSN", "POSTRACE_DB_CA_FILE"} {
		t.Setenv(name, "")
	}
	t.Setenv("POSTRACE_DB_DIR", filepath.Join(t.TempDir(), "runtime"))
	src, old := isolatedMariaTarget(t)
	pgdb, dsn := isolatedPostgres(t)
	pg := targetFromTestPG(t, dsn)
	cfg := pgInstallOptions()
	exec := func(db *sql.DB, q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	hashed, _ := bcrypt.GenerateFromPassword([]byte(cfg.password), bcrypt.MinCost)
	exec(src, "INSERT INTO qsl_admin_accounts(install_version,password_hash,auth_version) VALUES(?,?,?)", cfg.version, string(hashed), sessionToken())
	exec(src, "INSERT INTO qsl_platform_settings(id) VALUES(1)")
	exec(src, preferencesDDL)
	exec(src, "CREATE DATABASE return_test CHARACTER SET utf8mb4")
	back := old
	back.Driver = "mysql"
	back.Name = "return_test"
	s := newMySQLServer(src, cfg.username, cfg.version)
	s.data.vault = environmentVault("")
	s.data.address = old.address()
	defer s.Close()
	a := letterClient{t: t, server: s}
	a.login(cfg.username, cfg.password)
	coreMemberLifecycle(t, s, a.cookie)
	user := coreLogin(t, s, "testmember", "Sample123!")
	legacyID := strings.Repeat("a", 32)
	separate := "postmark_u_" + legacyID
	exec(src, "CREATE DATABASE "+quoteTable(separate)+" CHARACTER SET utf8mb4")
	for _, name := range []string{"qsl_admin_accounts", "qsl_owner_settings", "admin_sessions", "admin_session_details", "admin_login_attempts", "admin_security_events", "admin_email_verifications"} {
		exec(src, "CREATE TABLE "+quoteTable(separate)+"."+quoteTable(name)+" LIKE "+quoteTable(name))
	}
	legacyVersion := strings.Repeat("b", 64)
	exec(src, "INSERT INTO "+quoteTable(separate)+".qsl_admin_accounts(install_version,password_hash,auth_version) VALUES(?,?,?)", legacyVersion, string(hashed), sessionToken())
	exec(src, "INSERT INTO "+quoteTable(separate)+".qsl_owner_settings(id,return_address) VALUES(1,?)", "历史成员回邮")
	exec(src, "INSERT INTO qsl_platform_users(id,username,password_hash,status,database_name,install_version,created_at) VALUES(?,?,?,'active',?,?,CURRENT_TIMESTAMP)", legacyID, "oldmember", string(hashed), separate, legacyVersion)
	legacyCookie := coreLogin(t, s, "oldmember", cfg.password)
	var r map[string]any
	a.call("POST", "letters", letterSample(), 201, &r)
	var original int64
	if e := src.QueryRow("SELECT id FROM postmark_letters LIMIT 1").Scan(&original); e != nil {
		t.Fatal(e)
	}
	exec(src, "ALTER TABLE postmark_letters AUTO_INCREMENT=175")
	photo := []byte{0, 248, 255, 1, 0, 34, 88, 33}
	exec(src, "INSERT INTO postmark_images(letter_id,image_data,thumbnail,width,height) VALUES(?,?,?,1,1)", original, photo, photo)
	exec(src, "CREATE TABLE postmark_ai_settings(id TINYINT PRIMARY KEY, encrypted_config BLOB NOT NULL) ENGINE=InnoDB")
	exec(src, "INSERT INTO postmark_ai_settings VALUES(1,?)", photo)
	exec(src, "CREATE TABLE postmark_agent_history(id BIGINT PRIMARY KEY AUTO_INCREMENT,owner VARCHAR(32),install_version VARCHAR(64),conversation CHAR(32),created_at BIGINT,payload MEDIUMBLOB) ENGINE=InnoDB")
	exec(src, "INSERT INTO postmark_agent_history VALUES(4,'root',?,?,123,?)", cfg.version, strings.Repeat("2", 32), photo)
	coreRequest(t, s, a.cookie, "POST", "/api/stamp-book", `{"entry":{"type":"wish","region":"模拟城市","stamp_name":"测试跨库收藏","state":"wanted"}}`, 200)
	request := databaseAction{Target: pg, Password: cfg.password, Action: "test"}
	databaseCall(t, s, user, "database", request, 403)
	databaseCall(t, s, a.cookie, "database", request, 200)
	request.Action = "preview"
	request.Target = old
	databaseCall(t, s, a.cookie, "database", request, 422)
	request.Target = pg
	exec(pgdb, "CREATE TABLE conflict(id INTEGER)")
	databaseCall(t, s, a.cookie, "database", request, 422)
	exec(pgdb, "DROP TABLE conflict")
	// 目标数据装载过程中制造外部变更，必须回滚整个 PostgreSQL 事务。
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	touched := false
	_, err := copyDatabase(ctx, src, pgdb, func(phase string, i int, _ int64) {
		if phase == "copy" && i > 1 && !touched {
			touched = true
			exec(src, "UPDATE postmark_letters SET notes='外部更改' WHERE id=?", original)
		}
	})
	if !errors.Is(err, copyChanged) {
		t.Fatal("未识别快照变化", err)
	}
	if err = requireEmptyDatabase(ctx, pgdb); err != nil {
		t.Fatal("事务未完整回滚", err)
	}
	testMigration := func(target databaseTarget, expectedPG bool) {
		t.Helper()
		request.Action = "preview"
		request.Target = target
		testDB, e := target.open()
		if e != nil {
			t.Fatal(e)
		}
		if e = requireEmptyDatabase(ctx, testDB); e != nil {
			t.Fatal("目标库连接失败", e)
		}
		testDB.Close()
		if _, e = makeDatabasePlan(ctx, s.accounts, s.postgres()); e != nil {
			t.Fatal("源库预检", e)
		}
		preview := databaseCall(t, s, a.cookie, "database", request, 200)
		plan := preview["plan"].(map[string]any)
		if plan["members"].(float64) != 4 || plan["tables"].(float64) < 150 || expectedPG && plan["legacy_members"] != float64(1) {
			t.Fatal("成员表预检数量错误", plan)
		}
		request.Action = "migrate"
		request.Confirm = target.Name
		request.Ticket = preview["ticket"].(string)
		stale := request
		stale.Target.Password += "changed"
		databaseCall(t, s, a.cookie, "database", stale, 409)
		response := databaseCall(t, s, a.cookie, "database", request, 202)
		route := "/api/database/progress?job=" + response["id"].(string)
		coreRequest(t, s, user, "GET", route, "", 403)
		select {
		case <-s.data.done:
		case <-time.After(100 * time.Second):
			t.Fatal("迁移超时")
		}
		state, _ := coreRequest(t, s, a.cookie, "GET", route, "", 200)
		if state["stage"] != "done" || s.postgres() != expectedPG {
			t.Fatal("迁移切换失败", state)
		}
		databaseCall(t, s, a.cookie, "database", request, 409)
		restoredBook, _ := coreRequest(t, s, a.cookie, "GET", "/api/stamp-book", "", 200)
		if len(restoredBook["records"].([]any)) != 1 {
			t.Fatal("收藏记录未随迁移保留")
		}
		var copy []byte
		for _, q := range []string{"SELECT image_data FROM postmark_images LIMIT 1", "SELECT encrypted_config FROM postmark_ai_settings WHERE id=1", "SELECT payload FROM postmark_agent_history WHERE id=4"} {
			if err := s.DB.QueryRow(q).Scan(&copy); err != nil || !bytes.Equal(copy, photo) {
				t.Fatal("二进制数据不一致", err)
			}
		}
		legacySettings, _ := coreRequest(t, s, legacyCookie, "GET", "/api/settings", "", 200)
		if legacySettings["return_address"] != "历史成员回邮" {
			t.Fatal("旧版独立成员库迁移错误")
		}
		member, _ := coreRequest(t, s, user, "GET", "/api/settings", "", 200)
		if member["return_address"] != "新用户地址" {
			t.Fatal("成员地址丢失")
		}
		memberList, _ := coreRequest(t, s, user, "GET", "/api/letters?view=list", "", 200)
		if memberList["total"] != float64(0) {
			t.Fatal("成员越权读取其他数据")
		}
		a.call("POST", "letters", letterSample(), 201, &r)
		var latest int64
		if err := s.DB.QueryRow("SELECT MAX(id) FROM postmark_letters").Scan(&latest); err != nil || latest <= original {
			t.Fatal("自增主键未恢复")
		}
		if expectedPG && latest != 175 {
			t.Fatalf("迁移未保留自增编号 %d", latest)
		}
		if expectedPG {
			exec(s.DB, "SELECT setval(pg_get_serial_sequence('postmark_letters','id'),253,false)")
		}
		if !expectedPG && latest != 253 {
			t.Fatalf("回迁丢失自增序列 %d", latest)
		}
		original = latest
		reopened, e := openBusiness("")
		if e != nil {
			t.Fatal("重启恢复失败", e)
		}
		if reopened.postgres() != expectedPG {
			t.Fatal("重启未使用新连接")
		}
		coreLogin(t, reopened, cfg.username, cfg.password)
		reopened.Close()
	}
	testMigration(pg, true)
	testMigration(back, false)
	preserved, err := old.open()
	if err != nil {
		t.Fatal(err)
	}
	defer preserved.Close()
	var n int
	if err = preserved.QueryRow("SELECT COUNT(*) FROM postmark_letters").Scan(&n); err != nil || n != 1 {
		t.Fatal("原数据库被改动")
	}
}
