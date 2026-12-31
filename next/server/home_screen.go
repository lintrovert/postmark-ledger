package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/idna"
)

// 只保存来源，不接收页面路径、凭据、查询参数、片段或通配符。
func normalizeSiteURL(raw string) (string, error) {
	invalid := apiError(422, "请填写 HTTP 或 HTTPS 站点地址，只包含 IP、域名和可选端口。")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, "\\?#@%") || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", invalid
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.Path != "" && u.Path != "/" || u.Scheme != "https" && u.Scheme != "http" || strings.HasSuffix(u.Host, ":") {
		return "", invalid
	}
	name := u.Hostname()
	if ip, err := netip.ParseAddr(name); err == nil {
		if ip.IsUnspecified() || ip.IsMulticast() || ip.Is4In6() || ip.Is6() != strings.HasPrefix(u.Host, "[") {
			return "", invalid
		}
		name = ip.String()
		if ip.Is6() {
			name = "[" + name + "]"
		}
	} else {
		if strings.HasPrefix(u.Host, "[") {
			return "", invalid
		}
		name, err = idna.Lookup.ToASCII(strings.ToLower(name))
		if err != nil || len(name) > 253 {
			return "", invalid
		}
		for _, label := range strings.Split(name, ".") {
			if !dnsLabel.MatchString(label) {
				return "", invalid
			}
		}
		// 浏览器会把某些数字写法当作另一台 IPv4 主机。
		last := name[strings.LastIndex(name, ".")+1:]
		if strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x") && strings.Trim(last[2:], "0123456789abcdef") == "" {
			return "", invalid
		}
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return "", invalid
		}
		if !(u.Scheme == "https" && n == 443 || u.Scheme == "http" && n == 80) {
			name += ":" + port
		}
	}
	origin := u.Scheme + "://" + name
	if len(origin) > 255 {
		return "", invalid
	}
	return origin, nil
}

func (s *Server) storedSiteURL(r *http.Request) (string, error) {
	var raw string
	err := s.accounts.QueryRowContext(r.Context(), "SELECT site_url FROM qsl_platform_settings WHERE id=1").Scan(&raw)
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	return raw, nil
}

func (s *Server) effectiveSiteURL(r *http.Request) (string, error) {
	if addr := s.localHTTPSOrigin(); addr != "" {
		return addr, nil
	}
	raw, err := s.storedSiteURL(r)
	if err != nil {
		return "", err
	}
	return normalizeSiteURL(raw)
}

// 邮件不能直接使用客户端提交的 Host。只采用显式保存的地址、已校验反代主机或本机入口。
func (c *RequestContext) recoveryOrigin() (string, error) {
	origin, err := c.Server.effectiveSiteURL(c.R)
	if err != nil {
		return "", err
	}
	if origin == "" {
		if c.Server.siteHost != "" {
			origin, err = normalizeSiteURL("https://" + c.Server.siteHost)
		} else if localAddress(c.R.Host) {
			scheme := "http"
			if c.R.TLS != nil {
				scheme = "https"
			}
			origin, err = normalizeSiteURL(scheme + "://" + c.R.Host)
		}
	}
	if err != nil || origin == "" || !strings.HasPrefix(origin, "https://") && !localAddress(strings.TrimPrefix(origin, "http://")) {
		return "", apiError(503, "找回密码需要可信的 HTTPS 站点地址，请联系管理员。")
	}
	return origin, nil
}

func (c *RequestContext) homeURL() (string, error) {
	origin, err := c.Server.effectiveSiteURL(c.R)
	if err != nil {
		return "", err
	}
	// 相对链接由浏览器按实际访问的协议、Host 和端口解析，绝不带回当前页面的令牌。
	return origin + "/#home", nil
}

func registerHomeScreen(s *Server) {
	serve := func(path string, h apiHandler) {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			s.router.Handle(method, path, func(g *gin.Context) {
				if err := h(&RequestContext{Server: s, R: g.Request, W: g.Writer}); err != nil {
					writeAPIError(g.Writer, err)
				}
			})
		}
	}
	serve("/manifest.webmanifest", appManifest)
	serve("/app-launch", func(c *RequestContext) error {
		target, err := c.homeURL()
		if err != nil {
			return err
		}
		c.W.Header().Set("Location", target)
		c.W.Header().Set("Referrer-Policy", "no-referrer")
		c.W.WriteHeader(http.StatusFound)
		return nil
	})
	s.Public("GET /api/home-screen", func(c *RequestContext) error {
		target, err := c.homeURL()
		if err != nil {
			return err
		}
		return c.JSON(200, map[string]string{"url": target})
	})
}

func appManifest(c *RequestContext) error {
	// 不在清单中固化某台服务器的地址。每次从桌面启动时解析当前设置。
	lang := "zh-Hans"
	switch value := c.R.URL.Query().Get("lang"); value {
	case "en", "ja", "fr", "ru":
		lang = value
	}
	name := siteNameFor(lang)
	data, err := json.Marshal(map[string]any{
		"id": "/", "name": name, "short_name": name, "lang": lang,
		"start_url": "/app-launch", "scope": "/", "display": "standalone",
		"background_color": "#f7f8fa", "theme_color": "#ffffff",
		"icons": []map[string]string{
			{"src": "/assets/postrace-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any"},
			{"src": "/assets/postrace-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any maskable"},
		},
	})
	if err != nil {
		return err
	}
	c.W.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	c.W.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if c.R.Method == http.MethodHead {
		c.W.WriteHeader(200)
		return nil
	}
	_, err = c.W.Write(data)
	return err
}
