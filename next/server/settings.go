package main

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

func registerSettings(s *Server) {
	registerHomeScreen(s)
	s.Handle("GET /api/site-tls", siteTLSSettings, "root")
	s.Handle("POST /api/site-tls", siteTLSSettings, "root")
	s.Public("GET /api/register", registerAccount)
	s.Public("POST /api/register", registerAccount)
	s.Public("POST /api/password-reset", passwordReset)
	s.Handle("GET /api/invites", invites)
	s.Handle("POST /api/invites", invites)
	for _, method := range []string{"GET ", "PUT "} {
		s.Handle(method+"/api/account", account)
		s.Handle(method+"/api/settings", ownerAddress, "address")
		s.Handle(method+"/api/appearance", appearance, "root")
		s.Handle(method+"/api/letter-mail-settings", mailSettings, "notifications")
		s.Handle(method+"/api/tracking-settings", trackingSettings, "root")
	}
	s.Handle("GET /api/email-verification", emailVerification)
	s.Handle("POST /api/email-verification", emailVerification)
	s.Handle("GET /api/account-sessions", accountSessions)
	s.Handle("POST /api/account-security", accountSecurity)
	s.Handle("GET /api/security-events", securityEvents)
	s.Handle("GET /api/platform", platform, "root")
	s.Handle("POST /api/platform", platform, "root")
	s.Handle("GET /api/platform-audit", platformAudit, "root")
}

func siteName() string {
	name := strings.TrimSpace(os.Getenv("POSTRACE_SITE_NAME"))
	if name == "" || utf8.RuneCountInString(name) > 24 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "邮迹"
	}
	return name
}

// siteNameFor 在非中文内容中把默认名称换成英文名，自定义名称不变。
func siteNameFor(lang string) string {
	name := siteName()
	if name == "邮迹" && lang != "" && !strings.HasPrefix(lang, "zh") {
		return "Postrace"
	}
	return name
}

func (c *RequestContext) siteData() map[string]any {
	var tenant any
	if !c.User.Root && c.User.ID != "" {
		tenant = c.User.ID
	}
	return map[string]any{
		"product": "postrace", "site_name": siteName(), "authenticated": c.User.ID != "", "account_login": true,
		"mail_enabled": c.Server.sender != nil && !c.Server.Demo, "password_reset_enabled": c.Server.sender != nil || c.Server.Demo,
		"is_admin": c.User.Root, "demo": c.Server.Demo, "read_only_demo": c.User.Demo,
		"username": c.User.Username, "display_name": c.User.DisplayName, "permissions": c.User.Permissions, "tenant_id": tenant,
	}
}

func site(c *RequestContext) error {
	if c.R.URL.Query().Get("session") == "1" {
		if err := c.authenticate(); err != nil {
			return err
		}
	}
	data := c.siteData()
	if c.Server.sender != nil && !c.Server.Demo {
		_, err := c.recoveryOrigin()
		data["password_reset_enabled"] = err == nil
	}
	if c.User.ID != "" && !c.User.Demo {
		data["email"] = c.User.Email
		p, _, err := c.preferences(nil)
		if err != nil {
			return err
		}
		data["display_name"], data["theme"], data["language"] = p.DisplayName, p.Theme, p.Language
	}
	footer, err := readAppearance(c, false)
	if err != nil {
		return err
	}
	data["footer"] = footer
	return c.JSON(200, data)
}

// 表名和列名只能由后端常量传入，所有表单字段均通过参数绑定。
func (c *RequestContext) upsert(tx *sql.Tx, table, keys, columns string, values ...any) error {
	var updates []string
	for _, field := range strings.Split(columns, ",") {
		expr := "VALUES(" + field + ")"
		if c.Server.Demo || c.Server.postgres() {
			expr = "excluded." + field
		}
		updates = append(updates, field+"="+expr)
	}
	clause := " ON DUPLICATE KEY UPDATE "
	if c.Server.Demo || c.Server.postgres() {
		clause = " ON CONFLICT(" + keys + ") DO UPDATE SET "
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(values)), ",")
	_, err := tx.ExecContext(c.Context(), "INSERT INTO "+table+"("+keys+","+columns+") VALUES("+placeholders+")"+clause+strings.Join(updates, ","), values...)
	return err
}

func (c *RequestContext) write(work func(*sql.Tx) error) error {
	tx, err := c.Server.accounts.BeginTx(c.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (c *RequestContext) readAddress() (string, error) {
	var value string
	err := c.Server.accounts.QueryRowContext(c.Context(), "SELECT return_address FROM "+c.Table("qsl_owner_settings")+" WHERE id=1").Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

func (c *RequestContext) writeAddress(tx *sql.Tx, value string) error {
	if !c.Allow("address") {
		return apiError(403, "没有回邮地址设置权限。")
	}
	if len(value) > 8000 || strings.ContainsRune(value, 0) {
		return apiError(422, "回邮地址格式不正确或内容过长。")
	}
	return c.upsert(tx, c.Table("qsl_owner_settings"), "id", "return_address", 1, strings.TrimSpace(value))
}

func ownerAddress(c *RequestContext) error {
	if c.R.Method == "PUT" {
		var input struct {
			Address *string `json:"return_address"`
		}
		if err := c.DecodeStrict(&input); err != nil {
			return err
		}
		if input.Address == nil {
			return apiError(422, "缺少回邮地址字段。")
		}
		if err := c.write(func(tx *sql.Tx) error { return c.writeAddress(tx, *input.Address) }); err != nil {
			return err
		}
	}
	address, err := c.readAddress()
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]string{"return_address": address})
}

type accountPrefs struct {
	DisplayName string `json:"display_name"`
	Theme       string `json:"theme"`
	Language    string `json:"language"`
}

func (c *RequestContext) preferences(tx *sql.Tx) (accountPrefs, bool, error) {
	settings := accountPrefs{DisplayName: c.User.DisplayName, Theme: "system", Language: "zh-CN"}
	query := "SELECT display_name,theme,language FROM postmark_preferences WHERE owner=? AND install_version=?"
	args := []any{c.User.ID, c.User.install}
	var row *sql.Row
	if tx == nil {
		row = c.Server.accounts.QueryRowContext(c.Context(), query, args...)
	} else {
		row = tx.QueryRowContext(c.Context(), query+c.Server.lock(), args...)
	}
	err := row.Scan(&settings.DisplayName, &settings.Theme, &settings.Language)
	if err == sql.ErrNoRows {
		return settings, true, nil
	}
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1146 || postgresError(err, "42P01") {
		return settings, false, nil
	}
	return settings, true, err
}

func account(c *RequestContext) error {
	if c.R.Method == "PUT" {
		var input struct {
			Address     *string `json:"return_address"`
			DisplayName *string `json:"display_name"`
			Theme       *string `json:"theme"`
			Language    *string `json:"language"`
		}
		if err := c.DecodeStrict(&input); err != nil {
			return err
		}
		err := c.write(func(tx *sql.Tx) error {
			if input.Address != nil {
				if err := c.writeAddress(tx, *input.Address); err != nil {
					return err
				}
			}
			if input.DisplayName == nil && input.Theme == nil && input.Language == nil {
				if input.Address == nil {
					return apiError(422, "未提交个人设置。")
				}
				return nil
			}
			p, available, err := c.preferences(tx)
			if err != nil {
				return err
			}
			if !available {
				return apiCode(503, "PREFERENCES_MISSING", "请管理员先在平台库导入 settings.sql。")
			}
			if input.DisplayName != nil {
				p.DisplayName = strings.TrimSpace(*input.DisplayName)
				if p.DisplayName == "" || utf8.RuneCountInString(p.DisplayName) > 32 || strings.IndexFunc(p.DisplayName, unicode.IsControl) != -1 {
					return apiError(422, "请填写 1–32 字的显示名称。")
				}
				if !c.User.Root {
					if _, err = tx.ExecContext(c.Context(), "UPDATE qsl_platform_users SET display_name=? WHERE id=? AND install_version=?", p.DisplayName, c.User.ID, c.User.install); err != nil {
						return err
					}
				}
			}
			if input.Theme != nil {
				p.Theme = *input.Theme
			}
			if input.Language != nil {
				p.Language = *input.Language
			}
			if !slices.Contains([]string{"light", "dark", "system"}, p.Theme) || !slices.Contains([]string{"zh-CN", "zh", "en", "ja", "fr", "ru"}, p.Language) {
				return apiError(422, "主题或语言选项无效。")
			}
			return c.upsert(tx, "postmark_preferences", "owner,install_version", "display_name,theme,language", c.User.ID, c.User.install, p.DisplayName, p.Theme, p.Language)
		})
		if err != nil {
			return err
		}
	}
	p, available, err := c.preferences(nil)
	if err != nil {
		return err
	}
	data := c.siteData()
	data["email"], data["credentials_editable"], data["preferences_writable"] = c.User.Email, true, available
	data["can_invite"] = c.User.CanInvite || c.User.Root
	data["display_name"], data["theme"], data["language"] = p.DisplayName, p.Theme, p.Language
	if c.Allow("address") {
		address, err := c.readAddress()
		if err != nil {
			return err
		}
		data["return_address"] = address
	}
	verification, err := c.emailStatus(nil)
	if err != nil {
		return err
	}
	data["email_verification"] = verification
	return c.JSON(200, data)
}

func readAppearance(c *RequestContext, includeURL bool) (map[string]string, error) {
	var copyright, icp, police, link string
	err := c.Server.accounts.QueryRowContext(c.Context(), "SELECT copyright_text,icp_number,police_number,police_url FROM qsl_appearance_settings WHERE id=1").Scan(&copyright, &icp, &police, &link)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	data := map[string]string{"copyright_text": copyright, "icp_number": icp, "police_number": police, "police_url": link}
	if includeURL {
		// 旧数据格式即便已失效，管理员仍须能进入设置修复。
		siteURL := c.Server.localHTTPSOrigin()
		if siteURL == "" {
			var e error
			siteURL, e = c.Server.storedSiteURL(c.R)
			if e != nil {
				return nil, e
			}
		}
		data["site_url"] = siteURL
	}
	return data, nil
}

func appearance(c *RequestContext) error {
	c.Server.siteEdit.Lock()
	defer c.Server.siteEdit.Unlock()
	if c.R.Method == "PUT" {
		var fields map[string]string
		if err := c.Decode(&fields); err != nil {
			return err
		}
		if len(fields) == 0 {
			return apiError(422, "未提交站点设置。")
		}
		limits := map[string]int{"site_url": 255, "copyright_text": 200, "icp_number": 100, "police_number": 100, "police_url": 500}
		values, err := readAppearance(c, true)
		if err != nil {
			return err
		}
		for k, v := range fields {
			if limits[k] == 0 || utf8.RuneCountInString(v) > limits[k] || strings.IndexFunc(v, unicode.IsControl) >= 0 {
				return apiError(422, "站点字段格式或长度无效。")
			}
			values[k] = strings.TrimSpace(v)
		}
		siteURL, siteChanged := fields["site_url"]
		if siteChanged {
			if c.Server.siteAddressLocked() {
				return apiError(409, "请先关闭邮迹内置 HTTPS，再修改站点地址。")
			}
			normalized, err := normalizeSiteURL(siteURL)
			if err != nil {
				return err
			}
			values["site_url"] = normalized
		}
		if values["police_url"] != "" {
			u, err := url.Parse(values["police_url"])
			if err != nil || u.User != nil || u.Scheme != "https" || u.Host != "beian.mps.gov.cn" && u.Host != "www.beian.gov.cn" {
				return apiError(422, "请填写公安备案官网的 HTTPS 链接。")
			}
		}
		err = c.write(func(tx *sql.Tx) error {
			if siteChanged {
				if err := c.upsert(tx, "qsl_platform_settings", "id", "site_url", 1, values["site_url"]); err != nil {
					return err
				}
			}
			if !siteChanged || len(fields) > 1 {
				if err := c.upsert(tx, "qsl_appearance_settings", "id", "copyright_text,icp_number,police_number,police_url", 1, values["copyright_text"], values["icp_number"], values["police_number"], values["police_url"]); err != nil {
					return err
				}
			}
			return c.audit(tx, "appearance", "platform", map[string]bool{"site_url_changed": siteChanged})
		})
		if err != nil {
			return err
		}
	}
	data, err := readAppearance(c, true)
	if err != nil {
		return err
	}
	view := make(map[string]any, len(data)+1)
	for k, v := range data {
		view[k] = v
	}
	state := c.Server.tlsStatus()
	if state.Enabled {
		view["site_url"] = state.Origin
	}
	view["tls"] = state
	return c.JSON(200, view)
}
