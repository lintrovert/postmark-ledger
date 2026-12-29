package hota

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// 设置目录后，对独立本机更新中心签发的本版本原文做接收测试。
// 没有夹具时只验证可执行文件内嵌标记和构建常量一致。
func TestManagedBuild(t *testing.T) {
	if !validVersion(Version, "beta") || compareVersion(Version, "0.1.86.beta") <= 0 || Version != "0.1.87.beta" || ReleaseName != "V.0.1.87.beta" {
		t.Fatal("发布标识或升级顺序有误")
	}
	m0 := New(Config{}, false, true)
	defer m0.Close()
	if m0.News(false).Current.Version != Version || m0.Status().Current.Version != Version {
		t.Fatal("站点版本名称不一致")
	}
	if Stamp != "postmark-ledger-hota-v1/"+Edition+"/"+Version+"/"+Platform+"/end" {
		t.Fatal("构建标识未同步")
	}
	folder := os.Getenv("POSTMARK_TEST_SIGNED")
	if folder == "" {
		return
	}
	folder = filepath.Join(folder, Edition, Platform)
	raw, err := os.ReadFile(filepath.Join(folder, "latest.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Dir: t.TempDir(), Edition: Edition, key: readPublisherKey(filepath.Join(folder, "public.pem")), token: "isolated-test"}
	if err = os.Chmod(cfg.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	v, err := cfg.parse(raw, "beta")
	if err != nil || v.Version != Version || v.Notes != CurrentNotes {
		t.Fatal("更新中心构建记录不匹配", err)
	}
	m := New(cfg, true, false)
	defer m.Close()
	request := func(body []byte, want int) {
		r := httptest.NewRequest("POST", PushPath, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.ServePush(w, r)
		if w.Code != want {
			t.Fatal("同版接收状态", want, w.Code)
		}
	}
	request(raw, 404)
	if e := m.Configure("beta", "manual", true); e != nil {
		t.Fatal(e)
	}
	request(raw, 204)
	request(raw, 204)
	broken := bytes.Clone(raw)
	broken[len(broken)/2] ^= 1
	request(broken, 403)
	if m.Status().Available != nil {
		t.Fatal("同版触发重复安装")
	}
}

func TestOneVersionRule(t *testing.T) {
	for _, channel := range []string{"release", "beta"} {
		if !validVersion("0.1.86."+channel, channel) {
			t.Fatal(channel)
		}
		for _, invalid := range []string{"0.1.86", "0.1.86-beta.1", "0.1.86." + channel + ".1", "V.0.1.86." + channel, "0.1.086." + channel, "0.1.86." + channel + " "} {
			if validVersion(invalid, channel) {
				t.Fatal(invalid)
			}
		}
	}
	if validVersion("0.1.86.release", "beta") || validVersion("0.1.86.beta", "release") || compareVersion("0.1.10.beta", "0.1.9.release") <= 0 || compareVersion("0.1.86.release", "0.1.86.beta") != 0 || compareVersion("0.2.0.beta", "0.1.999.release") <= 0 {
		t.Fatal("仅允许三段数字递增，通道必须匹配")
	}
}
