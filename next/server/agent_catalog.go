package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"strings"
)

const agentDeepSeekURL = "https://api.deepseek.com/chat/completions"
const agentMiMoURL = "https://api.xiaomimimo.com/v1/chat/completions"

//go:embed model_catalog.json
var modelCatalogJSON []byte

type catalogEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Available bool   `json:"available"`
}
type catalogSource struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Models     []catalogEntry `json:"models"`
	Configured bool           `json:"configured"`
	Stored     bool           `json:"stored"`
	Model      string         `json:"model"`
}

var modelCatalog = func() []catalogSource {
	var data []catalogSource
	if err := json.Unmarshal(modelCatalogJSON, &data); err != nil || len(data) != 3 {
		panic("模型目录损坏")
	}
	return data
}()

type providerState struct {
	URL   string
	Model string
	Key   string
}
type savedProviders struct {
	SearchProvider string
	SearchModel    string
	Active         string
	Enabled        bool
	Timeout        int
	Providers      map[string]providerState
}

func agentProviderURL(provider string) string {
	return map[string]string{"deepseek": agentDeepSeekURL, "mimo": agentMiMoURL, "bailian": agentDefaultURL}[provider]
}

func agentProviderKey(provider string) string {
	var key string
	switch provider {
	case "bailian":
		key = os.Getenv("POSTMARK_BAILIAN_KEY")
		if key == "" && (os.Getenv("POSTMARK_AI_URL") == "" || os.Getenv("POSTMARK_AI_URL") == agentDefaultURL) {
			key = os.Getenv("POSTMARK_AI_KEY")
		}
	case "deepseek":
		key = os.Getenv("POSTMARK_DEEPSEEK_KEY")
	case "mimo":
		key = os.Getenv("POSTMARK_MIMO_KEY")
	case "custom":
		key = os.Getenv("POSTMARK_AI_KEY")
	}
	return key
}

func agentProviderModel(provider, model string) bool {
	for _, p := range modelCatalog {
		if p.ID == provider {
			for _, m := range p.Models {
				if m.ID == model {
					return m.Available
				}
			}
		}
	}
	return false
}

// 禁止在服务商间继承密钥或从浏览器指定上游地址。
func (cfg *agentConfig) selectProvider(provider string) error {
	addr := agentProviderURL(provider)
	if provider == "custom" && !cfg.Mock {
		addr = strings.TrimSpace(os.Getenv("POSTMARK_AI_URL"))
	}
	if addr == "" {
		return apiError(422, "模型服务商不可用。")
	}
	cfg.Provider, cfg.URL, cfg.Key, cfg.Stored = provider, addr, "", false
	if !cfg.Mock {
		cfg.Key = agentProviderKey(provider)
	}
	cfg.Model = ""
	for _, p := range modelCatalog {
		if p.ID == provider {
			cfg.Model = p.Models[0].ID
			break
		}
	}
	if provider == "custom" {
		cfg.Model = os.Getenv("POSTMARK_AI_MODEL")
	}
	if saved, ok := cfg.Profiles[provider]; ok && saved.URL == addr {
		cfg.Model = saved.Model
		if saved.Key != "" && !cfg.Mock {
			cfg.Key = saved.Key
			cfg.Stored = true
		}
	}
	return nil
}

func (cfg agentConfig) catalog() []catalogSource {
	list := append([]catalogSource(nil), modelCatalog...)
	if cfg.Provider == "custom" {
		list = append(list, catalogSource{ID: "custom", Name: "服务器指定接口", Models: []catalogEntry{{ID: cfg.Model, Name: cfg.Model, Available: true, Type: "chat"}}})
	}
	for i, p := range list {
		chosen := cfg
		if p.ID != cfg.Provider {
			_ = chosen.selectProvider(p.ID)
		}
		list[i].Model = chosen.Model
		list[i].Configured = chosen.Key != ""
		list[i].Stored = chosen.Stored
	}
	return list
}

func (cfg *agentConfig) snapshot() savedProviders {
	profiles := make(map[string]providerState)
	for key, p := range cfg.Profiles {
		profiles[key] = p
	}
	profile := providerState{URL: cfg.URL, Model: cfg.Model}
	if cfg.Stored {
		profile.Key = cfg.Key
	}
	profiles[cfg.Provider] = profile
	cfg.Profiles = profiles
	return savedProviders{SearchProvider: cfg.SearchProvider, SearchModel: cfg.SearchModel, Active: cfg.Provider, Enabled: cfg.Enabled, Timeout: cfg.Timeout, Providers: profiles}
}
