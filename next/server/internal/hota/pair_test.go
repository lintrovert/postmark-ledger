package hota

import (
	"bytes"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	samplePairKey   = "npcpair_isolated-fixture-key-000000000000000000000"
	samplePairToken = "npcsite_isolated-fixture-token-0000000000000000000"
)

// pairingFixture 返回受限发行版配置和模拟更新中心的标准响应。
func pairingFixture(t *testing.T) (Config, *rsa.PrivateKey, map[string]any) {
	t.Helper()
	c, key := testConfig(t)
	c.Edition = "private"
	c.Dir = filepath.Join(t.TempDir(), "pairing")
	return c, key, map[string]any{"format": 1, "app": Product, "edition": "private", "channel": "beta", "platform": Platform,
		"domain": Domain, "site": "https://letter.example.invalid/", "token": samplePairToken, "fingerprint": c.fingerprint()}
}
func answer(t *testing.T, code int, v any) transportFunc {
	return func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != Source+PairPath || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("对接请求目标或请求头异常", r.Method, r.URL)
		}
		raw, _ := io.ReadAll(r.Body)
		var in map[string]string
		if json.Unmarshal(raw, &in) != nil || len(in) != 4 || in["key"] != samplePairKey || in["app"] != Product || in["edition"] != "private" || in["platform"] != Platform || len(raw) > 4096 {
			t.Error("对接请求字段异常")
		}
		out, _ := json.Marshal(v)
		return reply(code, out), nil
	}
}
func hubError(code string) map[string]any {
	return map[string]any{"error": map[string]string{"code": code, "message": "远端文字 " + samplePairToken}}
}

func TestPairSuccessAndRestart(t *testing.T) {
	c, key, good := pairingFixture(t)
	m := New(c, true, false)
	defer m.Close()
	if s := m.Status(); !s.Ready || s.Paired || s.AcceptPush {
		t.Fatal("新安装应可用但未对接")
	}
	m.config.transport = transportFunc(func(*http.Request) (*http.Response, error) {
		t.Error("未对接的受限发行版不应请求更新源")
		return reply(404, nil), nil
	})
	if err := m.Check(t.Context(), false); err == nil || !strings.Contains(err.Error(), "尚未对接") {
		t.Fatal("未提示先对接", err)
	}
	if err := m.Configure("release", "notify", false); err != nil {
		t.Fatal(err)
	}
	m.config.transport = answer(t, 200, good)
	if err := m.Pair(t.Context(), Source+"/", samplePairKey); err != nil {
		t.Fatal(err)
	}
	s := m.Status()
	if !s.Paired || s.Channel != "beta" || !s.AcceptPush || s.Policy != "notify" || s.PairedSite != good["site"] || s.PairedTo != "beta" || s.PairedAt == 0 || s.Problem != "" {
		t.Fatalf("对接状态异常 %+v", s)
	}
	view, _ := json.Marshal(s)
	if bytes.Contains(view, []byte("npcsite_")) || bytes.Contains(view, []byte("npcpair_")) {
		t.Fatal("状态中出现凭据")
	}
	files, err := os.ReadDir(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		raw, _ := os.ReadFile(filepath.Join(c.Dir, f.Name()))
		if bytes.Contains(raw, []byte("npcsite_")) || bytes.Contains(raw, []byte("npcpair_")) {
			t.Fatal("凭据以明文写入", f.Name())
		}
		if strings.HasPrefix(f.Name(), ".hota-") {
			t.Fatal("残留临时文件")
		}
	}
	// 旧启动器会严格解析偏好文件，不能在其中加入新字段。
	raw, _ := os.ReadFile(filepath.Join(c.Dir, "preferences.json"))
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		t.Fatal("偏好无效")
	}
	for name := range fields {
		if !strings.Contains(" edition Channel Policy AcceptPush DeferredByChannel Highest Accepted ", " "+name+" ") {
			t.Fatal("偏好文件新增了旧启动器不识别的字段", name)
		}
	}
	m.Close()

	// 重启后解密凭据，只在 GET 更新源时使用。
	data := testZIP(t, []byte("fixture"), "2.0.1.beta")
	n := manifestFor(data, "2.0.1.beta")
	n.Edition, n.Channel = "private", "beta"
	signed, _ := json.Marshal(signFor(n, key))
	code := 200
	c.transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+samplePairToken || r.URL.Host != Domain {
			t.Error("更新源请求未使用对接凭据")
		}
		return reply(code, signed), nil
	})
	again := New(c, true, false)
	defer again.Close()
	if !again.Status().Paired {
		t.Fatal("重启后对接丢失")
	}
	if err := again.Check(t.Context(), false); err != nil || again.Status().Available == nil {
		t.Fatal("对接后无法检查更新", err)
	}
	code = 404
	if err := again.Check(t.Context(), false); err == nil || err.Error() != "尚无更新，或对接已失效" {
		t.Fatal("404 提示不准确", err)
	}
	if again.receive(signed) != 204 {
		t.Fatal("对接后应接收推送")
	}
}

func TestPairFailuresKeepSettings(t *testing.T) {
	c, _, good := pairingFixture(t)
	c.transport = answer(t, 200, good)
	m := New(c, true, false)
	defer m.Close()
	if err := m.Pair(t.Context(), Source, samplePairKey); err != nil {
		t.Fatal(err)
	}
	if err := m.Configure("release", "manual", false); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		var all strings.Builder
		for _, f := range []string{"preferences.json", pairFile, pairKeyFile} {
			raw, err := os.ReadFile(filepath.Join(c.Dir, f))
			if err != nil {
				t.Fatal(err)
			}
			all.Write(raw)
		}
		state, _ := json.Marshal(m.Status())
		return all.String() + string(state) + m.config.token
	}
	before := snapshot()
	with := func(k string, v any) map[string]any {
		out := map[string]any{}
		for name, value := range good {
			out[name] = value
		}
		out[k] = v
		return out
	}
	redirect := func(*http.Request) (*http.Response, error) {
		r := reply(307, nil)
		r.Header.Set("Location", "https://other.example.invalid/")
		return r, nil
	}
	for name, tc := range map[string]struct {
		hub  transportFunc
		want string
	}{
		"无效":   {answer(t, 404, hubError("invalid_key")), "刷新对接"},
		"范围":   {answer(t, 409, hubError("scope_mismatch")), "Key 未消耗"},
		"限流":   {answer(t, 429, hubError("rate_limited")), "一分钟"},
		"不可用":  {answer(t, 503, hubError("unavailable")), "同一个 Key"},
		"格式":   {answer(t, 400, hubError("invalid_request")), "程序版本"},
		"网关":   {answer(t, 502, "bad gateway"), "HTTP 502"},
		"重定向":  {redirect, "HTTP 307"},
		"断网":   {func(*http.Request) (*http.Response, error) { return nil, errors.New("offline " + samplePairKey) }, "未收到"},
		"超长":   {answer(t, 200, with("extra", strings.Repeat("x", pairLimit))), "无法识别"},
		"非对象":  {answer(t, 200, "text"), "无法识别"},
		"协议":   {answer(t, 200, with("format", 2)), "范围"},
		"应用":   {answer(t, 200, with("app", "73desk")), "范围"},
		"发行版":  {answer(t, 200, with("edition", "community")), "范围"},
		"平台":   {answer(t, 200, with("platform", "")), "范围"},
		"域名":   {answer(t, 200, with("domain", "other.example.invalid")), "范围"},
		"指纹":   {answer(t, 200, with("fingerprint", strings.Repeat("0", 64))), "公钥"},
		"缺指纹":  {answer(t, 200, with("fingerprint", "")), "公钥"},
		"通道":   {answer(t, 200, with("channel", "nightly")), "不完整"},
		"令牌":   {answer(t, 200, with("token", "npcsite_x\r\nX: y")), "不完整"},
		"站点地址": {answer(t, 200, with("site", "http://letter.example.invalid/")), "不完整"},
	} {
		m.config.transport = tc.hub
		err := m.Pair(t.Context(), Source, samplePairKey)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "npcsite_") || strings.Contains(err.Error(), "npcpair_") {
			t.Error(name, err)
		}
		if snapshot() != before {
			t.Fatal("失败改变了原有设置", name)
		}
	}
	m.config.transport = func() transportFunc {
		return func(*http.Request) (*http.Response, error) {
			t.Error("无效输入不应联网")
			return reply(500, nil), nil
		}
	}()
	for _, hub := range []string{"", "http://" + Domain, "https://other.example.invalid", "https://" + Domain + ".evil.invalid", "https://user@" + Domain, "https://" + Domain + ":8443", "https://" + Domain + "/x", "https://" + Domain + "/?a=1", "https://" + Domain + "?"} {
		if m.Pair(t.Context(), hub, samplePairKey) == nil {
			t.Error("接受了其他地址", hub)
		}
	}
	for _, key := range []string{"", "npcpair_", samplePairToken, samplePairKey + "\n", "npcpair_" + strings.Repeat("a", 121)} {
		if m.Pair(t.Context(), Source, key) == nil {
			t.Error("接受了无效 Key")
		}
	}
}

// 凭据无法落盘时，更新中心已经用掉 Key，本地必须保持原状并提示刷新。
func TestPairSaveFailure(t *testing.T) {
	for _, blocked := range []string{"preferences.json", pairFile} {
		t.Run(blocked, func(t *testing.T) {
			c, _, good := pairingFixture(t)
			m := New(c, true, false)
			defer m.Close()
			if err := m.Configure("release", "notify", false); err != nil {
				t.Fatal(err)
			}
			prefs, _ := os.ReadFile(filepath.Join(c.Dir, "preferences.json"))
			target := filepath.Join(c.Dir, blocked)
			ok := answer(t, 200, good)
			m.config.transport = transportFunc(func(r *http.Request) (*http.Response, error) {
				// 预检之后才让目标无法替换，模拟响应到达后的写入失败。
				_ = os.Remove(target)
				if err := os.MkdirAll(filepath.Join(target, "busy"), 0700); err != nil {
					t.Fatal(err)
				}
				return ok(r)
			})
			err := m.Pair(t.Context(), Source, samplePairKey)
			if err == nil || !strings.Contains(err.Error(), "刷新对接") || !strings.Contains(err.Error(), "原有设置不变") {
				t.Fatal(err)
			}
			s := m.Status()
			if s.Paired || s.Channel != "release" || s.Policy != "notify" || s.AcceptPush || m.config.token != "" {
				t.Fatalf("保存失败后状态已改变 %+v", s)
			}
			if blocked == pairFile {
				after, _ := os.ReadFile(filepath.Join(c.Dir, "preferences.json"))
				if !bytes.Equal(prefs, after) {
					t.Fatal("偏好没有恢复")
				}
			}
		})
	}
	// 目录不可用时不能发出请求，避免白白用掉 Key。
	c, _, _ := pairingFixture(t)
	m := New(c, true, false)
	defer m.Close()
	if err := os.MkdirAll(filepath.Join(c.Dir, pairKeyFile, "busy"), 0700); err != nil {
		t.Fatal(err)
	}
	m.config.transport = transportFunc(func(*http.Request) (*http.Response, error) {
		t.Error("不应使用 Key")
		return reply(500, nil), nil
	})
	if err := m.Pair(t.Context(), Source, samplePairKey); err == nil || !strings.Contains(err.Error(), "尚未使用") {
		t.Fatal(err)
	}
}

func TestPairCorruptedCredential(t *testing.T) {
	c, _, good := pairingFixture(t)
	c.transport = answer(t, 200, good)
	m := New(c, true, false)
	if err := m.Pair(t.Context(), Source, samplePairKey); err != nil {
		t.Fatal(err)
	}
	m.Close()
	other := c
	other.Edition = "community"
	if _, err := other.loadPairing(); err == nil {
		t.Fatal("凭据应绑定发行版")
	}
	for _, broken := range []string{pairFile, pairKeyFile} {
		if err := os.WriteFile(filepath.Join(c.Dir, broken), []byte("broken"), 0600); err != nil {
			t.Fatal(err)
		}
		m = New(c, true, false)
		s := m.Status()
		if !s.Ready || s.Paired || s.PairProblem == "" || m.config.token != "" {
			t.Fatalf("损坏的凭据处理异常 %+v", s)
		}
		if err := m.Pair(t.Context(), Source, samplePairKey); err != nil || m.Status().PairProblem != "" || !m.Status().Paired {
			t.Fatal("应能重新对接", err)
		}
		m.Close()
	}
}

// 对接期间拒绝其他更新操作，避免用旧设置覆盖结果。
func TestPairExclusive(t *testing.T) {
	c, _, good := pairingFixture(t)
	m := New(c, true, false)
	defer m.Close()
	ok := answer(t, 200, good)
	m.config.transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if m.Configure("release", "manual", false) != busy || m.Check(t.Context(), false) != busy || m.Pair(t.Context(), Source, samplePairKey) != busy {
			t.Error("对接期间允许了其他操作")
		}
		return ok(r)
	})
	if err := m.Pair(t.Context(), Source, samplePairKey); err != nil {
		t.Fatal(err)
	}
}

// 由 tests/hub.cjs 启动，连接同一台机器上隔离的真实更新中心。
func TestPairLocalHub(t *testing.T) {
	origin, key, pub := os.Getenv("POSTMARK_TEST_HUB_ORIGIN"), os.Getenv("POSTMARK_TEST_HUB_KEY"), os.Getenv("POSTMARK_TEST_HUB_PUBLIC")
	if origin == "" {
		t.Skip("由 tests/hub.cjs 运行")
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("只允许本机更新中心")
	}
	c := FixtureConfig(t, pub)
	c.Dir = filepath.Join(t.TempDir(), "state")
	c.transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" || r.URL.Host != Domain {
			t.Error("请求离开更新域名")
		}
		next := r.Clone(r.Context())
		next.URL.Scheme, next.URL.Host, next.Host = u.Scheme, u.Host, u.Host
		return http.DefaultTransport.RoundTrip(next)
	})
	m := New(c, true, false)
	defer m.Close()
	if err = m.Pair(t.Context(), Source, key); err != nil {
		t.Fatal(err)
	}
	if err = m.Check(t.Context(), false); err != nil {
		t.Fatal("对接后读取更新源失败", err)
	}
	if s := m.Status(); !s.Paired || s.Channel != "beta" || !s.AcceptPush || s.Policy != "manual" {
		t.Fatalf("状态异常 %+v", s)
	}
	r, err := m.config.latest(t.Context(), "beta")
	if err != nil || r.Version != Version || r.Notes != CurrentNotes {
		t.Fatal("更新中心版本不一致", err)
	}
	if data, e := m.config.get(t.Context(), "beta", r.filename(), r.Bytes); e != nil || !r.matches(data) {
		t.Fatal("安装包下载校验失败", e)
	}
	if err = m.Pair(t.Context(), Source, key); err == nil || !strings.Contains(err.Error(), "已使用") {
		t.Fatal("Key 不能重复使用", err)
	}
	if !m.Status().Paired {
		t.Fatal("重复使用 Key 影响了原对接")
	}
}
