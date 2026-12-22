package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type agentRoundTripFunc func(*http.Request) (*http.Response, error)

func (f agentRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestModelCatalogAndProviderBoundaries(t *testing.T) {
	t.Setenv("POSTMARK_AI_KEY", "synthetic-legacy")
	t.Setenv("POSTMARK_AI_URL", "")
	for _, p := range []string{"BAILIAN", "DEEPSEEK", "MIMO"} {
		t.Setenv("POSTMARK_"+p+"_KEY", "")
	}
	var cfg agentConfig
	cfg.Enabled = true
	cfg.Timeout = 15
	for _, p := range modelCatalog {
		if err := cfg.selectProvider(p.ID); err != nil {
			t.Fatal(err)
		}
		if p.ID == "bailian" && cfg.Key != "synthetic-legacy" {
			t.Fatal("未沿用百炼的环境设置")
		}
		if p.ID != "bailian" && cfg.Key != "" {
			t.Fatal("跨平台复用了凭据")
		}
		if !agentProviderModel(p.ID, cfg.Model) {
			t.Fatal("默认模型不可用")
		}
		cfg.Key = "synthetic-" + p.ID
		cfg.Stored = true
		cfg.snapshot()
	}
	t.Setenv("POSTMARK_AI_MASTER_KEY", "eGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg=")
	master, err := agentMaster()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(cfg.snapshot())
	if err != nil {
		t.Fatal(err)
	}
	sealed := master.Seal(nil, nil, data, []byte("postmark:agent:providers:v1"))
	if bytes.Contains(sealed, []byte("synthetic")) {
		t.Fatal("密钥未加密")
	}
	var restored agentConfig
	if err = agentOpenConfig(&restored, sealed, master); err != nil {
		t.Fatal(err)
	}
	for _, p := range modelCatalog {
		if err = restored.selectProvider(p.ID); err != nil || restored.Key != "synthetic-"+p.ID {
			t.Fatal("服务商切换或解密异常")
		}
		raw, _ := json.Marshal(restored.catalog())
		if bytes.Contains(raw, []byte("synthetic")) {
			t.Fatal("目录含有密钥")
		}
		wrong := restored
		wrong.URL = "https://example.invalid"
		if wrong.validate() == nil {
			t.Fatal("允许了服务商之外的接口")
		}
	}
	if agentProviderModel("bailian", "text-embedding-3-large") || agentProviderModel("deepseek", "qwen-flash") {
		t.Fatal("允许了非对话或跨平台模型")
	}
}

func TestModelLocalTransport(t *testing.T) {
	// 接管每种协议的请求，不在测试中建立远程连接。
	old := agentTransport
	defer func() { agentTransport = old }()
	for _, p := range modelCatalog {
		cfg := agentConfig{Enabled: true, Timeout: 15}
		if err := cfg.selectProvider(p.ID); err != nil {
			t.Fatal(err)
		}
		cfg.Key = "test-" + p.ID
		called := false
		agentTransport = agentRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			called = true
			if r.URL.String() != agentProviderURL(p.ID) || r.Method != "POST" {
				t.Fatal("不应变更目标地址")
			}
			if p.ID == "mimo" {
				if r.Header.Get("api-key") != cfg.Key || r.Header.Get("Authorization") != "" {
					t.Fatal("MiMo 认证头不符")
				}
			} else if r.Header.Get("Authorization") != "Bearer "+cfg.Key {
				t.Fatal("对话认证头不符")
			}
			var in map[string]any
			if json.NewDecoder(r.Body).Decode(&in) != nil || in["model"] != cfg.Model {
				t.Fatal("模型标识错误")
			}
			body, _ := json.Marshal(map[string]any{"choices": []agentChoice{{Message: agentMessage{"assistant", `{"intent":"check","draft":null}`}, FinishReason: "stop"}}})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}, nil
		})
		output, err := agentExtract(context.Background(), cfg, "核对在途的信件", nil)
		if err != nil || !called || output.Intent != "check" {
			t.Fatalf("%s：%v", p.ID, err)
		}
	}
}

func TestAgentProviderSelection(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	root := agentSignIn(t, s, true)
	initial := agentCall(t, s, root, "GET", "/api/agent/settings", nil, 200)
	if !strings.Contains(initial.Body.String(), `"provider":"bailian"`) {
		t.Fatal("新安装的默认供应商错误")
	}
	for _, p := range modelCatalog {
		input := map[string]any{"provider": p.ID, "enabled": true, "model": p.Models[0].ID}
		agentCall(t, s, root, "POST", "/api/agent/test", input, 200)
		w := agentCall(t, s, root, "POST", "/api/agent/settings", input, 200)
		if !strings.Contains(w.Body.String(), `"provider":"`+p.ID+`"`) {
			t.Fatal("服务商未切换")
		}
	}
	agentCall(t, s, root, "POST", "/api/agent/settings", map[string]any{"provider": "mimo", "model": "deepseek-flash"}, 422)
	agentCall(t, s, root, "POST", "/api/agent/settings", map[string]any{"provider": "unknown"}, 422)
}
