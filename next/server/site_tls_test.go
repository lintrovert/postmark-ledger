package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func testSitePEM(t *testing.T, host string, start, end time.Time) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "测试证书"},
		NotBefore: start, NotAfter: end, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if ip := net.ParseIP(host); ip == nil {
		cert.DNSNames = []string{host}
	} else {
		cert.IPAddresses = []net.IP{ip}
	}
	raw, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})), string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: encoded}))
}
func isolatedSiteTLS(t *testing.T, s *Server) *siteTLS {
	t.Helper()
	m := newSiteTLS(s, "")
	m.file = filepath.Join(t.TempDir(), "certificates", "https.json")
	m.listen = func(_, _ string) (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }
	m.issue = func(_ context.Context, r tlsRecord, _ func(string, string)) (tlsRecord, error) {
		return r, apiError(503, "隔离测试不允许连接外部签发服务。")
	}
	s.direct = m
	return m
}
func postSiteTLS(t *testing.T, s *Server, cookie *http.Cookie, in tlsChange, code int) tlsView {
	t.Helper()
	body, _ := json.Marshal(in)
	req := httptest.NewRequest("POST", "http://127.0.0.1:8091/api/site-tls", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != code {
		t.Fatalf("证书请求 %s 应返回 %d，实际 %d %s", in.Action, code, w.Code, w.Body)
	}
	var reply struct{ Data tlsView }
	if json.Unmarshal(w.Body.Bytes(), &reply) != nil || strings.Contains(w.Body.String(), "PRIVATE KEY") || strings.Contains(w.Body.String(), "Local1234!") {
		t.Fatal("证书响应异常")
	}
	return reply.Data
}
func checkSiteSocket(t *testing.T, m *siteTLS, origin, host, uri, chain string, want int) string {
	t.Helper()
	m.mu.RLock()
	l := m.plainListener
	if strings.HasPrefix(origin, "https:") {
		l = m.secureListener
	}
	if l == nil {
		m.mu.RUnlock()
		t.Fatal("缺少监听端口")
	}
	addr := l.Addr().String()
	m.mu.RUnlock()
	pool := x509.NewCertPool()
	if chain != "" && !pool.AppendCertsFromPEM([]byte(chain)) {
		t.Fatal("测试证书不可用")
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 3 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := http.NewRequest("GET", origin+uri, nil)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		r.Host = host
	}
	resp, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("%s 应返回 %d，实际 %d", uri, want, resp.StatusCode)
	}
	if want == 302 {
		return resp.Header.Get("Location")
	}
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestSiteTLSUploadLockAndRestore(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	member := coreLogin(t, s, "demo", "Demo1234!")
	coreRequest(t, s, nil, "GET", "/api/site-tls", "", 401)
	coreRequest(t, s, member, "GET", "/api/site-tls", "", 403)
	coreRequest(t, s, admin, "POST", "/api/site-tls", `{}`, 403)
	m := isolatedSiteTLS(t, s)
	const domain = "post.example.invalid"
	const origin = "https://post.example.invalid:8443"
	const previous = "http://post.example.invalid:8443"
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"http://post.example.invalid:8443"}`, 200)
	chain, key := testSitePEM(t, domain, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	in := tlsChange{Action: "upload", Password: "incorrect", Origin: origin, Certificate: chain, PrivateKey: key}
	postSiteTLS(t, s, nil, in, 401)
	postSiteTLS(t, s, member, in, 403)
	postSiteTLS(t, s, admin, in, 422)
	in.Password = "Local1234!"
	in.Origin = "https://wrong.example.invalid"
	postSiteTLS(t, s, admin, in, 409)
	in.Origin = origin
	state := postSiteTLS(t, s, admin, in, 200)
	if !state.Enabled || !state.Active || state.Mode != "upload" || state.Origin != origin || !state.Redirect || state.Expires == 0 {
		t.Fatalf("证书启用失败 %+v", state)
	}
	st, err := os.Stat(m.file)
	if err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatal("私钥保存或权限不正确")
	}
	public, _ := coreRequest(t, s, nil, "GET", "/api/site", "", 200)
	if public["tls"] != nil || public["site_url"] != nil {
		t.Fatal("公开接口不应读取管理状态")
	}
	status, _ := coreRequest(t, s, admin, "GET", "/api/appearance", "", 200)
	if status["site_url"] != origin {
		t.Fatal("未自动切换 HTTPS")
	}
	for _, body := range []string{`{"site_url":""}`, `{"site_url":"http://post.example.invalid:8443"}`, `{"site_url":"https://other.example.invalid"}`, `{"site_url":"https://post.example.invalid:443"}`, `{"site_url":"https://post.example.invalid:8443"}`} {
		coreRequest(t, s, admin, "PUT", "/api/appearance", body, 409)
	}
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"copyright_text":"保留页脚"}`, 200)
	if got := checkSiteSocket(t, m, origin, "", "/app-launch?code=x", chain, 302); got != origin+"/#home" {
		t.Fatal("启动入口没有强制采用本地 HTTPS")
	}
	checkSiteSocket(t, m, origin, "", "/api/site", chain, 200)
	checkSiteSocket(t, m, origin, "wrong.example.org", "/api/site", chain, 403)
	if got := checkSiteSocket(t, m, "http://"+domain, "", "/password-reset?token=x", "", 302); got != origin+"/#home" {
		t.Fatal("HTTP 重定向异常")
	}
	checkSiteSocket(t, m, "http://"+domain, "wrong.example.org", "/", "", 404)
	in.PrivateKey = "invalid"
	postSiteTLS(t, s, admin, in, 422)
	checkSiteSocket(t, m, origin, "", "/api/site", chain, 200)
	chain, key = testSitePEM(t, domain, time.Now().Add(-time.Hour), time.Now().Add(2*time.Hour))
	in.Certificate = chain
	in.PrivateKey = key
	postSiteTLS(t, s, admin, in, 200)
	checkSiteSocket(t, m, origin, "", "/api/site", chain, 200)
	m.shutdown()
	next := isolatedSiteTLS(t, s)
	next.file = m.file
	next.start()
	if !s.siteAddressLocked() {
		t.Fatal("重启丢失内置 SSL 锁")
	}
	checkSiteSocket(t, next, origin, "", "/api/site", chain, 200)
	in = tlsChange{Action: "disable", Password: "Local1234!"}
	state = postSiteTLS(t, s, admin, in, 200)
	if state.Active || state.Enabled || s.siteAddressLocked() || state.SiteURL == nil || *state.SiteURL != previous {
		t.Fatalf("关闭后没有解锁并恢复 HTTP %+v", state)
	}
	data, _ := coreRequest(t, s, admin, "GET", "/api/appearance", "", 200)
	if data["site_url"] != previous || data["copyright_text"] != "保留页脚" {
		t.Fatal("恢复原地址时不能重置其他设置")
	}
	postSiteTLS(t, s, admin, tlsChange{Action: "resume", Password: in.Password, Origin: origin}, 200)
	checkSiteSocket(t, next, origin, "", "/api/site", chain, 200)
	postSiteTLS(t, s, admin, in, 200)
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"https://new.example.org"}`, 200)
	postSiteTLS(t, s, admin, tlsChange{Action: "resume", Password: in.Password, Origin: "https://new.example.org"}, 409)
}
func TestSiteTLSProxyIsolation(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	s.siteHost = "post.example.org"
	for _, method := range []string{"GET", "POST"} {
		req := httptest.NewRequest(method, "http://post.example.org/api/site-tls", strings.NewReader(`{"action":"auto"}`))
		req.RemoteAddr = "127.0.0.1:8888"
		req.Header.Set("X-Forwarded-Proto", "https")
		req.AddCookie(admin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if method == "POST" && w.Code != 409 || method == "GET" && (w.Code != 200 || !strings.Contains(w.Body.String(), `"proxy":true`)) {
			t.Fatalf("外部代理异常 %d %s", w.Code, w.Body)
		}
	}
	if s.direct != nil || s.siteAddressLocked() {
		t.Fatal("反代不应启动本地监听或锁定 URL")
	}
}
func TestSiteTLSStorageAndCertificates(t *testing.T) {
	s := coreDemo(t)
	m := isolatedSiteTLS(t, s)
	m.webRoot = t.TempDir()
	m.file = filepath.Join(m.webRoot, "assets", "https.json")
	if m.store(tlsRecord{}) == nil {
		t.Fatal("禁止将证书保存到静态目录")
	}
	const ip = "127.0.0.1"
	now := time.Now()
	chain, key := testSitePEM(t, ip, now.Add(-time.Hour), now.Add(time.Hour))
	if _, err := parseSitePair("https://"+ip, []byte(chain), []byte(key), now); err != nil {
		t.Fatal(err)
	}
	if _, err := parseSitePair("https://localhost", []byte(chain), []byte(key), now); err == nil {
		t.Fatal("应校验证书主机名")
	}
	if _, err := parseSitePair("https://"+ip, []byte(chain), []byte(key), now.Add(2*time.Hour)); err == nil {
		t.Fatal("应拒绝过期证书")
	}
	if _, err := parseSitePair("https://"+ip, []byte(chain), []byte(key), now.Add(-2*time.Hour)); err == nil {
		t.Fatal("应拒绝未生效证书")
	}
	m.webRoot = ""
	m.file = filepath.Join(t.TempDir(), "certs", "https.json")
	admin := coreLogin(t, s, "admin", "Local1234!")
	postSiteTLS(t, s, admin, tlsChange{Action: "upload", Origin: "https://127.0.0.1", Password: "Local1234!", Certificate: chain, PrivateKey: key}, 200)
	checkSiteSocket(t, m, "https://127.0.0.1", "", "/api/site", chain, 200)
	if got := s.localHTTPSOrigin(); got != "https://127.0.0.1" {
		t.Fatal("本机管理端口不应重复用于 TLS")
	}
}
