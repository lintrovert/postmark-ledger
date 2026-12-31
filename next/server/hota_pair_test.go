package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

const (
	pairSampleKey   = "npcpair_isolated-fixture-key-111111111111111111111"
	pairSampleToken = "npcsite_isolated-fixture-token-1111111111111111111"
)

// pairTestSite 使用演示账号库，更新域名经 TLS 指向本机模拟中心。
func pairTestSite(t *testing.T) *Server {
	t.Helper()
	s, _, cfg, _ := pushTestSite(t)
	pub, err := os.ReadFile(filepath.Join(cfg.Dir, "hota-publisher.pub"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(pub)
	used := false
	hub := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		send := func(code int, v any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(v)
		}
		if r.Method != "POST" || r.URL.Path != hota.PairPath {
			w.WriteHeader(404)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var in map[string]string
		_ = json.Unmarshal(raw, &in)
		if strings.Contains(in["key"], "-mismatch-") {
			send(409, map[string]any{"error": map[string]string{"code": "scope_mismatch"}})
			return
		}
		if in["key"] != pairSampleKey || used {
			send(404, map[string]any{"error": map[string]string{"code": "invalid_key"}})
			return
		}
		used = true
		send(200, map[string]any{"format": 1, "app": in["app"], "edition": in["edition"], "platform": in["platform"], "channel": "beta", "domain": hota.Domain,
			"site": "https://letter.example.invalid/", "token": pairSampleToken, "fingerprint": fmt.Sprintf("%x", sha256.Sum256(block.Bytes))})
	}))
	t.Cleanup(hub.Close)
	roots := x509.NewCertPool()
	roots.AddCert(hub.Certificate())
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "example.com"}}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport.DialContext = dialer.DialContext
	route := hubRoute{transport, hub.Listener.Addr().String()}
	s.updates.Close()
	s.updates = hota.New(cfg.WithTransport(t, route), true, false)
	return s
}

type hubRoute struct {
	next http.RoundTripper
	addr string
}

func (h hubRoute) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != hota.Domain {
		return nil, fmt.Errorf("测试请求离开更新域名")
	}
	copy := r.Clone(r.Context())
	copy.URL.Host = h.addr
	return h.next.RoundTrip(copy)
}

func TestPairHandler(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	previous := gin.DefaultWriter
	gin.DefaultWriter = &logs
	defer func() { log.SetOutput(os.Stderr); gin.DefaultWriter = previous }()
	s := pairTestSite(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	user := coreLogin(t, s, "demo", "Demo1234!")
	call := func(cookie *http.Cookie, remote string, body map[string]any, want int) string {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "http://127.0.0.1:8030/api/hota", bytes.NewReader(raw))
		r.RemoteAddr = remote
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("对接接口预期 %d 实际 %d %s", want, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), "npcsite_") || strings.Contains(w.Body.String(), "npcpair_") {
			t.Fatal("响应中出现凭据")
		}
		return w.Body.String()
	}
	const local = "127.0.0.1:39099"
	input := func(hub, key, password string) map[string]any {
		return map[string]any{"action": "pair", "hub": hub, "key": key, "current_password": password}
	}
	good := input(hota.Source, pairSampleKey, "Local1234!")
	call(nil, local, good, 401)
	call(user, local, good, 403)
	call(admin, "203.0.113.8:4000", good, 403)
	call(admin, local, input(hota.Source, pairSampleKey, ""), 422)
	call(admin, local, input(hota.Source, pairSampleKey, "wrong"), 422)
	call(admin, local, input("https://other.example.invalid", pairSampleKey, "Local1234!"), 422)
	call(admin, local, input(hota.Source, "short", "Local1234!"), 422)
	extra := input(hota.Source, pairSampleKey, "Local1234!")
	extra["public_key"] = "x"
	call(admin, local, extra, 400)
	if text := call(admin, local, input(hota.Source, "npcpair_unknown-0000000000000000", "Local1234!"), 409); !strings.Contains(text, "刷新对接") {
		t.Fatal(text)
	}
	if text := call(admin, local, input(hota.Source, "npcpair_-mismatch-000000000000000", "Local1234!"), 409); !strings.Contains(text, "Key 未消耗") {
		t.Fatal(text)
	}
	if state := s.updates.Status(); state.Paired || state.AcceptPush || state.Channel != "release" {
		t.Fatal("失败改变了设置")
	}
	call(admin, local, good, 200)
	state, _ := coreRequest(t, s, admin, "GET", "/api/hota", "", 200)
	if state["paired"] != true || state["channel"] != "beta" || state["accept_push"] != true || state["policy"] != "manual" {
		t.Fatalf("对接结果异常 %v", state)
	}
	call(admin, local, good, 409)
	if !s.updates.Status().Paired {
		t.Fatal("重复 Key 影响了原对接")
	}
	raw, _ := json.Marshal(state)
	if text := logs.String() + string(raw); strings.Contains(text, "npcsite_") || strings.Contains(text, "npcpair_") {
		t.Fatal("日志或状态中出现凭据")
	}
}

// 供 tests/pairing.cjs 使用。标准输入关闭或超时后退出，不提供给正式程序。
func TestPairBrowserFixture(t *testing.T) {
	web := os.Getenv("LEDGER_PAIR_WEB")
	if web == "" {
		t.Skip("由 tests/pairing.cjs 运行")
	}
	s := pairTestSite(t)
	stop, err := s.serveWeb(web)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	app := httptest.NewServer(s)
	defer app.Close()
	fmt.Println("READY " + app.URL)
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Minute):
	}
}
