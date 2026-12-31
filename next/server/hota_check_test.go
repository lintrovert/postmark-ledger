package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

func updateTestSite(t *testing.T) (*Server, *rsa.PrivateKey, hota.Config, *updateFeed, hota.Manifest) {
	t.Helper()
	s := coreDemo(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "updates")
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "hota-publisher.pub"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POSTMARK_HOTA_PUBLIC_KEY", filepath.Join(dir, "hota-publisher.pub"))
	t.Setenv("POSTMARK_HOTA_DIR", dir)
	feed := &updateFeed{}
	cfg := hota.FixtureConfig(t, filepath.Join(dir, "hota-publisher.pub")).WithTransport(t, feed)
	s.updates.Close()
	// 使用演示账号库和临时 RSA 发布公钥，仅测试手动检查。
	s.updates = hota.New(cfg, true, false)
	return s, key, cfg, feed, hota.Manifest{Format: 1, App: "postmark-ledger", Domain: "otahelp.npcteam.com", Edition: hota.Edition, Channel: "release", Version: "2.1.0.release", Published: time.Now().Unix() - 30, Expires: time.Now().Unix() + 3600, Notes: "新版发布 / 中文\n<b>仅为文字</b>", Bytes: 999, Hash: strings.Repeat("a", 64), Platform: hota.Platform}
}
func signedFixture(t *testing.T, key *rsa.PrivateKey, payload []byte) []byte {
	t.Helper()
	h := sha256.Sum256(payload)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string][]byte{"payload": payload, "signature": sig})
	return raw
}

// 模拟更新源，每次检查返回 raw 中的原始字节。
type updateFeed struct{ raw []byte }

func (f *updateFeed) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.URL.String(), "https://otahelp.npcteam.com/postmark-ledger/v1/community/") || r.Header.Get("Authorization") != "" {
		return nil, errors.New("更新地址不正确")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(f.raw)), ContentLength: int64(len(f.raw))}, nil
}
func TestUpdateTargetsAndIdempotence(t *testing.T) {
	s, key, cfg, feed, n := updateTestSite(t)
	check := func(raw []byte, ok bool) {
		t.Helper()
		feed.raw = raw
		if err := s.updates.Check(t.Context(), false); (err == nil) != ok {
			t.Fatalf("检查结果不符，预期通过 %v，实际 %v", ok, err)
		}
	}
	send := func(v hota.Manifest, ok bool) {
		t.Helper()
		raw, _ := json.Marshal(v)
		check(signedFixture(t, key, raw), ok)
	}
	for _, method := range []string{"GET", "POST"} {
		for _, path := range []string{"/api/hota/push", "/api/hota/pair", "/index.php?view=hota-push"} {
			if w := testSitePage(s, method, path); w.Code != 404 {
				t.Fatal("社区版不开放推送和对接入口", method, path, w.Code)
			}
		}
	}
	check(nil, false)
	check(bytes.Repeat([]byte{'x'}, 65537), false)
	check([]byte(`{"payload":"aA==","signature":"bQ=="}`), false)
	for _, edit := range []func(*hota.Manifest){
		func(n *hota.Manifest) { n.App = "73desk" },
		func(n *hota.Manifest) { n.Domain = "old.example.invalid" },
		func(n *hota.Manifest) { n.Domain = "otahelp.npcteam.com.evil.invalid" },
		func(n *hota.Manifest) { n.Domain = "" },
		func(n *hota.Manifest) { n.Edition = "other" },
		func(n *hota.Manifest) { n.Edition = "personal" },
		func(n *hota.Manifest) { n.Edition = "private" },
		func(n *hota.Manifest) { n.Platform = "other" },
		func(n *hota.Manifest) { n.Channel = "beta"; n.Version = "2.1.0.beta" },
		func(n *hota.Manifest) { n.Version = "2.1.0.beta" },
		func(n *hota.Manifest) { n.Version = "9999.x" },
		func(n *hota.Manifest) { n.Version = "0.1.87.release.1" },
		func(n *hota.Manifest) { n.Version = "V.0.1.87.release" },
		func(n *hota.Manifest) { n.Expires = time.Now().Unix() - 1 },
		func(n *hota.Manifest) { n.Published = time.Now().Unix() + 600 },
		func(n *hota.Manifest) { n.Bytes = -1 },
	} {
		copy := n
		edit(&copy)
		send(copy, false)
	}
	raw, _ := json.Marshal(n)
	for _, bad := range []string{`"url":"https://bad.example.invalid/",`, `"app":"73desk",`, `"APP":"postmark-ledger",`, `"install":true,`, `"build":123,`, `"minimum_build":1,`} {
		msg := append([]byte("{"+bad), raw[1:]...)
		check(signedFixture(t, key, msg), false)
	}
	send(n, true)
	state := s.updates.Status()
	if !state.Ready || state.Installing || !state.Accept || state.Available == nil || state.Available.Notes != n.Notes {
		t.Fatalf("签名通知未生效 %+v", state)
	}
	if s.updates.News(false).Available != nil || s.updates.News(true).Available == nil {
		t.Fatal("未发布版本应仅提醒管理员")
	}
	if s.updates.Install(n.Version, "wrong-digest") == nil {
		t.Fatal("必须核对已确认的安装包摘要")
	}
	if s.updates.Defer(n.Hash) != nil {
		t.Fatal("不能暂缓")
	}
	send(n, true)
	if s.updates.News(true).Available != nil {
		t.Fatal("重复检查不得覆盖暂缓选择")
	}
	s.updates.Close()
	s.updates = hota.New(cfg, true, false)
	if !s.updates.Status().Deferred || s.updates.News(true).Available != nil {
		t.Fatal("重启应保留管理员选择")
	}
	swapped := n
	swapped.Hash = strings.Repeat("b", 64)
	send(swapped, false)
	swapped.Version = "2.0.2.release"
	send(swapped, false)
	swapped.Version = "2.2.0.release"
	send(swapped, true)
	if s.updates.News(true).Available == nil {
		t.Fatal("下一版本应该重新提醒")
	}
	if s.updates.Configure("beta", "manual", true) != nil {
		t.Fatal("切换通道失败")
	}
	send(n, false)
	swapped.Version = "2.2.1.beta"
	swapped.Channel = "beta"
	swapped.Platform = ""
	send(swapped, false)
	swapped.Platform = hota.Platform
	send(swapped, true)
	if err := s.updates.Configure("release", "manual", true); err != nil {
		t.Fatal(err)
	}
	if available := s.updates.News(true).Available; available == nil || available.Version != "2.2.0.release" {
		t.Fatal("切换通道后应恢复各自的已验证通知")
	}
	if err := s.updates.Configure("release", "manual", false); err != nil {
		t.Fatal(err)
	}
	send(n, false)
}

// 接口权限不依赖数据库类型，演示库与 MySQL 共用同一组核对。
func TestUpdateControls(t *testing.T) {
	s := coreDemo(t)
	checkUpdateControls(t, s, coreLogin(t, s, "admin", "Local1234!"), "Local1234!")
}

func checkUpdateControls(t *testing.T, s *Server, admin *http.Cookie, password string) {
	t.Helper()
	_, key, cfg, feed, n := updateTestSite(t)
	saved := s.updates
	s.updates = hota.New(cfg, true, false)
	defer func() { s.updates.Close(); s.updates = saved }()
	channel := "release"
	protected := func(pass, policy string, allow, consent bool, code int) {
		t.Helper()
		payload := map[string]any{"action": "settings", "channel": channel, "policy": policy, "accept": allow}
		if pass != "" {
			payload["current_password"] = pass
		}
		if consent {
			payload["consent"] = true
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest("POST", "http://127.0.0.1:8030/api/hota", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:39099"
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(admin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("更新管理接口预期 %d 实际 %d %s", code, w.Code, w.Body)
		}
	}
	protected("", "manual", true, false, 200)
	protected("", "notify", false, false, 200)
	protected("", "auto", true, true, 422)
	protected("wrong", "auto", true, true, 422)
	protected(password, "auto", true, false, 422)
	if s.updates.Status().Automatic {
		t.Fatal("未授权开启自动更新")
	}
	protected(password, "auto", true, true, 200)
	protected("", "auto", false, false, 200)
	protected("", "auto", true, false, 200)
	if !s.updates.Status().Automatic {
		t.Fatal("单独切换接受更新不应改变策略")
	}
	channel = "beta"
	protected("", "auto", true, true, 422)
	protected(password, "auto", true, false, 422)
	protected("", "manual", true, false, 200)
	channel = "release"
	protected("", "manual", true, false, 200)
	if s.updates.Status().Automatic {
		t.Fatal("关闭自动更新不应要求密码")
	}
	state, _ := coreRequest(t, s, admin, "GET", "/api/hota", "", 200)
	if state["accept"] != true || state["ready"] != true {
		t.Fatal("管理员应能开启接受更新")
	}
	for _, k := range []string{"app", "domain", "edition", "source", "platform", "push_url", "paired", "accept_push"} {
		if _, ok := state[k]; ok {
			t.Fatal("更新接口不应返回", k)
		}
	}
	payload, _ := json.Marshal(n)
	feed.raw = signedFixture(t, key, payload)
	coreRequest(t, s, admin, "POST", "/api/hota", `{"action":"check"}`, 200)
	status, _ := coreRequest(t, s, admin, "GET", "/api/changelog", "", 200)
	if status["available"] == nil {
		t.Fatal("管理员未收到已签名的更新日志")
	}
	// 手动安装不需要密码，但只有与已验签候选完全一致的版本和摘要才可执行。
	bad, _ := json.Marshal(map[string]any{"action": "install", "version": n.Version, "sha256": strings.Repeat("0", 64)})
	req := httptest.NewRequest("POST", "http://127.0.0.1:8030/api/hota", bytes.NewReader(bad))
	req.RemoteAddr = "127.0.0.1:38220"
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(admin)
	out := httptest.NewRecorder()
	s.ServeHTTP(out, req)
	if out.Code != 409 || s.updates.Status().Installing {
		t.Fatalf("摘要不一致仍需拒绝：%d", out.Code)
	}
	protected("", "manual", false, false, 200)
	coreRequest(t, s, admin, "POST", "/api/hota", `{"action":"check"}`, 409)
}
