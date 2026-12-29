package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// 配置文件仅在选择内置 HTTPS 后创建，独立于网站根目录和业务数据库。
type tlsRecord struct {
	Enabled                bool
	Origin, Mode           string
	Chain, Key, AccountKey []byte
}
type tlsChange struct {
	Action      string `json:"action"`
	Password    string `json:"current_password"`
	Certificate string `json:"certificate"`
	PrivateKey  string `json:"private_key"`
	Agree       bool   `json:"agree"`
	Origin      string `json:"origin"`
}
type tlsView struct {
	SiteURL  *string `json:"site_url,omitempty"`
	Proxy    bool    `json:"proxy"`
	Demo     bool    `json:"demo"`
	Enabled  bool    `json:"enabled"`
	Busy     bool    `json:"busy"`
	Active   bool    `json:"active"`
	Mode     string  `json:"mode,omitempty"`
	Origin   string  `json:"origin,omitempty"`
	Issuer   string  `json:"issuer,omitempty"`
	Expires  int64   `json:"expires,omitempty"`
	Next     int64   `json:"next,omitempty"`
	Problem  string  `json:"problem,omitempty"`
	Redirect bool    `json:"redirect"`
}

type siteTLS struct {
	stopping                                    sync.WaitGroup
	mu                                          sync.RWMutex
	server                                      *Server
	file, webRoot                               string
	record                                      tlsRecord
	pair                                        *tls.Certificate
	serving, redirect                           *http.Server
	secureListener, plainListener               net.Listener
	pending, closed                             bool
	problem                                     string
	next                                        time.Time
	timer                                       *time.Timer
	failures                                    int
	ctx                                         context.Context
	cancel                                      context.CancelFunc
	issue                                       func(context.Context, tlsRecord, func(string, string)) (tlsRecord, error)
	challengeHost, challengePath, challengeText string
	listen                                      func(network, address string) (net.Listener, error)
}

func newSiteTLS(s *Server, web string) *siteTLS {
	dir := os.Getenv("POSTMARK_TLS_DIR")
	if dir == "" {
		if base, e := os.UserConfigDir(); e == nil {
			dir = filepath.Join(base, "postmark-ledger", authDigest(s.rootVersion)[:16], "tls")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &siteTLS{server: s, ctx: ctx, cancel: cancel, issue: issueSiteCertificate, listen: net.Listen}
	if web != "" {
		root, err := filepath.Abs(web)
		if err != nil {
			return m
		}
		m.webRoot = root
	}
	if filepath.IsAbs(dir) {
		m.file = filepath.Join(dir, "https.json")
	}
	return m
}

func (s *Server) localHTTPSOrigin() string {
	if s.direct == nil || s.siteHost != "" {
		return ""
	}
	m := s.direct
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.record.Enabled {
		return m.record.Origin
	}
	return ""
}
func (s *Server) siteAddressLocked() bool {
	if s.direct == nil || s.siteHost != "" {
		return false
	}
	m := s.direct
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.record.Enabled || m.pending
}
func (m *siteTLS) acceptHost(r *http.Request) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.record.Enabled && m.serving != nil && strings.EqualFold("https://"+strings.TrimSuffix(r.Host, ":443"), m.record.Origin)
}

func (s *Server) tlsStatus() tlsView {
	v := tlsView{Proxy: s.siteHost != "", Demo: s.Demo}
	if s.siteHost != "" {
		v.Origin = "https://" + s.siteHost
		return v
	}
	m := s.direct
	if m == nil {
		return v
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	v.Enabled = m.record.Enabled
	v.Busy = m.pending
	v.Mode = m.record.Mode
	v.Origin = m.record.Origin
	v.Active = m.serving != nil && m.pair != nil
	v.Problem = m.problem
	v.Redirect = m.redirect != nil
	if !m.next.IsZero() {
		v.Next = m.next.Unix()
	}
	if m.pair != nil && m.pair.Leaf != nil {
		v.Issuer = m.pair.Leaf.Issuer.CommonName
		v.Expires = m.pair.Leaf.NotAfter.Unix()
	}
	return v
}

// 敏感操作再次校验当前登录凭据，沿用账号安全页的频率限制。
func (c *RequestContext) confirmSystemChange(password, kind, action string) error {
	if password == "" || len(password) > 72 {
		return apiError(422, "请填写当前管理员密码。")
	}
	return c.write(func(tx *sql.Tx) error {
		var hash string
		err := tx.QueryRowContext(c.Context(), "SELECT password_hash FROM "+c.Table("qsl_admin_accounts")+" WHERE install_version=? AND auth_version=?"+c.Server.lock(), c.User.install, c.User.version).Scan(&hash)
		if err == sql.ErrNoRows {
			return expiredSession
		}
		if err != nil {
			return err
		}
		if err = c.verifyPassword(tx, authDigest("account-change:"+c.User.install), password, hash, false); err != nil {
			return err
		}
		return c.audit(tx, kind, "platform", map[string]string{"action": action})
	})
}
func siteTLSSettings(c *RequestContext) error {
	s := c.Server
	if c.R.Method == "GET" {
		return c.JSON(200, s.tlsStatus())
	}
	if s.siteHost != "" {
		return apiError(409, "当前由外部反向代理管理 HTTPS，请在代理端配置证书。")
	}
	if s.direct == nil || c.User.Demo {
		return apiError(403, "此环境不启用内置 HTTPS。")
	}
	if c.R.TLS == nil && (!localAddress(c.R.Host) || !localAddress(c.R.RemoteAddr)) {
		return apiError(403, "证书操作仅允许通过本机入口或本站 HTTPS 进行。")
	}
	var in tlsChange
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	switch in.Action {
	case "upload", "auto", "disable", "resume", "renew":
	default:
		return apiError(422, "未知的证书操作。")
	}
	s.siteEdit.Lock()
	defer s.siteEdit.Unlock()
	if s.updates.Status().Installing {
		return apiError(409, "正在安装程序更新，请稍后再试。")
	}
	if err := c.confirmSystemChange(in.Password, "site_tls", in.Action); err != nil {
		return err
	}
	in.Password = ""
	if in.Action == "disable" {
		// 停止本次连接所在的端口前先读取原值，避免前端还要向已停用的监听发送请求。
		raw, err := s.storedSiteURL(c.R)
		if err != nil {
			return err
		}
		if err := s.direct.disable(); err != nil {
			return err
		}
		status := s.tlsStatus()
		status.SiteURL = &raw
		return c.JSON(200, status)
	} else {
		origin, err := s.effectiveSiteURL(c.R)
		if err != nil {
			return err
		}
		if origin == "" {
			scheme := "http"
			if c.R.TLS != nil {
				scheme = "https"
			}
			origin, err = normalizeSiteURL(scheme + "://" + c.R.Host)
			if err != nil {
				return err
			}
		}
		target := secureOrigin(origin)
		if c.R.TLS == nil && strings.EqualFold(origin, "http://"+c.R.Host) {
			// HTTP 管理端口不能同时用于另一个 TLS 监听。
			target = secureOrigin("http://" + stripPort(c.R.Host))
		}
		if target == "" || in.Origin != target {
			return apiError(409, "站点地址已变化，请重新读取设置后操作。")
		}
		if err = s.direct.enable(target, in); err != nil {
			return err
		}
	}
	return c.JSON(200, s.tlsStatus())
}

func stripPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		if strings.Contains(h, ":") {
			return "[" + h + "]"
		}
		return h
	}
	return host
}
func secureOrigin(origin string) string {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	// 站点的显式非标准端口保留，默认 HTTP 端口切换为默认 HTTPS 端口。
	addr, e := normalizeSiteURL("https://" + u.Host)
	if e != nil {
		return ""
	}
	return addr
}
func parseSitePair(origin string, chain, key []byte, now time.Time) (*tls.Certificate, error) {
	u, e := url.Parse(origin)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" {
		return nil, apiError(422, "请先配置站点地址。")
	}
	if len(chain) == 0 || len(chain) > 256<<10 || len(key) == 0 || len(key) > 64<<10 {
		return nil, apiError(422, "请上传 PEM 证书链（最多 256 KB）和私钥（最多 64 KB）。")
	}
	cert, e := tls.X509KeyPair(chain, key)
	if e != nil {
		return nil, apiError(422, "证书与私钥不匹配或 PEM 格式不正确。请使用未加密的私钥。")
	}
	leaf, e := x509.ParseCertificate(cert.Certificate[0])
	if e != nil || leaf.IsCA || leaf.VerifyHostname(u.Hostname()) != nil {
		return nil, apiError(422, "证书未覆盖站点的域名或 IP。")
	}
	cert.Leaf = leaf
	if len(leaf.ExtKeyUsage) > 0 {
		server := false
		for _, use := range leaf.ExtKeyUsage {
			if use == x509.ExtKeyUsageServerAuth || use == x509.ExtKeyUsageAny {
				server = true
			}
		}
		if !server {
			return nil, apiError(422, "该证书不适用于 HTTPS 服务。")
		}
	}
	prev := leaf
	for i, der := range cert.Certificate {
		part, e := x509.ParseCertificate(der)
		if e != nil || i > 0 && prev.CheckSignatureFrom(part) != nil {
			return nil, apiError(422, "证书链格式或顺序不正确。请将站点证书放在最前。")
		}
		if !now.IsZero() && (now.Before(part.NotBefore) || !now.Before(part.NotAfter)) {
			return nil, apiError(422, "证书尚未生效或已到期。")
		}
		prev = part
	}
	return &cert, nil
}

var tlsStorageError = apiError(503, "无法访问私有证书目录，请检查 POSTMARK_TLS_DIR 及服务账号权限。")

// 私钥文件和临时文件均不能写入前端构建目录（包括软链接入口）。
func (m *siteTLS) privateDir() bool {
	if m.webRoot == "" {
		return true
	}
	root, err := filepath.EvalSymlinks(m.webRoot)
	if err != nil {
		return false
	}
	d, err := filepath.EvalSymlinks(filepath.Dir(m.file))
	if err != nil {
		return false
	}
	if !strings.EqualFold(filepath.VolumeName(root), filepath.VolumeName(d)) {
		return true
	}
	rel, err := filepath.Rel(root, d)
	return err == nil && !filepath.IsLocal(rel)
}
func (m *siteTLS) prepareStorage() error {
	if m.file == "" {
		return tlsStorageError
	}
	dir := filepath.Dir(m.file)
	if os.MkdirAll(dir, 0700) != nil {
		return tlsStorageError
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || !m.privateDir() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return tlsStorageError
	}
	return nil
}
func (m *siteTLS) store(r tlsRecord) error {
	if err := m.prepareStorage(); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(m.file), ".ssl-")
	if err != nil {
		return tlsStorageError
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(r); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return tlsStorageError
	}
	if os.Rename(f.Name(), m.file) != nil {
		return tlsStorageError
	}
	return nil
}
func (m *siteTLS) start() {
	if m.file == "" {
		m.problem = tlsStorageError.Error()
		return
	}
	st, e := os.Lstat(m.file)
	if os.IsNotExist(e) {
		return
	}
	if e != nil || !st.Mode().IsRegular() || m.prepareStorage() != nil || st.Size() > 600<<10 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		m.problem = tlsStorageError.Error()
		return
	}
	data, e := os.ReadFile(m.file)
	var r tlsRecord
	if e != nil || json.Unmarshal(data, &r) != nil {
		m.problem = tlsStorageError.Error()
		return
	}
	origin, err := normalizeSiteURL(r.Origin)
	if err != nil || origin != r.Origin || !strings.HasPrefix(origin, "https://") || r.Mode != "auto" && r.Mode != "upload" {
		m.problem = "证书配置无效，请使用本机入口重新设置。"
		return
	}
	m.record = r
	if !r.Enabled {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cert, err := parseSitePair(r.Origin, r.Chain, r.Key, time.Time{})
	if err != nil {
		m.problem = "已保存的证书不可用，请重新上传或关闭内置 HTTPS。"
		return
	}
	// 80 端口临时被占用不影响已签发证书，续期时重新检查。
	if err = m.openLocked(r.Origin, false); err != nil {
		m.problem = err.Error()
		return
	}
	m.pair = cert
	m.scheduleLocked()
}
func (m *siteTLS) enable(target string, in tlsChange) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.pending {
		return apiError(409, "正在处理证书，请稍后再试。")
	}
	if m.record.Enabled && m.record.Origin != target {
		return apiError(409, "请先关闭内置 HTTPS 再修改地址。")
	}
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return apiError(422, "站点地址无效。")
	}
	if u.Port() == "80" {
		return apiError(422, "HTTPS 不能使用 HTTP 验证端口 80，请更换站点端口。")
	}
	r := tlsRecord{Origin: target, Enabled: true, Mode: in.Action}
	switch in.Action {
	case "upload":
		r.Chain = []byte(strings.TrimSpace(in.Certificate))
		r.Key = []byte(strings.TrimSpace(in.PrivateKey))
	case "auto":
		if !in.Agree {
			return apiError(422, "请阅读并同意证书服务条款。")
		}
		if !publicCertificateHost(u.Hostname()) {
			return apiError(422, "自动申请需要公网域名或公网 IP。")
		}
		r.AccountKey = m.record.AccountKey
	case "resume", "renew":
		if m.record.Origin != target || m.record.Mode == "" || in.Action == "renew" && (!m.record.Enabled || m.record.Mode != "auto") {
			return apiError(409, "没有与当前地址匹配的已存证书。")
		}
		r = m.record
		r.Enabled = true
	default:
		return apiError(422, "证书操作无效。")
	}
	if r.Mode == "auto" && in.Action != "resume" {
		return m.requestLocked(r)
	}
	cert, err := parseSitePair(target, r.Chain, r.Key, time.Now())
	if err != nil {
		return err
	}
	if err = m.openLocked(target, false); err != nil {
		return err
	}
	if err = m.store(r); err != nil {
		if !m.record.Enabled {
			m.closeLocked()
		}
		return err
	}
	m.record = r
	m.pair = cert
	m.problem = ""
	m.failures = 0
	m.scheduleLocked()
	return nil
}

func (m *siteTLS) disable() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pending {
		return apiError(409, "证书申请中，请等待本次处理结束。")
	}
	if !m.record.Enabled {
		return nil
	}
	r := m.record
	r.Enabled = false
	if err := m.store(r); err != nil {
		return err
	}
	m.record = r
	m.problem = ""
	m.closeLocked()
	return nil
}

func (m *siteTLS) shutdown() {
	m.mu.Lock()
	m.closed = true
	m.cancel()
	m.closeLocked()
	m.mu.Unlock()
	m.stopping.Wait()
}
func (m *siteTLS) closeLocked() {
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	m.next = time.Time{}
	m.pair = nil
	// 同步释放端口，异步等待当前的关闭请求写完响应。
	for _, l := range []net.Listener{m.secureListener, m.plainListener} {
		if l != nil {
			_ = l.Close()
		}
	}
	m.secureListener, m.plainListener = nil, nil
	for _, s := range []*http.Server{m.serving, m.redirect} {
		if s != nil {
			m.stopping.Add(1)
			go func() {
				defer m.stopping.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				if s.Shutdown(ctx) != nil {
					_ = s.Close()
				}
			}()
		}
	}
	m.serving = nil
	m.redirect = nil
}

func (m *siteTLS) openLocked(origin string, requireHTTP bool) error {
	u, err := url.Parse(origin)
	if err != nil {
		return apiError(422, "站点地址无效。")
	}
	host, port := u.Hostname(), u.Port()
	if port == "" {
		port = "443"
	}
	bind := ""
	if localAddress(host) {
		bind = host
		if bind == "localhost" {
			bind = "127.0.0.1"
		}
	}
	var listener net.Listener
	if m.serving == nil {
		listener, err = m.listen("tcp", net.JoinHostPort(bind, port))
		if err != nil {
			return apiError(409, "无法监听 HTTPS 端口。请检查端口占用及监听权限。")
		}
	}
	if m.redirect == nil {
		h, err := m.listen("tcp", net.JoinHostPort(bind, "80"))
		if err != nil && requireHTTP {
			if listener != nil {
				listener.Close()
			}
			return apiError(409, "自动申请需要可用的 80 端口，请检查端口占用及权限。")
		}
		if err == nil {
			web := &http.Server{Handler: http.HandlerFunc(m.serveHTTP), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10}
			m.redirect = web
			m.plainListener = h
			go func() {
				if e := web.Serve(h); e != nil && !errors.Is(e, http.ErrServerClosed) {
					m.mu.Lock()
					if m.redirect == web {
						m.redirect = nil
					}
					m.mu.Unlock()
				}
			}()
		}
	}
	if listener != nil {
		server := &http.Server{Handler: m.server, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 75 * time.Second, MaxHeaderBytes: 64 << 10}
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			m.mu.RLock()
			defer m.mu.RUnlock()
			if m.serving != server || m.pair == nil || hello.ServerName != "" && !strings.EqualFold(hello.ServerName, host) {
				return nil, errors.New("站点证书不可用")
			}
			return m.pair, nil
		}}
		m.serving = server
		m.secureListener = listener
		go func() {
			if e := server.ServeTLS(listener, "", ""); e != nil && !errors.Is(e, http.ErrServerClosed) {
				m.mu.Lock()
				if m.serving == server {
					m.serving = nil
					m.problem = "HTTPS 监听停止，请检查端口后重新启用。"
				}
				m.mu.Unlock()
			}
		}()
	}
	return nil
}

func (m *siteTLS) serveHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	expected, path, value, config := m.challengeHost, m.challengePath, m.challengeText, m.record
	m.mu.RUnlock()
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	host := strings.TrimSuffix(r.Host, ":80")
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if path != "" && r.URL.Path == path && strings.EqualFold(host, expected) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, value)
		return
	}
	if !config.Enabled || strings.HasPrefix(r.URL.Path, "/.well-known/acme-challenge/") {
		http.NotFound(w, r)
		return
	}
	u, err := url.Parse(config.Origin)
	if err != nil || !strings.EqualFold(host, u.Hostname()) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", config.Origin+"/#home")
	w.WriteHeader(http.StatusFound)
}
