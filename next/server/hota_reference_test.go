package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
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

// 指向不含业务数据的 73Desk 发行副本。通过其原有 HTTP 入口验签，所有数据库和密钥均为临时文件。
func TestPush73DeskContract(t *testing.T) {
	php, root := os.Getenv("POSTMARK_TEST_PHP"), os.Getenv("POSTMARK_TEST_73DESK")
	if php == "" || root == "" {
		t.Skip("指定 POSTMARK_TEST_PHP 和 POSTMARK_TEST_73DESK 可对照两个接收器")
	}
	if !filepath.IsAbs(root) || !filepath.IsAbs(php) {
		t.Fatal("请为 PHP 和测试副本使用绝对路径")
	}
	s, key, cfg, letter := pushTestSite(t)
	app := httptest.NewServer(s)
	defer app.Close()
	temp := t.TempDir()
	run := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), php, append([]string{"-d", "allow_url_fopen=0", "-d", "disable_functions=curl_exec", "-d", "session.save_path=" + temp}, args...)...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "QSL_ADMIN_DATA_DIR="+temp, "QSL_ADMIN_HOTA_PUBLIC_KEY="+filepath.Join(cfg.Dir, "hota-publisher.pub"), "QSL_ADMIN_SESSION_NAME=fixture_hota", "QSL_ADMIN_SCAN_ENABLED=0", "QSL_ADMIN_SCAN_MODEL=")
		return cmd
	}
	meta, err := run("-r", `require 'lib/runtime.php';echo json_encode([HOTA_PRODUCT,HOTA_DOMAIN,DESK_EDITION,HOTA_PUSH_PATH,DESK_SCHEMA]);`).Output()
	if err != nil {
		t.Fatal("读取对照产品定义失败", err)
	}
	var target []any
	if json.Unmarshal(meta, &target) != nil || len(target) != 5 || target[0] != "73desk" || target[1] != hota.Domain || "/"+fmt.Sprint(target[3]) != hota.PushPath {
		t.Fatal("73Desk HOTA Push v1 标识或路径已改变")
	}
	edition := fmt.Sprint(target[2])
	if edition != "standard" && edition != "private" {
		t.Fatal("对照程序发行版未知")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	ref := "http://" + addr
	cmd := run("-S", addr, "-t", "public")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for deadline := time.Now().Add(6 * time.Second); ; {
		conn, err := net.DialTimeout("tcp4", addr, 200*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("对照 HTTP 服务未启动")
		}
		time.Sleep(35 * time.Millisecond)
	}
	set := func(enabled bool, channel string) {
		phpCode := `require 'lib/app.php';$db=database();$s=hotaRead($db);$s["channel"]=$argv[1];$s["policy"]="manual";$s["accept_push"]=$argv[2]==="true";hotaSave($db,$s);`
		if err := run("-r", phpCode, channel, fmt.Sprint(enabled)).Run(); err != nil {
			t.Fatal("设置隔离参考服务失败", err)
		}
		if err := s.updates.Configure(channel, "manual", enabled); err != nil {
			t.Fatal(err)
		}
	}
	signed := func(d map[string]any) []byte {
		b, err := json.MarshalIndent(d, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return pushFixture(t, key, b)
	}
	// 旧 PHP 对照夹具只用于 HTTP 互操作测试，邮迹始终使用三段数字与通道名。
	fixtureVersion := func(appName, core, channel string) string {
		if appName == "73desk" {
			if channel == "release" {
				return core
			}
			return core + "-beta.1"
		}
		return core + "." + channel
	}
	stamp := func(appName string) map[string]any {
		n := map[string]any{"format": 1, "app": appName, "channel": "release", "version": fixtureVersion(appName, "3.1.0", "release"), "notes": "跨程序对照 / 原始字节 ✓", "published": letter.Published, "expires": letter.Expires, "bytes": letter.Bytes, "sha256": letter.Hash}
		if appName == "73desk" {
			n["domain"] = target[1]
			n["edition"] = edition
			n["schema"] = target[4]
		} else {
			n["domain"] = hota.Domain
			n["edition"] = hota.Edition
			n["platform"] = hota.Platform
		}
		return n
	}
	requests := 0
	send := func(base, method, path, media string, body []byte, want int) {
		t.Helper()
		req, err := http.NewRequest(method, base+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", media)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		requests++
		if res.Header.Get("Cache-Control") != "no-store" || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") || want == 405 && res.Header.Get("Allow") != "POST" {
			t.Fatalf("%s %s 更新响应头异常", base, method)
		}
		if res.StatusCode != want || len(res.Cookies()) != 0 {
			t.Fatalf("%s %s 预期 %d 实际 %d，响应 Cookie 数 %d", base, path, want, res.StatusCode, len(res.Cookies()))
		}
	}
	runBoth := func(base, appName, other string) {
		n := stamp(appName)
		data := signed(n)
		post := func(data []byte, code int) {
			t.Helper()
			send(base, "POST", hota.PushPath, "application/json; charset=UTF-8", data, code)
		}
		send(base, "GET", hota.PushPath, "application/json", nil, 405)
		send(base, "POST", hota.PushPath, "text/plain", data, 415)
		post(nil, 400)
		post(bytes.Repeat([]byte("A"), 65537), 400)
		post([]byte(`{"payload":"MA==","signature":"YQ=="}`), 403)
		post(append([]byte(`{"payload":"MA==",`), data[1:]...), 403)
		var wrapper map[string][]byte
		if err := json.Unmarshal(data, &wrapper); err != nil {
			t.Fatal(err)
		}
		array := make([]int, len(wrapper["signature"]))
		for i, b := range wrapper["signature"] {
			array[i] = int(b)
		}
		invalid, _ := json.Marshal(map[string]any{"signature": array, "payload": wrapper["payload"]})
		post(invalid, 403)
		var fields map[string]string
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"payload", "signature"} {
			fields[k] += "\n"
			wrapped, _ := json.Marshal(fields)
			post(wrapped, 403)
			fields[k] = strings.TrimSpace(fields[k])
		}
		post(signed(stamp(other)), 403)
		for _, edit := range []func(map[string]any){
			func(x map[string]any) { x["app"] = other },
			func(x map[string]any) { x["domain"] = "other.example.invalid" },
			func(x map[string]any) { x["edition"] = "unknown" },
			func(x map[string]any) { x["channel"] = "beta" },
			func(x map[string]any) { x["version"] = "3.2.0-beta.1" },
			func(x map[string]any) { x["expires"] = letter.Published + 1 },
			func(x map[string]any) { x["url"] = "https://not-allowed.example.invalid" },
			func(x map[string]any) { x["sha256"] = "invalid" },
		} {
			copy := stamp(appName)
			edit(copy)
			post(signed(copy), 403)
		}
		post(data, 204)
		post(data, 204)
		post(append(bytes.Clone(data), bytes.Repeat([]byte(" "), 65536-len(data))...), 204)
		n["sha256"] = strings.Repeat("c", 64)
		post(signed(n), 403)
		newer := stamp(appName)
		newer["version"] = fixtureVersion(appName, "3.1.1", "release")
		post(signed(newer), 403)
		newer["sha256"] = strings.Repeat("d", 64)
		newer["published"] = letter.Published - 1
		post(signed(newer), 403)
		older := stamp(appName)
		older["version"] = fixtureVersion(appName, "0.0.1", "release")
		post(signed(older), 204)
	}
	set(false, "release")
	for _, base := range []string{app.URL, ref} {
		send(base, "POST", hota.PushPath, "application/json", nil, 404)
	}
	set(true, "release")
	runBoth(ref, "73desk", hota.Product)
	runBoth(app.URL, hota.Product, "73desk")
	set(true, "beta")
	for base, product := range map[string]string{ref: "73desk", app.URL: hota.Product} {
		n := stamp(product)
		send(base, "POST", hota.PushPath, "application/json", signed(n), 403)
		n["channel"] = "beta"
		n["version"] = "3.2.0-rc1"
		send(base, "POST", hota.PushPath, "application/json", signed(n), 403)
		n["version"] = fixtureVersion(product, "3.2.0", "beta")
		n["sha256"] = strings.Repeat("b", 64)
		send(base, "POST", hota.PushPath, "application/json", signed(n), 204)
	}
	t.Logf("73Desk %s / 邮迹 %s，两端共验证 %d 次 HTTP 响应", edition, hota.Edition, requests)
}
