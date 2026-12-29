package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

func TestSingleSignedManifestToHandler(t *testing.T) {
	root := t.TempDir()
	t.Setenv("POSTMARK_HOTA_PUBLIC_KEY", filepath.Join(root, "hota-publisher.pub"))
	t.Setenv("POSTMARK_HOTA_DIR", filepath.Join(root, "state"))
	t.Setenv("POSTMARK_HOTA_TOKEN", "isolated-test")
	keyfile := filepath.Join(root, "isolated-push.pem")
	if e := keygen(keyfile); e != nil {
		t.Fatal(e)
	}
	config := hota.FixtureConfig(t, filepath.Join(root, "hota-publisher.pub"))
	manager := hota.New(config, true, false)
	defer manager.Close()
	if err := manager.Configure("release", "manual", true); err != nil {
		t.Fatal(err)
	}
	meta := hota.Manifest{Format: 1, App: hota.Product, Domain: hota.Domain, Edition: hota.Edition, Channel: "release", Version: "2.1.0.release",
		Platform: hota.Platform, Published: time.Now().Unix(), Expires: time.Now().Unix() + 86400, Bytes: 123456, Hash: strings.Repeat("d", 64), Notes: "修正解析 · 普通日戳 / 风景日戳"}
	msg, err := signManifest(keyfile, meta)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(msg), "PRIVATE KEY") {
		t.Fatal("签名通知中不得出现私钥")
	}
	var fields map[string]string
	if json.Unmarshal(msg, &fields) != nil || fields["payload"] == "" || fields["signature"] == "" || len(fields) != 2 {
		t.Fatal("通知封装异常")
	}
	r := httptest.NewRequest("POST", hota.PushPath, strings.NewReader(string(msg)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	manager.ServePush(w, r)
	// 即使环境中指定的是真实有效的另一把公钥，正式接收端也必须拒绝其签名。
	t.Setenv("POSTMARK_HOTA_DIR", filepath.Join(root, "pinned"))
	pinned := hota.New(hota.Environment(hota.Edition), true, false)
	defer pinned.Close()
	if err := pinned.Configure("release", "manual", true); err != nil {
		t.Fatal(err)
	}
	other := httptest.NewRequest("POST", hota.PushPath, strings.NewReader(string(msg)))
	other.Header.Set("Content-Type", "application/json")
	denied := httptest.NewRecorder()
	pinned.ServePush(denied, other)
	if denied.Code != 403 || pinned.News(true).Available != nil {
		t.Fatal("不可由环境变量换用其他验签公钥")
	}
	notice := manager.News(true).Available
	if w.Code != 204 || notice == nil || notice.Version != meta.Version || notice.Notes != meta.Notes || notice.Hash != meta.Hash {
		t.Fatal("离线生成的通知未被正确读取")
	}
}
func TestOfflineSigningKeys(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "publisher.pem")
	if err := run([]string{"keys", root}); err != nil {
		t.Fatal(err)
	}
	if err := keygen(archive); err == nil {
		t.Fatal("不得覆盖发布密钥")
	}
	signing, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "rsa.pem")
	if err = exclusive(file, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(signing)})); err != nil {
		t.Fatal(err)
	}
	if _, err := signManifest(file, hota.Manifest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := signManifest(filepath.Join(root, "hota-publisher.pub"), hota.Manifest{}); err == nil {
		t.Fatal("公钥不可用作签名密钥")
	}
}
