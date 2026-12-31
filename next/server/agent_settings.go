package main

import (
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
)

const (
	agentDefaultURL = "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions"
	agentNativeURL  = "https://dashscope.aliyuncs.com/api/v1/services/aigc/text-generation/generation"
	agentExample    = "帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳。"
)

type agentConfig struct {
	SearchProvider string
	SearchModel    string

	Provider string
	Profiles map[string]providerState `json:"-"`
	Enabled  bool
	Model    string
	URL      string
	Key      string `json:"-"`
	Timeout  int
	Mock     bool
	Stored   bool
	Writable bool
}
type agentSettingInput struct {
	SearchProvider string `json:"search_provider"`
	SearchModel    string `json:"search_model"`
	SearchKey      string `json:"search_key"`

	Provider string `json:"provider"`
	Enabled  *bool  `json:"enabled"`
	Model    string `json:"model"`
	URL      string `json:"url"`
	Key      string `json:"key"`
	Timeout  int    `json:"timeout"`
	ClearKey bool   `json:"clear_key"`
}
type agentSaved struct {
	Enabled bool
	Model   string
	Timeout int
	Key     string
}

func agentIsDemo(c *RequestContext) bool { return c.Server.Demo || c.User.Demo }

var agentModelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./:-]{0,127}$`)
var agentKeyFormat = regexp.MustCompile(`^[!-~]{0,512}$`)

func (cfg agentConfig) validate() error {
	if cfg.Provider != "" && cfg.Provider != "custom" && (cfg.URL != agentProviderURL(cfg.Provider) || !agentProviderModel(cfg.Provider, cfg.Model)) {
		return apiError(422, "所选服务商不支持此结构化对话模型。")
	}
	target, err := url.Parse(cfg.URL)
	if err != nil || target.Hostname() == "" || target.User != nil || target.Fragment != "" || target.RawQuery != "" {
		return apiError(422, "请配置完整的模型接口地址，不可附带账号、密钥或查询参数。")
	}
	local := target.Hostname() == "127.0.0.1" || target.Hostname() == "localhost" || target.Hostname() == "::1"
	if target.Scheme != "https" && !(local && target.Scheme == "http") {
		return apiError(422, "仅本机模型可使用 HTTP 接口。")
	}
	if cfg.Timeout < 5 || cfg.Timeout > 60 || !agentModelName.MatchString(cfg.Model) || !agentKeyFormat.MatchString(cfg.Key) {
		return apiError(422, "请核对模型名称、密钥格式和超时设置（5 至 60 秒）。")
	}
	if !cfg.Mock && cfg.Enabled && !local && cfg.Key == "" {
		return apiError(422, "请先配置模型 API Key。")
	}
	return nil
}

func agentMaster() (cipher.AEAD, error) {
	key := os.Getenv("POSTRACE_AI_MASTER_KEY")
	if key == "" {
		return nil, nil
	}
	b, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(b) != 32 {
		return nil, apiError(503, "模型配置主密钥须为 32 字节的 Base64 编码。")
	}
	block, err := aes.NewCipher(b)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// 密文绑定服务端固定的接口地址。更换服务后不会将原服务的密钥发送给新地址。
func agentOpenConfig(cfg *agentConfig, ciphertext []byte, master cipher.AEAD) error {
	if raw, openErr := master.Open(nil, nil, ciphertext, []byte("postmark:agent:providers:v1")); openErr == nil {
		var saved savedProviders
		if json.Unmarshal(raw, &saved) != nil || saved.Active == "" {
			return apiError(503, "模型配置文件无效。")
		}
		cfg.Profiles, cfg.Enabled, cfg.Timeout = saved.Providers, saved.Enabled, saved.Timeout
		if saved.SearchProvider != "" {
			cfg.SearchProvider = saved.SearchProvider
		}
		if saved.SearchModel != "" {
			cfg.SearchModel = saved.SearchModel
		}
		if err := cfg.selectProvider(saved.Active); err != nil {
			return err
		}
		if saved.Providers[saved.Active].URL != cfg.URL {
			cfg.Enabled = false
		}
		return nil
	}
	// 此前只配置过百炼的独立版仍绑定原服务。
	if err := cfg.selectProvider("bailian"); err != nil {
		return err
	}
	plain, err := master.Open(nil, nil, ciphertext, []byte(cfg.URL))
	var saved agentSaved
	if err != nil || json.Unmarshal(plain, &saved) != nil {
		return apiError(503, "无法读取加密模型配置，请核对服务端主密钥和接口地址。")
	}
	cfg.Model, cfg.Timeout, cfg.Enabled = saved.Model, saved.Timeout, saved.Enabled
	if saved.Key != "" {
		cfg.Key = saved.Key
		cfg.Stored = true
	}
	cfg.snapshot()
	return nil
}

func agentReadConfig(c *RequestContext) (agentConfig, error) {
	cfg := agentConfig{Timeout: 25, Mock: agentIsDemo(c), SearchProvider: "off", SearchModel: "qwen-flash"}
	if !cfg.Mock && os.Getenv("POSTRACE_SEARCH_PROVIDER") == "bailian" {
		cfg.SearchProvider = "bailian"
	}
	provider := "bailian"
	if !cfg.Mock {
		if p := strings.TrimSpace(os.Getenv("POSTRACE_AI_PROVIDER")); p != "" {
			provider = p
		} else if target := strings.TrimSpace(os.Getenv("POSTRACE_AI_URL")); target != "" {
			provider = "custom"
			for _, entry := range modelCatalog {
				if target == agentProviderURL(entry.ID) {
					provider = entry.ID
					break
				}
			}
		}
	}
	if err := cfg.selectProvider(provider); err != nil {
		return cfg, err
	}
	if agentIsDemo(c) {
		if val, ok := c.Server.State.Load("agent.demo.config"); ok {
			return val.(agentConfig), nil
		}
		cfg.Enabled = true
		cfg.Writable = true
		cfg.Mock = true
		return cfg, nil
	}
	cfg.Enabled = os.Getenv("POSTRACE_AI_ENABLED") == "1"
	if model := strings.TrimSpace(os.Getenv("POSTRACE_AI_MODEL")); model != "" {
		cfg.Model = model
	}
	if timeout := os.Getenv("POSTRACE_AI_TIMEOUT"); timeout != "" {
		cfg.Timeout, _ = strconv.Atoi(timeout)
	}
	master, err := agentMaster()
	if err != nil || master == nil {
		return cfg, err
	}
	cfg.Writable = true
	var ciphertext []byte
	err = c.DB.QueryRowContext(c.Context(), "SELECT encrypted_config FROM "+c.SharedTable("postmark_ai_settings")+" WHERE id=1").Scan(&ciphertext)
	var dbErr *mysql.MySQLError
	if errors.Is(err, sql.ErrNoRows) || (errors.As(err, &dbErr) && dbErr.Number == 1146) || postgresError(err, "42P01") {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err = agentOpenConfig(&cfg, ciphertext, master); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func agentSaveConfig(c *RequestContext, cfg agentConfig) error {
	if !c.User.Root || !cfg.Writable {
		return apiError(403, "请由站点管理员配置 POSTRACE_AI_MASTER_KEY 后保存。")
	}
	saved := cfg.snapshot()
	if agentIsDemo(c) {
		c.Server.State.Store("agent.demo.config", cfg)
		return nil
	}
	master, err := agentMaster()
	if err != nil || master == nil {
		return apiError(503, "模型配置主密钥不可用。")
	}
	plain, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	ciphertext := master.Seal(nil, nil, plain, []byte("postmark:agent:providers:v1"))
	table := c.SharedTable("postmark_ai_settings")
	if c.Server.postgres() {
		_, err = c.DB.ExecContext(c.Context(), "INSERT INTO "+table+" (id,encrypted_config) VALUES (1,?) ON CONFLICT(id) DO UPDATE SET encrypted_config=excluded.encrypted_config", ciphertext)
		return err
	}
	if _, err = c.DB.ExecContext(c.Context(), "CREATE TABLE IF NOT EXISTS "+table+" (id TINYINT PRIMARY KEY,encrypted_config BLOB NOT NULL) ENGINE=InnoDB"); err != nil {
		return err
	}
	_, err = c.DB.ExecContext(c.Context(), "INSERT INTO "+table+" (id,encrypted_config) VALUES (1,?) ON DUPLICATE KEY UPDATE encrypted_config=?", ciphertext, ciphertext)
	return err
}

func agentReadSettingInput(c *RequestContext, cfg agentConfig, testing bool) (agentConfig, error) {
	if !c.User.Root || c.User.Demo {
		return cfg, apiError(403, "仅站点管理员可以配置或测试模型。")
	}
	var in agentSettingInput
	if err := c.DecodeStrict(&in); err != nil {
		return cfg, err
	}
	if in.Provider == "" && in.Model != "" && cfg.Provider != "custom" && !agentProviderModel(cfg.Provider, in.Model) {

		if agentProviderModel("bailian", in.Model) && (cfg.Mock || cfg.Provider == "bailian") {
			in.Provider = "bailian"
		} else {
			return cfg, apiError(422, "请明确选择服务商。")
		}
	}
	if in.Provider != "" && in.Provider != cfg.Provider {
		if in.Provider == "custom" {
			return cfg, apiError(422, "仅服务器可配置自定义接口。")
		}
		if err := cfg.selectProvider(in.Provider); err != nil {
			return cfg, err
		}
	}
	if in.URL != "" && in.URL != cfg.URL {
		return cfg, apiError(422, "模型接口只能通过服务端 POSTRACE_AI_URL 更改。")
	}
	if in.Enabled != nil {
		cfg.Enabled = *in.Enabled
	}
	if testing {
		cfg.Enabled = true
	}
	if in.Timeout != 0 {
		cfg.Timeout = in.Timeout
	}
	if in.Model != "" {
		cfg.Model = in.Model
	}
	if cfg.Mock && in.Key != "" {
		return cfg, apiError(422, "演示环境禁止填写真实密钥。")
	}
	if in.ClearKey {
		if cfg.Enabled || in.Key != "" || !cfg.Stored {
			return cfg, apiError(422, "清除已保存密钥时请先停用助手。环境变量需由部署者管理。")
		}
		cfg.Key = agentProviderKey(cfg.Provider)
		cfg.Stored = false
	} else if in.Key != "" {
		cfg.Stored = true
		cfg.Key = in.Key
	}
	if !testing {
		if in.SearchProvider != "" {
			if in.SearchProvider != "off" && in.SearchProvider != "bailian" {
				return cfg, apiError(422, "请选择自动查戳来源。")
			}
			cfg.SearchProvider = in.SearchProvider
		}
		if in.SearchModel != "" {
			if !agentProviderModel("bailian", in.SearchModel) {
				return cfg, apiError(422, "请选择可用的百炼检索模型。")
			}
			cfg.SearchModel = in.SearchModel
		}
		if in.SearchKey != "" {
			if cfg.Provider == "bailian" || cfg.Mock || !agentKeyFormat.MatchString(in.SearchKey) || cfg.SearchProvider != "bailian" {
				return cfg, apiError(422, "请检查百炼搜索密钥配置。")
			}
			other := cfg
			if err := other.selectProvider("bailian"); err != nil {
				return cfg, err
			}
			other.Stored = true
			other.Key = in.SearchKey
			cfg.Profiles = other.snapshot().Providers
		}
		if !cfg.Mock && cfg.SearchProvider == "bailian" {
			if _, ok := guideProvider(cfg); !ok && !in.ClearKey {
				return cfg, apiError(422, "请配置单独的百炼搜索密钥，或选择只查本地。")
			}
			if in.ClearKey && cfg.Provider == "bailian" && cfg.Key == "" {
				cfg.SearchProvider = "off"
			}
		}
	}
	return cfg, cfg.validate()
}

func agentSettings(c *RequestContext) error {
	if c.R.Method == http.MethodPost && (!c.User.Root || c.User.Demo) {
		return apiError(403, "仅站点管理员可以配置模型。")
	}
	cfg, err := agentReadConfig(c)
	if err != nil {
		return err
	}
	if c.R.Method == http.MethodPost {
		cfg, err = agentReadSettingInput(c, cfg, false)
		if err != nil {
			return err
		}
		if err = agentSaveConfig(c, cfg); err != nil {
			return err
		}
	}
	canManage := c.User.Root && !c.User.Demo
	_, canSearch := guideProvider(cfg)
	view := map[string]any{"enabled": cfg.Enabled, "model": cfg.Model, "mock": cfg.Mock, "can_manage": canManage,
		"can_search": canSearch, "can_map": cfg.Mock || os.Getenv("POSTRACE_AMAP_KEY") != ""}
	if canManage {
		if cfg.Enabled && cfg.validate() != nil {
			view["warning"] = "当前模型配置不可用，请核对模型、密钥和超时设置。"
		}
		view["provider"], view["providers"] = cfg.Provider, cfg.catalog()
		view["search_provider"], view["search_model"] = cfg.SearchProvider, cfg.SearchModel
		view["timeout"], view["configured"], view["writable"], view["stored"] = cfg.Timeout, cfg.Key != "", cfg.Writable, cfg.Stored
		if target, err := url.Parse(cfg.URL); err == nil && target.User == nil && target.RawQuery == "" {
			view["url"] = cfg.URL
		}
	}
	return c.JSON(200, view)
}

func agentTest(c *RequestContext) error {
	if !c.User.Root || c.User.Demo {
		return apiError(403, "仅站点管理员可以测试模型。")
	}
	if err := agentLimit(c, "test", 5); err != nil {
		return err
	}
	cfg, err := agentReadConfig(c)
	if err != nil {
		return err
	}
	cfg, err = agentReadSettingInput(c, cfg, true)
	if err != nil {
		return err
	}
	start := time.Now()
	msg := "模型已响应合成留言，当前请求可用。剩余额度请以服务商控制台为准。"
	if cfg.Mock {
		msg = "演示环境仅测试本地规则，未连接真实模型或消耗额度。"
	} else {
		answer, err := agentExtract(c.Context(), cfg, agentExample, nil)
		if err != nil {
			return err
		}
		if answer.Intent != "create" || answer.Draft == nil || len(answer.Draft.Items) == 0 {
			return apiError(502, "模型响应未能提取示例物品，请检查模型。")
		}
	}
	return c.JSON(200, map[string]any{"ok": true, "provider": cfg.Provider, "model": cfg.Model, "message": msg, "mock": cfg.Mock, "elapsed_ms": time.Since(start).Milliseconds()})
}

type agentBucket struct {
	sync.Mutex
	since time.Time
	count int
}

func agentLimit(c *RequestContext, service string, maxCalls int) error {
	value, _ := c.Server.State.LoadOrStore("agent.rate."+service+"."+c.User.ID, &agentBucket{})
	b := value.(*agentBucket)
	b.Lock()
	defer b.Unlock()
	if time.Since(b.since) >= time.Minute {
		b.since = time.Now()
		b.count = 0
	}
	if b.count >= maxCalls {
		return apiError(429, "本分钟请求过多，请稍后重试。")
	}
	b.count++
	return nil
}
