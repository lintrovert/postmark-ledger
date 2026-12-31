package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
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
	keyfile := filepath.Join(root, "isolated-push.pem")
	if e := keygen(keyfile); e != nil {
		t.Fatal(e)
	}
	config := hota.FixtureConfig(t, filepath.Join(root, "hota-publisher.pub"))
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
	feed := feedFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(msg)), ContentLength: int64(len(msg))}, nil
	})
	manager := hota.New(config.WithTransport(t, feed), true, false)
	defer manager.Close()
	if err := manager.Check(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	// 即使环境中指定的是真实有效的另一把公钥，正式接收端也必须拒绝其签名。
	t.Setenv("POSTMARK_HOTA_DIR", filepath.Join(root, "pinned"))
	pinned := hota.New(hota.Environment(hota.Edition).WithTransport(t, feed), true, false)
	defer pinned.Close()
	if pinned.Check(t.Context(), false) == nil || pinned.News(true).Available != nil {
		t.Fatal("不可由环境变量换用其他验签公钥")
	}
	notice := manager.News(true).Available
	if notice == nil || notice.Version != meta.Version || notice.Notes != meta.Notes || notice.Hash != meta.Hash {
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

type feedFunc func(*http.Request) (*http.Response, error)

func (f feedFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
