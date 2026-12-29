package hota

import (
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCommunityTrust(t *testing.T) {
	t.Setenv("POSTMARK_HOTA_PUBLIC_KEY", "unused")
	if err := os.Unsetenv("POSTMARK_HOTA_PUBLIC_KEY"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POSTMARK_HOTA_DIR", "")
	t.Setenv("POSTMARK_HOTA_TOKEN", "fixture")
	if Environment(Edition).Problem() == "" {
		t.Fatal("缺少独立目录不得启动更新")
	}
	t.Setenv("POSTMARK_HOTA_DIR", filepath.Join(t.TempDir(), "state"))
	cfg := Environment(Edition)
	if cfg.Problem() != "" || cfg.key == nil || cfg.key.N.BitLen() != 3072 || cfg.token != "" {
		t.Fatal("社区版默认配置异常")
	}
	der, err := x509.MarshalPKIXPublicKey(cfg.key)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(der)) != "09effbdba82153041f5e333d0b80aadb478579b94cb8ec6e7bc561afcfa119a7" {
		t.Fatal("社区版发布公钥指纹异常")
	}
	if Environment("personal").key != nil {
		t.Fatal("不能跨发行版复用公钥")
	}
	m := New(cfg, true, false)
	defer m.Close()
	s := m.Status()
	if !s.Ready || s.Policy != "manual" || s.Channel != "release" || s.AcceptPush || s.Automatic {
		t.Fatal("首次启动应使用稳定版手动检查，推送和自动安装需另行授权")
	}
	t.Setenv("POSTMARK_HOTA_PUBLIC_KEY", filepath.Join(t.TempDir(), "missing.pem"))
	if Environment(Edition).key != nil {
		t.Fatal("显式配置错误不得回退")
	}
}
