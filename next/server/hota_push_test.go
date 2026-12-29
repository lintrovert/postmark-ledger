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
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

func pushTestSite(t *testing.T) (*Server, *rsa.PrivateKey, hota.Config, hota.Manifest) {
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
	t.Setenv("POSTMARK_HOTA_TOKEN", "isolated-header")
	cfg := hota.FixtureConfig(t, filepath.Join(dir, "hota-publisher.pub"))
	s.updates.Close()
	// 使用演示账号库和临时 RSA 发布公钥，仅测试手动接收。
	s.updates = hota.New(cfg, true, false)
	return s, key, cfg, hota.Manifest{Format: 1, App: "postmark-ledger", Domain: "otahelp.npcteam.com", Edition: hota.Edition, Channel: "release", Version: "2.1.0.release", Published: time.Now().Unix() - 30, Expires: time.Now().Unix() + 3600, Notes: "新版发布 / 中文\n<b>仅为文字</b>", Bytes: 999, Hash: strings.Repeat("a", 64), Platform: hota.Platform}
}
func pushFixture(t *testing.T, key *rsa.PrivateKey, payload []byte) []byte {
	t.Helper()
	h := sha256.Sum256(payload)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string][]byte{"payload": payload, "signature": sig})
	return raw
}
func pushCall(t *testing.T, s *Server, method, path, media string, body []byte, want int) {
	t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", media)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != want || len(w.Result().Cookies()) != 0 || w.Body.Len() != 0 {
		t.Fatalf("通知请求 %s %s 预期 %d，实际 %d，响应内容 %d 字节", method, path, want, w.Code, w.Body.Len())
	}
}
func TestPushProtocolTargetsAndIdempotence(t *testing.T) {
	s, key, cfg, n := pushTestSite(t)
	send := func(v hota.Manifest, status int) {
		t.Helper()
		raw, _ := json.Marshal(v)
		pushCall(t, s, "POST", hota.PushPath, "application/json; charset=UTF-8", pushFixture(t, key, raw), status)
	}
	send(n, 404)
	if err := s.updates.Configure("release", "manual", true); err != nil {
		t.Fatal(err)
	}
	pushCall(t, s, "GET", hota.PushPath, "application/json", nil, 405)
	pushCall(t, s, "POST", hota.PushPath, "text/plain", []byte("payload"), 415)
	pushCall(t, s, "POST", hota.PushPath, "application/json", nil, 400)
	pushCall(t, s, "POST", hota.PushPath, "application/json", bytes.Repeat([]byte{'x'}, 65537), 400)
	pushCall(t, s, "POST", hota.PushPath, "application/json", []byte(`{"payload":"aA==","signature":"bQ=="}`), 403)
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
		send(copy, 403)
	}
	raw, _ := json.Marshal(n)
	for _, bad := range []string{`"url":"https://bad.example.invalid/",`, `"app":"73desk",`, `"APP":"postmark-ledger",`, `"install":true,`, `"build":123,`, `"minimum_build":1,`} {
		msg := append([]byte("{"+bad), raw[1:]...)
		pushCall(t, s, "POST", hota.PushPath, "application/json", pushFixture(t, key, msg), 403)
	}
	send(n, 204)
	legacy := testSitePage(s, "POST", "/index.php?view=hota-push")
	if legacy.Code != 404 {
		t.Fatal("旧路由不应接收通知")
	}
	state := s.updates.Status()
	if !state.Ready || state.Installing || !state.AcceptPush || state.Available == nil || state.Available.Notes != n.Notes {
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
	send(n, 204)
	if s.updates.News(true).Available != nil {
		t.Fatal("重复推送不得覆盖暂缓选择")
	}
	s.updates.Close()
	s.updates = hota.New(cfg, true, false)
	if !s.updates.Status().Deferred || s.updates.News(true).Available != nil {
		t.Fatal("重启应保留管理员选择")
	}
	swapped := n
	swapped.Hash = strings.Repeat("b", 64)
	send(swapped, 403)
	swapped.Version = "2.0.2.release"
	send(swapped, 403)
	swapped.Version = "2.2.0.release"
	send(swapped, 204)
	if s.updates.News(true).Available == nil {
		t.Fatal("下一版本应该重新提醒")
	}
	if s.updates.Configure("beta", "manual", true) != nil {
		t.Fatal("切换通道失败")
	}
	send(n, 403)
	swapped.Version = "2.2.1.beta"
	swapped.Channel = "beta"
	swapped.Platform = ""
	send(swapped, 403)
	swapped.Platform = hota.Platform
	send(swapped, 204)
	if err := s.updates.Configure("release", "manual", true); err != nil {
		t.Fatal(err)
	}
	if available := s.updates.News(true).Available; available == nil || available.Version != "2.2.0.release" {
		t.Fatal("切换通道后应恢复各自的已验证通知")
	}
	if err := s.updates.Configure("release", "manual", false); err != nil {
		t.Fatal(err)
	}
	send(n, 404)
}

func TestPushPHPOpenSSLInterop(t *testing.T) {
	php := os.Getenv("POSTMARK_TEST_PHP")
	if php == "" {
		t.Skip("可设置 POSTMARK_TEST_PHP 运行 PHP OpenSSL 互操作测试")
	}
	s, key, _, n := pushTestSite(t)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "fixture.pem")
	if err = os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.updates.Configure("release", "manual", true); err != nil {
		t.Fatal(err)
	}
	code := `$m=json_decode(stream_get_contents(STDIN),true,8,JSON_THROW_ON_ERROR);
 $raw=json_encode($m,JSON_UNESCAPED_UNICODE|JSON_THROW_ON_ERROR);
 $key=openssl_pkey_get_private(file_get_contents($argv[1]));
 if(!openssl_sign($raw,$sig,$key,OPENSSL_ALGO_SHA256))exit(2);
 echo json_encode(['payload'=>base64_encode($raw),'signature'=>base64_encode($sig)],JSON_UNESCAPED_SLASHES);`
	for _, app := range []string{"73desk", "postmark-ledger"} {
		msg := n
		if app == "73desk" {
			msg.App = app
			msg.Domain = hota.Domain
			msg.Edition = "standard"
		}
		raw, _ := json.Marshal(msg)
		cmd := exec.CommandContext(t.Context(), php, "-r", code, file)
		cmd.Stdin = bytes.NewReader(raw)
		signed, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		want := http.StatusNoContent
		if app == "73desk" {
			want = 403
		}
		pushCall(t, s, "POST", hota.PushPath, "application/json", signed, want)
	}
	if got := s.updates.News(true).Available; got == nil || got.Notes != n.Notes {
		t.Fatal("OpenSSL 通知的原始字节或纯文本内容不一致")
	}
}

func checkMySQLUpdateControls(t *testing.T, s *Server, admin *http.Cookie) {
	t.Helper()
	_, key, cfg, n := pushTestSite(t)
	saved := s.updates
	s.updates = hota.New(cfg, true, false)
	defer func() { s.updates.Close(); s.updates = saved }()
	channel := "release"
	protected := func(pass, policy string, allow, consent bool, code int) {
		t.Helper()
		payload := map[string]any{"action": "settings", "channel": channel, "policy": policy, "accept_push": allow}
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
	protected("SamplePass123!", "auto", true, false, 422)
	if s.updates.Status().Automatic {
		t.Fatal("未授权开启自动更新")
	}
	protected("SamplePass123!", "auto", true, true, 200)
	protected("", "auto", false, false, 200)
	protected("", "auto", true, false, 200)
	if !s.updates.Status().Automatic {
		t.Fatal("单独切换接收不应改变策略")
	}
	channel = "beta"
	protected("", "auto", true, true, 422)
	protected("SamplePass123!", "auto", true, false, 422)
	protected("", "manual", true, false, 200)
	channel = "release"
	protected("", "manual", true, false, 200)
	if s.updates.Status().Automatic {
		t.Fatal("关闭自动更新不应要求密码")
	}
	state, _ := coreRequest(t, s, admin, "GET", "/api/hota", "", 200)
	if state["accept_push"] != true || state["ready"] != true || state["push_url"] != "https://example.invalid/api/hota/push" {
		t.Fatal("管理员应能授权接收日志并使用设置中保存的站点地址")
	}
	payload, _ := json.Marshal(n)
	pushCall(t, s, "POST", hota.PushPath, "application/json", pushFixture(t, key, payload), 204)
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
	pushCall(t, s, "POST", hota.PushPath, "application/json", pushFixture(t, key, payload), 404)
}
