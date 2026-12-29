package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSiteAddressNormalization(t *testing.T) {
	for raw, want := range map[string]string{
		"": "", "  ": "", "http://127.0.0.1:8091/": "http://127.0.0.1:8091",
		"http://EXAMPLE.org:80": "http://example.org", "  HTTPS://POST.EXAMPLE.ORG:443/ ": "https://post.example.org",
		"http://[::1]:1234": "http://[::1]:1234", "https://[2001:0db8::a]:8443/": "https://[2001:db8::a]:8443",
		"https://例子.测试": "https://xn--fsqu00a.xn--0zwm56d", "http://localhost": "http://localhost",
	} {
		got, err := normalizeSiteURL(raw)
		if got != want || err != nil {
			t.Errorf("地址 %q 转换异常 %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"https://", "javascript:alert(1)", "//example.org", "http://app.test/path",
		"https://name@app.test", "http://app.test?code=x", "https://app.test#token", "http://app.test/?", "https://app.test#",
		"http://127.1", "https://2130706433", "http://0177.0.0.1", "http://0x7f000001", "http://0.0.0.0", "https://[::]",
		"https://*.example.org", "https://e_xample.org", "https://a.invalid:65536", "http://a:0", "http://a:0443", "http://a:",
		"https://a\nb", "https://a\\b", "http://[invalid]", "https://.test", "http://a..test", "http://host:80:80",
		"http://[::ffff:127.0.0.1]", "https://example.org:80/#home", "ftp://test.org", "https://%65xample.org"} {
		if v, e := normalizeSiteURL(raw); e == nil {
			t.Errorf("不应允许地址 %q 转换为 %q", raw, v)
		}
	}
	for src, want := range map[string]string{"http://demo.example.org": "https://demo.example.org", "http://192.168.1.1:8443": "https://192.168.1.1:8443", "http://[::1]:443": "https://[::1]", "": ""} {
		if v := secureOrigin(src); v != want {
			t.Fatalf("升级协议 %q 为 %q，预期 %q", src, v, want)
		}
	}
}
func testSitePage(s *Server, method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.Header.Set("X-Forwarded-Host", "malformed.example.invalid")
	r.Header.Set("X-Forwarded-Proto", "javascript")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestHomeScreenLaunch(t *testing.T) {
	s := coreDemo(t)
	t.Setenv("POSTMARK_SITE_NAME", "集邮小站")
	admin := coreLogin(t, s, "admin", "Local1234!")
	for _, method := range []string{"GET", "HEAD"} {
		w := testSitePage(s, method, "/manifest.webmanifest?private=placeholder")
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/manifest+json") ||
			w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Length") == "" {
			t.Fatal("应用清单响应头无效")
		}
		if method == "HEAD" {
			if w.Body.Len() != 0 {
				t.Error("HEAD 不应返回清单正文")
			}
			continue
		}
		var manifest struct {
			ID, Name, Scope, Display string
			Start                    string `json:"start_url"`
			Icons                    []map[string]string
		}
		if json.Unmarshal(w.Body.Bytes(), &manifest) != nil || manifest.ID != "/" || manifest.Name != "集邮小站" || manifest.Scope != "/" || manifest.Start != "/app-launch" || manifest.Display != "standalone" ||
			len(manifest.Icons) != 2 || strings.Contains(w.Body.String(), "://") || strings.Contains(w.Body.String(), "placeholder") {
			t.Fatalf("应用清单异常 %s", w.Body)
		}
	}
	for _, values := range []struct{ raw, entry string }{
		{"", "/#home"}, {"http://192.168.10.100:8080", "http://192.168.10.100:8080/#home"},
		{"https://MAIL.example.org:443/", "https://mail.example.org/#home"}, {"", "/#home"},
	} {
		body, _ := json.Marshal(map[string]string{"site_url": values.raw})
		saved, _ := coreRequest(t, s, admin, "PUT", "/api/appearance", string(body), 200)
		if saved["site_url"] != strings.TrimSuffix(values.entry, "/#home") || saved["tls"].(map[string]any)["enabled"] != false {
			t.Fatal("保存站点地址不应启动证书服务")
		}
		data, _ := coreRequest(t, s, nil, "GET", "/api/home-screen", "", 200)
		if len(data) != 1 || data["url"] != values.entry {
			t.Fatalf("入口异常 %v", data)
		}
		for _, method := range []string{"GET", "HEAD"} {
			w := testSitePage(s, method, "http://127.0.0.1:8532/app-launch?token=private")
			if w.Code != 302 || w.Header().Get("Location") != values.entry || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Body.Len() != 0 {
				t.Fatalf("主屏幕启动应采用已保存地址或相对入口 %s", w.Header().Get("Location"))
			}
		}
	}
	if w := testSitePage(s, "POST", "/app-launch"); w.Code != 405 {
		t.Fatal("启动入口不应接受 POST")
	}
	_, err := s.accounts.Exec("UPDATE qsl_platform_settings SET site_url='https://old.example.org/path' WHERE id=1")
	if err != nil {
		t.Fatal(err)
	}
	coreRequest(t, s, nil, "GET", "/api/home-screen", "", 422)
	coreRequest(t, s, admin, "GET", "/api/appearance", "", 200)
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"https://safe.example.org"}`, 200)
}
func TestRecoveryUsesOnlyTrustedOrigins(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	check := func(host, want string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/site", nil)
		r.Host = host
		r.Header.Set("X-Forwarded-Host", "other.example.org")
		got, err := (&RequestContext{Server: s, R: r}).recoveryOrigin()
		if got != want || (want == "") != (err != nil) {
			t.Errorf("重置地址 %q 应为 %q，实际 %q %v", host, want, got, err)
		}
	}
	check("untrusted.example.org", "")
	check("localhost:8999", "http://localhost:8999")
	check("[::1]", "http://[::1]")
	s.siteHost = "pinned.example.org"
	check("untrusted.example.org", "https://pinned.example.org")
	s.siteHost = ""
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"http://mail.example.org:8090"}`, 200)
	check("localhost", "")
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"https://mail.example.org:8443"}`, 200)
	check("localhost", "https://mail.example.org:8443")
}
