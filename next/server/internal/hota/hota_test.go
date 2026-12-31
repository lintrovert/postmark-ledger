package hota

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(code int, data []byte) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header), ContentLength: int64(len(data))}
}
func testConfig(t *testing.T) (Config, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Dir: filepath.Join(t.TempDir(), "hota"), Edition: "community", key: &key.PublicKey}
	if err = cfg.Prepare(""); err != nil {
		t.Fatal(err)
	}
	return cfg, key
}
func testZIP(t *testing.T, bin []byte, version string, extra ...string) []byte {
	t.Helper()
	var output bytes.Buffer
	w := zip.NewWriter(&output)
	put := func(name string, data []byte) {
		file, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	put(executable(), bin)
	put("web/index.html", []byte(`<div id="app"></div><script src="/assets/build.js"></script>`))
	put("web/assets/build.js", []byte(version))
	for _, name := range extra {
		if name == "link" {
			h := &zip.FileHeader{Name: "web/assets/link.js"}
			h.SetMode(os.ModeSymlink | 0600)
			f, err := w.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.WriteString(f, "../../secret")
		} else {
			put(name, []byte("test"))
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
func manifestFor(data []byte, version string) Manifest {
	sum := sha256.Sum256(data)
	return Manifest{Format: 1, App: Product, Domain: Domain, Edition: "community", Channel: "release", Platform: Platform, Version: version, Published: time.Now().Unix() - 2, Expires: time.Now().Unix() + 3600, Notes: "修正站点设置\n测试内容仅作纯文本显示。", Bytes: int64(len(data)), Hash: hex.EncodeToString(sum[:])}
}
func signFor(m Manifest, key *rsa.PrivateKey) envelope {
	raw, _ := json.Marshal(m)
	sum := sha256.Sum256(raw)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return envelope{Payload: raw, Signature: sig}
}
func useFeed(c *Config, m Manifest, key *rsa.PrivateKey, data []byte) {
	signed, _ := json.Marshal(signFor(m, key))
	c.transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		prefix := Source + "/" + Product + "/v1/" + c.Edition + "/" + m.Channel + "/" + Platform + "/"
		if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			return reply(403, nil), nil
		}
		switch r.URL.String() {
		case prefix + "latest.json":
			return reply(200, signed), nil
		case prefix + m.Hash + ".zip":
			return reply(200, data), nil
		}
		return reply(404, nil), nil
	})
}
func TestSignedManifestBoundaries(t *testing.T) {
	c, key := testConfig(t)
	original := manifestFor([]byte("demo"), "2.0.1.release")
	signed := signFor(original, key)
	if _, err := c.verify(signed, "release", true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.verify(signed, "beta", true); err == nil {
		t.Fatal("禁止跨通道")
	}
	signed.Payload[10] ^= 1
	if _, err := c.verify(signed, "release", true); err == nil {
		t.Fatal("接受篡改的清单")
	}
	for name, edit := range map[string]func(*Manifest){
		"发行版":      func(m *Manifest) { m.Edition = "private" },
		"平台":       func(m *Manifest) { m.Platform = "unsupported" },
		"产品":       func(m *Manifest) { m.App = "another" },
		"更新域名":     func(m *Manifest) { m.Domain = "unrelated.example.invalid" },
		"协议":       func(m *Manifest) { m.Format = 2 },
		"测试版混入稳定版": func(m *Manifest) { m.Version = "2.0-beta1" },
		"过期":       func(m *Manifest) { m.Published -= 86400; m.Expires = m.Published + 60 },
		"未来时间":     func(m *Manifest) { m.Published += 600 },
		"错误摘要":     func(m *Manifest) { m.Hash = "../private" },
		"无版本":      func(m *Manifest) { m.Version = "" },
		"压缩包超限":    func(m *Manifest) { m.Bytes = maxBundle + 1 },
	} {
		m := original
		edit(&m)
		if _, err := c.verify(signFor(m, key), "release", true); err == nil {
			t.Error("未拦截", name)
		}
	}
	hits := 0
	c.transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		hits++
		if r.URL.Path != "/postmark-ledger/v1/community/beta/"+Platform+"/latest.json" || r.Header.Get("Authorization") != "" {
			t.Error("公开更新源的路径或请求头不正确")
		}
		resp := reply(302, nil)
		resp.Header.Set("Location", "https://other.example.invalid/")
		return resp, nil
	})
	if _, err := c.latest(t.Context(), "beta"); err == nil || hits != 1 {
		t.Fatal("更新请求不应跟随重定向")
	}
	c.Edition = "private"
	if _, err := c.latest(t.Context(), "beta"); c.Problem() == "" || err == nil || hits != 1 {
		t.Fatal("本程序只能读取自己的更新")
	}
}

func TestBundlePolicy(t *testing.T) {
	c, key := testConfig(t)
	for _, extra := range []string{"../outside", "/absolute", "C:/test", "postmark.key", "web/assets/config.json", "web/assets/build.js", "web/assets/BUILD.JS", "database/init.sql", "web/assets/a:b.js", "link"} {
		b := testZIP(t, []byte("sample"), "2.0.1.release", extra)
		r, err := c.verify(signFor(manifestFor(b, "2.0.1.release"), key), "release", true)
		if err != nil {
			t.Fatal(err)
		}
		if inspectBundle(b, r, "") == nil {
			t.Error("非法更新内容被允许", extra)
		}
	}
	b := testZIP(t, []byte("sample"), "2.0.1.release")
	r, err := c.verify(signFor(manifestFor(b, "2.0.1.release"), key), "release", true)
	if err != nil {
		t.Fatal(err)
	}
	b[4] ^= 1
	if inspectBundle(b, r, "") == nil {
		t.Fatal("摘要异常应在解压前失败")
	}
	if err := c.Prepare(filepath.Dir(c.Dir)); err == nil {
		t.Fatal("不得放在静态目录")
	}
}
func TestSelectionAutomaticAndReplay(t *testing.T) {
	c, key := testConfig(t)
	b := testZIP(t, []byte("example"), "2.0.10.release")
	m := manifestFor(b, "2.0.10.release")
	useFeed(&c, m, key, b)
	service := New(c, true, false)
	defer service.Close()
	if got := service.Status(); got.Automatic || got.Channel != "release" || !got.Ready {
		t.Fatalf("默认偏好异常 %+v", got)
	}
	ctx := t.Context()
	if err := service.Check(ctx, false); err != nil {
		t.Fatal(err)
	}
	if service.Status().Installing || service.News(true).Available == nil || service.News(false).Available != nil {
		t.Fatal("手动模式不能自动安装或向成员暴露未发布版本")
	}
	if service.Install(m.Version, "wrong") == nil {
		t.Fatal("安装前必须确认具体构建摘要")
	}
	if service.Defer(m.Hash) != nil || service.News(true).Available != nil {
		t.Fatal("暂缓后不应继续通知")
	}
	if service.Configure("beta", "auto", true) != nil || service.Status().Available != nil {
		t.Fatal("切换通道须清除旧提示")
	}
	if service.Configure("release", "manual", true) != nil {
		t.Fatal("切回稳定版失败")
	}
	old := m
	old.Version = "2.0.9.release"
	useFeed(&service.config, old, key, b)
	if service.Check(ctx, false) == nil || service.Status().Available != nil {
		t.Fatal("旧清单回放")
	}
	changed := m
	changed.Hash = strings.Repeat("a", 64)
	useFeed(&service.config, changed, key, b)
	if service.Check(ctx, false) == nil {
		t.Fatal("同一版本被替换")
	}
	b = testZIP(t, []byte("example-beta"), "2.0.11.release")
	m = manifestFor(b, "2.0.11.release")
	m.Channel = "beta"
	m.Version = "2.1.0.beta"
	useFeed(&service.config, m, key, b)
	if service.Configure("beta", "auto", true) != nil {
		t.Fatal("启用自动更新失败")
	}
	if service.Check(ctx, true) != nil {
		t.Fatal("定时检查失败")
	}
	select {
	case <-service.Restart():
	case <-time.After(5 * time.Second):
		t.Fatalf("未准备自动更新 %+v", service.Status())
	}
	if _, err := c.pending(Version); err != nil {
		t.Fatal(err)
	}
	if err := c.saveSlot(slot{Failed: m.Version, Result: "rolled_back"}); err != nil {
		t.Fatal(err)
	}
	retry := New(service.config, true, false)
	defer retry.Close()
	if err := retry.Check(ctx, true); err != nil {
		t.Fatal(err)
	}
	if s := retry.Status(); !s.Automatic || s.Channel != "beta" || !s.Deferred || s.Installing || s.Result != "rolled_back" {
		t.Fatalf("相同失败版本不得自动循环更新 %+v", s)
	}
}
func TestTamperedDownloadPreservesProgram(t *testing.T) {
	c, key := testConfig(t)
	b := testZIP(t, []byte("example"), "2.0.20.release")
	m := manifestFor(b, "2.0.20.release")
	b[12] ^= 1
	useFeed(&c, m, key, b)
	service := New(c, true, false)
	defer service.Close()
	if err := service.Check(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if err := service.Install(m.Version, m.Hash); err != nil {
		t.Fatal(err)
	}
	waitTest(t, func() bool { return !service.Status().Installing })
	if service.Status().Problem == "" {
		t.Fatal("下载被修改时需要提示原因")
	}
	if _, err := os.Stat(filepath.Join(c.Dir, "pending.json")); !os.IsNotExist(err) {
		t.Fatal("不应进入切换流程")
	}
	select {
	case <-service.Restart():
		t.Fatal("不能重启")
	default:
	}
}

func waitTest(t *testing.T, fn func() bool) {
	t.Helper()
	timeout := time.Now().Add(15 * time.Second)
	for time.Now().Before(timeout) {
		if fn() {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("等待隔离更新测试超时")
}

// 在隔离子进程中模拟同一产品的不同构建，不启动业务库或真实更新源。
func TestMain(m *testing.M) {
	if dir := os.Getenv("POSTMARK_TEST_HOTA_PROCESS"); dir != "" && IsWorker() {
		if len(os.Args) != 5 || os.Args[1] != "-addr" || os.Args[3] != "-web" {
			os.Exit(2)
		}
		b, err := os.ReadFile(filepath.Join(os.Args[4], "assets", "build.js"))
		if err != nil {
			os.Exit(3)
		}
		version := string(b)
		if version == "2.0.2.release" {
			os.Exit(4)
		}
		ready := 0
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/health":
				if !IsProbe(r) {
					http.Error(w, "forbidden", 403)
					return
				}
				fmt.Fprintf(w, `{"data":{"ok":true,"version":%q,"identity":%q}}`, version, "postmark-ledger-hota-v1/"+Edition+"/"+version+"/"+Platform+"/end")
			case "/api/site":
				io.WriteString(w, `{"data":{"product":"postmark"}}`)
			case "/":
				io.WriteString(w, `<div id="app"></div>`)
				ready++
				if ready == 3 {
					_ = writeAtomic(dir, "healthy", b)
				}
			case "/test-version":
				w.Write(b)
			}
		})
		go func() {
			for {
				trigger := filepath.Join(dir, "restart-test")
				if os.Remove(trigger) == nil {
					os.Exit(RestartCode)
				}
				time.Sleep(20 * time.Millisecond)
			}
		}()
		_ = http.ListenAndServe(os.Args[2], handler)
		os.Exit(5)
	}
	os.Exit(m.Run())
}
func TestUpgradeAndRollbackWithProcesses(t *testing.T) {
	if testing.Short() {
		t.Skip("短测不切换子进程")
	}
	cfg, key := testConfig(t)
	t.Setenv("POSTMARK_TEST_HOTA_PROCESS", cfg.Dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	web := t.TempDir()
	if err = os.Mkdir(filepath.Join(web, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = writeAtomic(filepath.Join(web, "assets"), "build.js", []byte(Version)); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- cfg.Supervise(ctx, addr, "internal.example.org", web) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(15 * time.Second):
			t.Error("隔离进程未结束")
		}
	}()
	waitVersion := func(id string) {
		waitTest(t, func() bool {
			b, _ := os.ReadFile(filepath.Join(cfg.Dir, "healthy"))
			return string(b) == id
		})
		if err := os.Remove(filepath.Join(cfg.Dir, "healthy")); err != nil {
			t.Fatal(err)
		}
	}
	waitVersion(Version)
	for _, id := range []string{"2.0.1.release", "2.0.2.release"} {
		data := testZIP(t, bin, id)
		m := manifestFor(data, id)
		feed := cfg
		useFeed(&feed, m, key, data)
		svc := New(feed, true, false)
		if err := svc.Check(t.Context(), false); err != nil {
			t.Fatal(err)
		}
		if err := svc.Install(m.Version, m.Hash); err != nil {
			t.Fatal(err)
		}
		select {
		case <-svc.Restart():
		case <-time.After(10 * time.Second):
			t.Fatalf("未切换 %+v", svc.Status())
		}
		svc.Close()
		if err := writeAtomic(cfg.Dir, "restart-test", []byte("test")); err != nil {
			t.Fatal(err)
		}
		waitVersion("2.0.1.release")
		expected := "installed"
		if id == "2.0.2.release" {
			expected = "rolled_back"
		}
		waitTest(t, func() bool { s, e := cfg.loadSlot(); return e == nil && s.Result == expected })
		s, _ := cfg.loadSlot()
		if s.Active == nil {
			t.Fatal("缺少活动版本")
		}
		installed, e := cfg.verify(*s.Active, "release", false)
		if e != nil || installed.Version != "2.0.1.release" {
			t.Fatal("没有保留最后一个可用版本")
		}
		response, err := http.Get("http://" + addr + "/test-version")
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if string(got) != "2.0.1.release" {
			t.Fatal("运行版本与安装记录不符")
		}
	}
}

// 停收标记写在旧版已有的字段中，旧启动器仍可读取偏好文件。
func TestAcceptSwitch(t *testing.T) {
	c, key := testConfig(t)
	b := testZIP(t, []byte("accept"), "2.0.12.release")
	m := manifestFor(b, "2.0.12.release")
	useFeed(&c, m, key, b)
	feed, hits := c.transport, 0
	c.transport = transportFunc(func(r *http.Request) (*http.Response, error) { hits++; return feed.RoundTrip(r) })
	// 旧版本留下的偏好没有停收标记，未开启推送也应照常接受更新。
	old := `{"Channel":"release","Policy":"notify","AcceptPush":false,"DeferredByChannel":null,"Highest":{},"Accepted":null}`
	if err := os.WriteFile(filepath.Join(c.Dir, "preferences.json"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	service := New(c, true, false)
	defer func() { service.Close() }()
	if s := service.Status(); !s.Ready || !s.Accept || s.Policy != "notify" {
		t.Fatalf("升级后原设置改变 %+v", s)
	}
	if err := service.Check(t.Context(), false); err != nil || !service.News(true).Monitor {
		t.Fatal("无法检查更新", err)
	}
	if err := service.Defer(m.Hash); err != nil {
		t.Fatal(err)
	}
	if err := service.Configure("release", "auto", false); err != nil {
		t.Fatal(err)
	}
	count := hits
	verify := func() {
		t.Helper()
		if s := service.Status(); s.Accept || s.Policy != "auto" || s.Available != nil {
			t.Fatalf("停收状态异常 %+v", s)
		}
		if n := service.News(true); n.Monitor || n.Available != nil {
			t.Fatal("停收后不应提醒")
		}
		if service.Check(t.Context(), true) != nil || service.Check(t.Context(), false) == nil || service.Install(m.Version, m.Hash) == nil || hits != count {
			t.Fatal("停收后不得检查或安装")
		}
	}
	verify()
	raw, err := os.ReadFile(filepath.Join(c.Dir, "preferences.json"))
	var keys map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &keys) != nil || len(keys) != 6 {
		t.Fatal("偏好文件的字段须与旧版一致")
	}
	service.Close()
	service = New(c, true, false)
	verify()
	if err := service.Configure("release", "manual", true); err != nil {
		t.Fatal(err)
	}
	if s := service.Status(); !s.Accept || s.Available == nil || !s.Deferred {
		t.Fatalf("重新开启应恢复更新和暂缓选择 %+v", s)
	}
}
