package main

import (
	"database/sql"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type trackingOptions struct {
	Provider           string `json:"provider"`
	AutoEnabled        bool   `json:"auto_enabled"`
	ParticipantRefresh bool   `json:"participant_refresh"`
	Interval           int    `json:"interval_minutes"`
	Prefixes           string `json:"plain_prefixes"`
}

var trackingPrefix = regexp.MustCompile(`^[0-9]{1,13}$`)

func (opt *trackingOptions) validate() error {
	if !slices.Contains([]string{"", "17track", "51tracking", "kuaidi100"}, opt.Provider) || opt.Interval < 30 || opt.Interval > 10080 {
		return apiError(422, "请选择查询服务并将间隔设为 30 至 10080 分钟。")
	}
	if opt.AutoEnabled && opt.Provider == "" {
		return apiError(422, "请先选择查询服务。")
	}
	if utf8.RuneCountInString(opt.Prefixes) > 512 {
		return apiError(422, "平信前缀过长。")
	}
	var prefixes []string
	for _, part := range strings.FieldsFunc(opt.Prefixes, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '，' }) {
		if !trackingPrefix.MatchString(part) {
			return apiError(422, "平信前缀须为 1 至 13 位数字。")
		}
		if !slices.Contains(prefixes, part) {
			prefixes = append(prefixes, part)
		}
	}
	opt.Prefixes = strings.Join(prefixes, ",")
	return nil
}

// 每个物流商使用各自的服务器环境变量。保留原站凭据列，不读取也不改写。
func trackingSettings(c *RequestContext) error {
	var cfg trackingOptions
	var configured bool
	var input struct {
		trackingOptions
		Internal bool   `json:"internal_scheduler"`
		Key      string `json:"key"`
		Customer string `json:"customer"`
	}
	if c.R.Method == "PUT" {
		if err := c.DecodeStrict(&input); err != nil {
			return err
		}
		if input.Key != "" || input.Customer != "" {
			return apiError(422, "本版本不接收物流密钥，请勿输入真实凭据。")
		}
		if err := input.validate(); err != nil {
			return err
		}
	}
	var internal bool
	if err := c.Server.ensureJournal(c.Context()); err != nil {
		return err
	}
	err := c.write(func(tx *sql.Tx) error {
		query := "SELECT provider,auto_enabled,participant_refresh,interval_minutes,plain_prefixes FROM postmark_tracking_settings WHERE id=1"
		if c.R.Method == "PUT" {
			query += c.Server.lock()
		}
		err := tx.QueryRowContext(c.Context(), query).Scan(&cfg.Provider, &cfg.AutoEnabled, &cfg.ParticipantRefresh, &cfg.Interval, &cfg.Prefixes)
		if err != nil {
			return err
		}
		ver, e := c.journalGet(tx, "policy", "tracking", &internal)
		if e != nil {
			return e
		}
		if c.R.Method == "GET" {
			if !c.Server.Demo {
				_, configured = trackingCredentials(cfg.Provider)
			}
			return nil
		}
		if !c.Server.Demo && input.Provider != "" {
			if _, configured = trackingCredentials(input.Provider); !configured {
				return apiError(422, "请在服务器环境变量中配置所选物流商的独立凭据。")
			}
		}
		internal = input.Internal && input.AutoEnabled
		if err = c.journalPut(tx, "policy", "tracking", ver, internal); err != nil {
			return err
		}
		cfg = input.trackingOptions
		if _, err = tx.ExecContext(c.Context(), "UPDATE postmark_tracking_settings SET provider=?,auto_enabled=?,participant_refresh=?,interval_minutes=?,plain_prefixes=? WHERE id=1", cfg.Provider, cfg.AutoEnabled, cfg.ParticipantRefresh, cfg.Interval, cfg.Prefixes); err != nil {
			return err
		}
		return c.audit(tx, "tracking_settings", "platform", map[string]any{"provider": cfg.Provider, "enabled": cfg.AutoEnabled})
	})
	if err != nil {
		return err
	}
	return c.JSON(200, struct {
		trackingOptions
		Configured bool        `json:"configured"`
		Demo       bool        `json:"demo"`
		Internal   bool        `json:"internal_scheduler"`
		Scheduler  trackHealth `json:"scheduler"`
	}{cfg, configured && cfg.Provider != "", c.Server.Demo, internal, c.Server.trackingHealth()})
}
