package main

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

func (s *Server) registerUpdates() {
	s.updates = hota.New(hota.Config{Edition: hota.Edition}, false, s.Demo)
	receive := func(g *gin.Context) { s.updates.ServePush(g.Writer, g.Request) }
	s.router.Any(hota.PushPath, receive)
	s.Handle("GET /api/changelog", func(c *RequestContext) error {
		return c.JSON(200, s.updates.News(c.User.Root))
	})
	s.Handle("GET /api/hota", func(c *RequestContext) error { return updateStatus(c, 200) }, "root")
	s.Handle("POST /api/hota", manageUpdates, "root")
}
func updateStatus(c *RequestContext, code int) error {
	status := c.Server.updates.Status()
	if base, err := c.Server.effectiveSiteURL(c.R); err == nil {
		status.PushURL = base + hota.PushPath
	}
	return c.JSON(code, status)
}
func health(c *RequestContext) error {
	info := map[string]any{"ok": true, "demo": c.Server.Demo}
	if hota.IsProbe(c.R) {
		tls := c.Server.tlsStatus()
		if tls.Enabled && !tls.Active {
			return apiError(503, "内置 HTTPS 尚未就绪。")
		}

		info["version"] = hota.Version
		info["release_name"] = hota.ReleaseName
		info["identity"] = hota.Stamp

	}
	return c.JSON(200, info)
}
func updateOrigin(c *RequestContext) bool {
	return c.R.TLS != nil || c.Server.siteHost != "" || localAddress(c.R.Host) && localAddress(c.R.RemoteAddr)
}
func manageUpdates(c *RequestContext) error {
	var in struct {
		Action     string `json:"action"`
		Channel    string `json:"channel"`
		Policy     string `json:"policy"`
		AcceptPush *bool  `json:"accept_push"`
		Consent    bool   `json:"consent"`
		Password   string `json:"current_password"`
		Version    string `json:"version"`
		Hash       string `json:"sha256"`
		Hub        string `json:"hub"`
		Key        string `json:"key"`
	}
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	m := c.Server.updates
	if m.Status().Demo || c.User.Demo {
		return apiError(403, "演示环境不能执行在线更新。")
	}
	if !m.Status().Ready {
		return apiError(409, "请在服务器完成更新源配置后重试。")
	}
	var err error
	switch in.Action {
	case "check":
		err = m.Check(c.Context(), false)
	case "defer":
		err = m.Defer(in.Hash)
	case "pair":
		if !updateOrigin(c) {
			return apiError(403, "仅允许从本机管理入口或 HTTPS 操作。")
		}
		if err = hota.CheckPair(in.Hub, in.Key); err != nil {
			return apiError(422, err.Error())
		}
		if err = c.confirmSystemChange(in.Password, "site_hota", in.Action); err != nil {
			return err
		}
		// Key 只能使用一次。关闭网页不中断已发出的对接，请求自身有超时。
		err = m.Pair(context.WithoutCancel(c.Context()), in.Hub, in.Key)
	case "settings", "install":
		if !updateOrigin(c) {
			return apiError(403, "仅允许从本机管理入口或 HTTPS 操作。")
		}
		if in.Action == "settings" && (in.AcceptPush == nil || in.Policy != "manual" && in.Policy != "notify" && in.Policy != "auto" || in.Channel != "release" && in.Channel != "beta") {
			return apiError(422, "请明确选择更新通道和更新方式。")
		}
		if in.Action == "install" && (in.Version == "" || len(in.Hash) != 64) {
			return apiError(422, "请确认要安装的更新。")
		}
		c.Server.siteEdit.Lock()
		defer c.Server.siteEdit.Unlock()
		if c.Server.tlsStatus().Busy {
			return apiError(409, "正在签发证书，请稍后再试。")
		}
		// 始终以持锁后读取的真实策略为准。已授权通道内只切换推送无需重复验密。
		state := m.Status()
		authorizeAuto := in.Action == "settings" && in.Policy == "auto" && (state.Policy != "auto" || state.Channel != in.Channel)
		if authorizeAuto {
			if !in.Consent {
				return apiError(422, "请先确认允许自动升级。")
			}
			if err = c.confirmSystemChange(in.Password, "site_hota", in.Action); err != nil {
				return err
			}
		} else {
			if err = c.write(func(tx *sql.Tx) error {
				return c.audit(tx, "site_hota", "platform", map[string]string{"action": in.Action})
			}); err != nil {
				return err
			}
		}
		if in.Action == "settings" {
			err = m.Configure(in.Channel, in.Policy, *in.AcceptPush)
		} else {
			err = m.Install(in.Version, in.Hash)
		}
	default:
		return apiError(422, "未知的更新操作。")
	}
	if err != nil {
		return apiError(409, err.Error())
	}
	code := http.StatusOK
	if in.Action == "install" {
		code = http.StatusAccepted
	}
	return updateStatus(c, code)
}
