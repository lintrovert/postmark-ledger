package main

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCoreMySQLInit(t *testing.T) {
	db := isolatedLettersMySQL(t)
	t.Setenv("POSTMARK_SCHEMA_DIR", "../../database")
	cfg := installOptions{"starter", strings.Repeat("a", 64), "SyntheticPass1!", "admin@example.invalid", "https://letters.example.invalid"}
	if err := initializeDatabase(db, cfg); !errors.Is(err, installNotEmpty) {
		t.Fatal("已有平台库必须拒绝安装", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("CREATE DATABASE postmark_init_test CHARACTER SET utf8mb4"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("USE postmark_init_test"); err != nil {
		t.Fatal(err)
	}
	invalid := cfg
	invalid.password = "short"
	if err := initializeDatabase(db, invalid); err == nil || strings.Contains(err.Error(), invalid.password) {
		t.Fatal("无效密码未正确拒绝或发生泄露")
	}
	if err := initializeDatabase(db, cfg); err != nil {
		t.Fatal(err)
	}
	invalid.password = "Another123!"
	if err := initializeDatabase(db, invalid); !errors.Is(err, installNotEmpty) {
		t.Fatal("重复安装未被拒绝", err)
	}
	s := newMySQLServer(db, cfg.username, cfg.version)
	admin := coreLogin(t, s, cfg.username, cfg.password)
	site, _ := coreRequest(t, s, admin, "GET", "/api/appearance", "", 200)
	if site["site_url"] != cfg.origin {
		t.Fatal("安装站点地址有误")
	}
	options, _ := coreRequest(t, s, admin, "GET", "/api/platform", "", 200)
	if options["registration_open"] != false || options["invites_enabled"] != false {
		t.Fatal("新站须关闭公开注册和邀请")
	}
	coreRequest(t, s, admin, "PUT", "/api/account", `{"display_name":"测试站长","theme":"dark"}`, 200)
	coreRequest(t, s, admin, "GET", "/api/letters?view=list", "", 200)
}

func TestCoreTrustedProxy(t *testing.T) {
	for _, bad := range []string{"https://letters.example.invalid", "*.example.invalid", "letters.example.invalid/path", "a.example.invalid,b.example.invalid", "127.0.0.1", "foo:443", "0:70000"} {
		t.Setenv("POSTMARK_SITE_HOST", bad)
		if _, err := configuredSiteHost(); err == nil {
			t.Fatalf("站点主机校验失败 %s", bad)
		}
	}
	s := coreDemo(t)
	s.localOnly = true
	host := "letters.example.invalid"
	request := func(remote, authority, proto, origin string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/auth", strings.NewReader(`{"username":"demo","password":"Demo1234!"}`))
		r.Host = authority
		r.RemoteAddr = remote
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Forwarded-Proto", proto)
		r.Header.Set("X-Real-IP", "203.0.113.25")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("主机 %s 收到 %d，应为 %d", authority, w.Code, want)
		}
		if want == 200 {
			cookies := w.Result().Cookies()
			if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly {
				t.Fatal("HTTPS 反代会话未设置 Secure 和 HttpOnly")
			}
			if r.RemoteAddr != "203.0.113.25:5000" {
				t.Fatal("未使用受信反代转发的客户端地址")
			}
		}
	}
	const local = "127.0.0.1:5000"
	request(local, host, "https", "https://"+host, 403)
	t.Setenv("POSTMARK_SITE_HOST", host)
	var err error
	s.siteHost, err = configuredSiteHost()
	if err != nil {
		t.Fatal(err)
	}
	request(local, host, "https", "https://"+host, 200)
	request(local, host, "http", "https://"+host, 403)
	request(local, host, "https,http", "https://"+host, 403)
	request(local, host, "https", "http://"+host, 403)
	request(local, "x."+host, "https", "https://x."+host, 403)
	request(local, "127.0.0.1:8091", "https", "https://127.0.0.1:8091", 403)
	request("203.0.113.5:8080", host, "https", "https://"+host, 403)
}
