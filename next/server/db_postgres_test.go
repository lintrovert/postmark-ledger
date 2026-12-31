package main

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 测试只能创建自己的临时集群，不能传入现有库的连接信息。
func isolatedPostgres(t *testing.T) (*sql.DB, string) {
	t.Helper()
	home := os.Getenv("POSTRACE_TEST_PG_HOME")
	if home == "" {
		t.Skip("指定 POSTRACE_TEST_PG_HOME 运行隔离 PostgreSQL 测试")
	}
	tmp := t.TempDir()
	data := filepath.Join(tmp, "cluster")
	file := filepath.Join(tmp, "auth")
	logs := filepath.Join(tmp, "pg.log")
	pass := letterRandom(24)
	if err := os.WriteFile(file, []byte(pass+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tool := func(name string, args ...string) *exec.Cmd {
		cmd := exec.Command(filepath.Join(home, "bin", name), args...)
		cmd.Dir = tmp
		for _, v := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(v), "PG") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		return cmd
	}
	if b, e := tool("initdb", "-D", data, "--username=ledger_test", "--pwfile="+file, "--auth=scram-sha-256", "--encoding=UTF8", "--locale=C", "--no-sync", "--no-instructions").CombinedOutput(); e != nil {
		t.Fatalf("初始化临时 PostgreSQL 失败 %s", strings.ReplaceAll(string(b), pass, "***"))
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := strings.Split(listener.Addr().String(), ":")[1]
	listener.Close()
	t.Cleanup(func() {
		if t.Failed() {
			raw, _ := os.ReadFile(logs)
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.Contains(line, "ERROR:") || strings.Contains(line, "FATAL:") {
					t.Log(strings.ReplaceAll(line, pass, "***"))
				}
			}
		}
	})
	if e := tool("pg_ctl", "-D", data, "-l", logs, "-o", "-h 127.0.0.1 -p "+port+" -c shared_buffers=16MB -c max_connections=25 -c fsync=off -c timezone=UTC -c lc_messages=C", "-w", "start").Run(); e != nil {
		t.Fatal("启动临时 PostgreSQL 失败", e)
	}
	t.Cleanup(func() {
		if e := tool("pg_ctl", "-D", data, "-m", "fast", "-w", "stop").Run(); e != nil {
			t.Error("关闭临时集群失败", e)
		}
	})
	u := url.URL{Scheme: "postgresql", User: url.UserPassword("ledger_test", pass), Host: "127.0.0.1:" + port, Path: "/postgres", RawQuery: "sslmode=disable&connect_timeout=5"}
	admin, e := sql.Open("postgres", u.String())
	if e != nil {
		t.Fatal("连接测试控制库失败")
	}
	defer admin.Close()
	var actual string
	if e = admin.QueryRow("SHOW data_directory").Scan(&actual); e != nil || !strings.EqualFold(filepath.Clean(actual), filepath.Clean(data)) {
		t.Fatal("临时数据库目录核对失败", e)
	}
	if _, e = admin.Exec("CREATE DATABASE postrace_test TEMPLATE template0 ENCODING 'UTF8'"); e != nil {
		t.Fatal(e)
	}
	u.Path = "/postrace_test"
	u.RawQuery = "sslmode=disable"
	db, e := openPostgres(u.String())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal("测试库连接失败", err)
	}
	return db, u.String()
}
func pgInstallOptions() installOptions {
	return installOptions{"owner", strings.Repeat("7", 64), "Mock1234!", "owner@example.invalid", "https://post.example.org"}
}
func TestPostgresBusiness(t *testing.T) {
	db, dsn := isolatedPostgres(t)
	if !isPostgres(db) {
		t.Fatal("数据库方言识别失败")
	}
	cfg := pgInstallOptions()
	if err := initializeDatabase(db, cfg); err != nil {
		t.Fatal(err)
	}
	if err := initializeDatabase(db, cfg); !errors.Is(err, installNotEmpty) {
		t.Fatal("重复安装没有被拒绝", err)
	}
	t.Setenv("POSTRACE_DB_DRIVER", "postgresql")
	t.Setenv("POSTRACE_POSTGRES_DSN", dsn)
	t.Setenv("POSTRACE_ROOT_USERNAME", cfg.username)
	t.Setenv("POSTRACE_ROOT_VERSION", cfg.version)
	t.Setenv("POSTRACE_DB_DIR", filepath.Join(t.TempDir(), "runtime"))
	s, err := openBusiness("")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a := letterClient{t: t, server: s}
	a.login(cfg.username, cfg.password)
	coreRequest(t, s, a.cookie, "PUT", "/api/account", `{"display_name":"测试管理员","theme":"light"}`, 200)
	coreRequest(t, s, a.cookie, "PUT", "/api/appearance", `{"site_url":"https://mail.example.org"}`, 200)
	coreRequest(t, s, a.cookie, "GET", "/api/platform", "", 200)
	coreRequest(t, s, a.cookie, "GET", "/api/account-sessions", "", 200)
	testLetterWorkflow(t, a, db)
	testDispatchFlow(t, a, db)
	coreMemberLifecycle(t, s, a.cookie)
	member := coreLogin(t, s, "testmember", "Sample123!")
	atlasTestAPI(t, s, a.cookie, "", map[string]any{"action": "policy", "guest_open": true}, 200)
	payload := map[string]any{"action": "submit", "stamp_name": "合成公园", "stamp_kind": "风景戳", "office_name": "测试路邮政所", "device": "钢戳", "address": "合成路二号", "postal_code": "123456", "longitude": 124.123456, "latitude": 30.52, "photo": atlasTestPicture(t)}
	submitted := atlasTestAPI(t, s, member, "", payload, 200)
	if got := atlasTestAPI(t, s, member, "?view=shared", nil, 200); len(got.Rows) != 0 {
		t.Fatal("待审资料泄露")
	}
	review := map[string]any{"action": "approve", "id": submitted.ID, "revision": 1}
	atlasTestAPI(t, s, a.cookie, "", review, 200)
	if got := atlasTestAPI(t, s, member, "?view=shared&query="+url.QueryEscape("合成公园"), nil, 200); len(got.Rows) != 1 {
		t.Fatal("审核后无法检索")
	}
	review["action"] = "revoke"
	review["reason_code"] = "office"
	atlasTestAPI(t, s, a.cookie, "", review, 200)
	payload["id"] = submitted.ID
	payload["revision"] = 1
	atlasTestAPI(t, s, member, "", payload, 200)
	t.Setenv("POSTRACE_AI_MASTER_KEY", "eGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg=")
	t.Setenv("POSTRACE_AI_ENABLED", "0")
	t.Setenv("POSTRACE_SEARCH_PROVIDER", "off")
	room := strings.Repeat("7", 32)
	agentCall(t, s, a.cookie, "POST", "/api/agent", map[string]any{"message": "合成数据一张明信片", "conversation": room}, 200)
	if !strings.Contains(agentCall(t, s, a.cookie, "GET", "/api/agent/history?conversation="+room, nil, 200).Body.String(), "合成数据") {
		t.Fatal("PostgreSQL 对话历史读取失败")
	}
	if strings.Contains(agentCall(t, s, member, "GET", "/api/agent/history?conversation="+room, nil, 200).Body.String(), "合成数据") {
		t.Fatal("对话跨账号泄露")
	}
}
func TestPostgresParameterBinding(t *testing.T) {
	got := bindPostgres("SELECT `id`,'?','ok''?' FROM `letters` WHERE id=? AND title LIKE ?")
	if got != `SELECT "id",'?','ok''?' FROM "letters" WHERE id=$1 AND title ILIKE $2` {
		t.Fatal(got)
	}
	for _, v := range []string{"postgresql://u:p@localhost/postgres", "postgresql://u:p@localhost/data?sslmode=prefer", "postgresql://u:p@localhost/data?options=bad", "mysql://u:p@localhost/db", "postgresql://u:p@localhost/member?sslmode=disable&sslmode=require"} {
		if db, err := openPostgres(v); err == nil {
			db.Close()
			t.Fatal("未拒绝不安全选项")
		}
	}
}
