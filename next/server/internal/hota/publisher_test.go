package hota

import (
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestFixedPublisher(t *testing.T) {
	if Edition != "community" {
		t.Fatal("程序发行版错误")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "hota-publisher.pub")
	if err := os.WriteFile(fake, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POSTMARK_HOTA_DIR", "")
	t.Setenv("POSTMARK_HOTA_TOKEN", "")
	if Environment(Edition).Problem() == "" {
		t.Fatal("没有状态目录时禁止更新")
	}
	t.Setenv("POSTMARK_HOTA_DIR", filepath.Join(dir, "state"))
	if (Environment(Edition).Problem() == "") != (Edition == "community") {
		t.Fatal("下载授权错误")
	}
	t.Setenv("POSTMARK_HOTA_TOKEN", "isolated-test")
	for _, v := range []string{"", fake, filepath.Join(dir, "missing.pem")} {
		t.Setenv("POSTMARK_HOTA_PUBLIC_KEY", v)
		cfg := Environment(Edition)
		if cfg.Problem() != "" || cfg.key == nil || cfg.key.N.BitLen() != 3072 || (cfg.token != "") != (Edition == "private") {
			t.Fatal("发行版固定信任配置异常")
		}
		der, err := x509.MarshalPKIXPublicKey(cfg.key)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(der)) != "09effbdba82153041f5e333d0b80aadb478579b94cb8ec6e7bc561afcfa119a7" {
			t.Fatal("发行版公钥被替换")
		}
		if Environment("private").key != nil || Environment("personal").key != nil {
			t.Fatal("不可跨发行版使用公钥")
		}
		m := New(cfg, true, false)
		s := m.Status()
		m.Close()
		if !s.Ready || s.Policy != "manual" || s.Channel != "release" || s.AcceptPush || s.Automatic {
			t.Fatal("初次安装应为稳定版手动检查，推送和自动安装默认关闭")
		}
	}
}
