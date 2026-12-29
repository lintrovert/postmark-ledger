package hota

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestSameManifestForGetAndPush(t *testing.T) {
	for _, scenario := range []string{"manual", "notify", "mismatch", "auto", "foreign"} {
		t.Run(scenario, func(t *testing.T) {
			c, key := testConfig(t)
			data := testZIP(t, []byte("fixture"), "2.0.8.release")
			manifest := manifestFor(data, "2.0.8.release")
			useFeed(&c, manifest, key, data)
			req, _ := http.NewRequest("GET", Source+"/"+Product+"/v1/"+c.Edition+"/"+manifest.Channel+"/"+Platform+"/latest.json", nil)
			resp, err := c.transport.RoundTrip(req)
			if err != nil || resp.StatusCode != 200 {
				t.Fatal("清单路径不一致")
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			expected, err := c.latest(t.Context(), manifest.Channel)
			if err != nil {
				t.Fatal(err)
			}
			copy, _ := json.Marshal(expected.Signed)
			if !bytes.Equal(body, copy) {
				t.Fatal("GET 和推送应共用一份签名文件")
			}
			if scenario == "mismatch" {
				newer := manifest
				newer.Notes += "内容更新"
				useFeed(&c, newer, key, data)
			}
			m := New(c, true, false)
			defer m.Close()
			policy := "auto"
			if scenario == "notify" || scenario == "manual" {
				policy = scenario
			}
			if err = m.Configure("release", policy, true); err != nil {
				t.Fatal(err)
			}
			if scenario == "foreign" {
				other, e := rsa.GenerateKey(rand.Reader, 2048)
				if e != nil {
					t.Fatal(e)
				}
				bad, _ := json.Marshal(signFor(manifest, other))
				if m.receive(bad) != 403 || m.Status().Available != nil {
					t.Fatal("外部公钥不能替换现有安装信任根")
				}
				return
			}
			if m.receive(body) != 204 {
				t.Fatal("未接收原始 latest.json")
			}
			switch scenario {
			case "manual", "notify":
				if state := m.Status(); state.Available == nil || state.Checking || state.Installing {
					t.Fatal("只提醒时不得安装")
				}
				if err = m.Check(t.Context(), true); err != nil || m.Status().Installing {
					t.Fatal("不得越过更新授权")
				}
			case "mismatch":
				waitTest(t, func() bool { return m.Status().Problem != "" })
				if m.Status().Installing {
					t.Fatal("被替换的清单不能安装")
				}
			case "auto":
				select {
				case <-m.Restart():
				case <-time.After(5 * time.Second):
					t.Fatalf("更新未触发 %+v", m.Status())
				}
				if m.receive(body) != 204 {
					t.Fatal("重复通知应幂等")
				}
			}
		})
	}
}
