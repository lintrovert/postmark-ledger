package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

const idleSeconds = 3600
const rememberSeconds = 30 * 24 * 3600

var permissionLabels = map[string]string{
	"cards": "求戳信与明信片", "gallery": "图片图库", "notifications": "邮件通知", "address": "回邮地址", "manage_records": "录入及编辑",
	"remove_records": "删除记录", "receive_units": "逐件核收", "send_parcels": "登记寄出", "print_labels": "寄送打印", "export_records": "导出记录",
}

func allPermissions() map[string]bool {
	out := make(map[string]bool, len(permissionLabels))
	for k := range permissionLabels {
		out[k] = true
	}
	return out
}

func parsePermissions(raw string) (map[string]bool, error) {
	out := allPermissions()
	if raw == "" || raw == "null" || raw == "[]" {
		return out, nil
	}
	var stored map[string]*bool
	if json.Unmarshal([]byte(raw), &stored) != nil {
		return nil, apiError(403, "账号权限配置无效。")
	}
	for key, value := range stored {
		if _, ok := out[key]; ok {
			out[key] = value != nil && *value
		}
	}
	return out, nil
}

type loginSession struct {
	token, hash string
	expires     time.Time
	idle        bool
}

var authCredential = regexp.MustCompile(`^([a-f0-9]{32}\.)?[a-f0-9]{64}$`)
var expiredSession = apiError(401, "登录已过期，请重新登录。")
var wrongLogin = apiError(401, "账号或密码错误。")

func authDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sessionToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func browserID(credential string) string {
	tenant := ""
	if len(credential) == 97 {
		tenant = credential[:33]
	}
	return tenant + "browser-" + authDigest(credential)[:32]
}

func (s *Server) cookieName() string {
	if s.Demo {
		return "postmark_go_demo"
	}
	return "postmark_browser_session"
}

func (c *RequestContext) setCookie(credential string, age int) {
	cookie := &http.Cookie{Name: c.Server.cookieName(), Value: credential, Path: "/api/", HttpOnly: true, Secure: c.R.TLS != nil || c.Server.siteHost != "", SameSite: http.SameSiteStrictMode, MaxAge: age}
	if age > 0 {
		cookie.Expires = time.Now().Add(time.Duration(age) * time.Second)
	}
	http.SetCookie(c.W, cookie)
}

func (c *RequestContext) readCredential() (string, string, error) {
	raw := c.R.Header.Get("X-Admin-Token")
	if auth := c.R.Header.Get("Authorization"); auth != "" {
		if !strings.HasPrefix(auth, "Bearer ") {
			return "", "", expiredSession
		}
		raw = strings.TrimPrefix(auth, "Bearer ")
	}
	if raw == "" || strings.Contains(raw, "browser-") {
		cookie, err := c.R.Cookie(c.Server.cookieName())
		if err != nil || (raw != "" && subtle.ConstantTimeCompare([]byte(raw), []byte(browserID(cookie.Value))) != 1) {
			return "", "", expiredSession
		}
		raw = cookie.Value
	}
	if !authCredential.MatchString(raw) {
		return "", "", expiredSession
	}
	if tenant, token, ok := strings.Cut(raw, "."); ok {
		return tenant, token, nil
	}
	return "root", raw, nil
}

func (c *RequestContext) loadUser(tx *sql.Tx, id string, lock bool) (User, error) {
	s := c.Server
	if id == "root" {
		return User{ID: id, Root: true, Username: s.rootUsername, DisplayName: s.rootUsername, install: s.rootVersion, Permissions: allPermissions()}, nil
	}
	if !userIDPattern.MatchString(id) {
		return User{}, expiredSession
	}
	var u User
	var permissions, status, until string
	query := "SELECT id,username,display_name,status,COALESCE(permissions,''),COALESCE(database_name,''),install_version,COALESCE(ban_until,''),can_invite FROM qsl_platform_users WHERE id=?"
	if lock {
		query += s.lock()
	}
	err := tx.QueryRowContext(c.Context(), query, id).Scan(&u.ID, &u.Username, &u.DisplayName, &status, &permissions, &u.storage, &u.install, &until, &u.CanInvite)
	if err == sql.ErrNoRows {
		return u, expiredSession
	}
	if err != nil {
		return u, err
	}
	if lock && status == "banned" && u.validStorage() && until != "" && until <= dbTime(time.Now()) {
		if _, err = tx.ExecContext(c.Context(), "DELETE FROM "+u.table("admin_sessions")); err != nil {
			return u, err
		}
		if _, err = tx.ExecContext(c.Context(), "UPDATE qsl_platform_users SET status='active',ban_until=NULL WHERE id=?", id); err != nil {
			return u, err
		}
		if _, err = tx.ExecContext(c.Context(), `INSERT INTO qsl_platform_audit(actor,action,target,details,created_at) VALUES('system','ban_expired',?,'{"status":"active"}',?)`, id, dbTime(time.Now())); err != nil {
			return u, err
		}
		status = "active"
	}
	if status != "active" || u.ID != id || !u.validStorage() || u.install == "" {
		return u, apiError(403, "账号尚未启用或已停用。")
	}
	u.Demo = !s.Demo && strings.EqualFold(u.Username, "demo")
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	u.Permissions, err = parsePermissions(permissions)
	return u, err
}

func (c *RequestContext) authenticate() error {
	id, token, err := c.readCredential()
	if err != nil {
		return err
	}
	ctx := c.Context()
	tx, err := c.Server.accounts.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	u, err := c.loadUser(tx, id, false)
	if err != nil {
		return err
	}
	sm := loginSession{token: token, hash: authDigest(token)}
	var expires, lastSeen string
	now := time.Now().UTC()
	err = tx.QueryRowContext(ctx, `SELECT a.auth_version,a.email,s.expires_at,s.idle_timeout,COALESCE(d.last_seen_at,'')
        FROM `+u.table("admin_sessions")+` s JOIN `+u.table("qsl_admin_accounts")+` a ON a.auth_version=s.auth_version
        LEFT JOIN `+u.table("admin_session_details")+` d ON d.token_hash=s.token_hash
        WHERE s.token_hash=? AND a.install_version=? AND s.expires_at>?`, sm.hash, u.install, dbTime(now)).Scan(&u.version, &u.Email, &expires, &sm.idle, &lastSeen)
	if err == sql.ErrNoRows {
		return expiredSession
	}
	if err != nil {
		return err
	}
	if sm.expires, err = time.Parse(time.DateTime, expires); err != nil {
		return err
	}
	if u.Demo && !c.demoReadAllowed(u.ID) {
		return apiError(403, "演示账号仅可浏览演示数据。")
	}
	if lastSeen != "" && lastSeen <= dbTime(now.Add(-time.Minute)) {
		if _, err = tx.ExecContext(ctx, "UPDATE "+u.table("admin_session_details")+" SET last_seen_at=? WHERE token_hash=? AND last_seen_at<=?", dbTime(now), sm.hash, dbTime(now.Add(-time.Minute))); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	c.User, c.session = u, sm
	return nil
}

// 旧版公开演示账号只允许访问逐项审核过的只读接口。
func (c *RequestContext) demoReadAllowed(id string) bool {
	for _, k := range []string{"owner", "tenant"} {
		for _, value := range c.R.URL.Query()[k] {
			if value != id {
				return false
			}
		}
	}
	if c.R.URL.Path == "/api/auth" {
		return true
	}
	if c.R.Method == "GET" {
		switch c.R.URL.Path {
		case "/api/site", "/api/letters", "/api/settings", "/api/letter-pool", "/api/dispatch", "/api/unit-events", "/api/letter-units-print", "/api/return-print":
			return true
		}
	}
	return false
}

func auth(c *RequestContext) error {
	action := c.R.URL.Query().Get("action")
	if action == "" {
		return c.login()
	}
	if err := c.authenticate(); err != nil {
		return err
	}
	db, ctx := c.Server.accounts, c.Context()
	switch action {
	case "logout":
		if _, err := db.ExecContext(ctx, "DELETE FROM "+c.Table("admin_sessions")+" WHERE token_hash=?", c.session.hash); err != nil {
			return err
		}
		c.setCookie("", -1)
		return c.JSON(200, map[string]bool{"logged_out": true})
	case "activity":
		var input struct {
			Age int `json:"age_seconds"`
		}
		if err := c.DecodeStrict(&input); err != nil {
			return err
		}
		if input.Age < 0 || input.Age >= idleSeconds {
			return apiError(422, "操作时间无效。")
		}
		if c.session.idle {
			now := time.Now().UTC()
			later := now.Add(time.Duration(idleSeconds-input.Age) * time.Second)
			_, err := db.ExecContext(ctx, "UPDATE "+c.Table("admin_sessions")+" SET expires_at=? WHERE token_hash=? AND idle_timeout=1 AND expires_at>? AND expires_at<?", dbTime(later), c.session.hash, dbTime(now), dbTime(later))
			if err != nil {
				return err
			}
			if err = c.authenticate(); err != nil {
				return err
			}
		}
	case "session":
	default:
		return apiError(400, "未知的会话操作。")
	}
	return c.JSON(200, map[string]any{"idle": c.session.idle, "ttl": c.session.expires.Unix() - time.Now().Unix()})
}

func (c *RequestContext) loginTarget(tx *sql.Tx, identity string) (User, error) {
	var id, version string
	var err error
	switch {
	case identity == c.Server.rootUsername:
		id = "root"
	case strings.Contains(identity, "@"):
		err = tx.QueryRowContext(c.Context(), `SELECT MIN(owner),MIN(install_version) FROM qsl_recovery_directory
            WHERE email_hash=? HAVING COUNT(*)=1`, authDigest(strings.ToLower(identity))).Scan(&id, &version)
	default:
		err = tx.QueryRowContext(c.Context(), "SELECT id FROM qsl_platform_users WHERE LOWER(username)=LOWER(?)", identity).Scan(&id)
	}
	if err == sql.ErrNoRows {
		return User{}, wrongLogin
	}
	if err != nil {
		return User{}, err
	}
	u, err := c.loadUser(tx, id, true)
	if err != nil {
		return u, err
	}
	if (version != "" && version != u.install) || (version == "" && identity != u.Username) {
		return u, wrongLogin
	}
	return u, nil
}

func (c *RequestContext) securityEvent(tx *sql.Tx, event string, count int64) error {
	_, err := tx.ExecContext(c.Context(), "INSERT INTO "+c.Table("admin_security_events")+"(install_version,event,affected_count,created_at) VALUES(?,?,?,?)", c.User.install, event, count, dbTime(time.Now()))
	return err
}

// 登录和敏感操作使用独立计数器。失败记录与锁定在同一事务提交。
func (c *RequestContext) verifyPassword(tx *sql.Tx, key, password, hash string, login bool) error {
	ctx := c.Context()
	table := c.Table("admin_login_attempts")
	if _, err := tx.ExecContext(ctx, c.Server.insertIgnore()+table+"(client_hash) VALUES(?)", key); err != nil {
		return err
	}
	var failures int
	var blocked int64
	if err := tx.QueryRowContext(ctx, "SELECT failures,blocked_until FROM "+table+" WHERE client_hash=?"+c.Server.lock(), key).Scan(&failures, &blocked); err != nil {
		return err
	}
	now := time.Now().Unix()
	if blocked > now {
		c.W.Header().Set("Retry-After", strconv.FormatInt(blocked-now, 10))
		return apiError(429, "验证次数过多，请稍后再试。")
	}
	if password == "" || len(password) > 72 || strings.ContainsRune(password, 0) || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		event := "password_check"
		msg := apiError(422, "当前密码不正确。")
		if login {
			event = "login"
			msg = wrongLogin
		}
		if blocked > 0 {
			failures = 0
			blocked = 0
		}
		failures++
		if failures >= 5 {
			blocked = now + 900
			if err := c.securityEvent(tx, event+"_limited", 0); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET failures=?,blocked_until=? WHERE client_hash=?", failures, blocked, key); err != nil {
			return err
		}
		if err := c.securityEvent(tx, event+"_failed", 0); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return msg
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE client_hash=?", key)
	return err
}

func (c *RequestContext) login() error {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember_browser"`
	}
	if err := c.DecodeStrict(&input); err != nil {
		return err
	}
	identity := strings.TrimSpace(input.Username)
	if identity == "" || len(identity) > 254 {
		return wrongLogin
	}
	ctx := c.Context()
	tx, err := c.Server.accounts.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	u, err := c.loginTarget(tx, identity)
	if err != nil {
		var e *httpError
		if errors.As(err, &e) {
			return wrongLogin
		}
		return err
	}
	c.User = u
	var hash string
	err = tx.QueryRowContext(ctx, "SELECT password_hash,email,auth_version FROM "+c.Table("qsl_admin_accounts")+" WHERE install_version=?"+c.Server.lock(), u.install).Scan(&hash, &u.Email, &u.version)
	fresh := err == sql.ErrNoRows && !u.Root
	if fresh {
		err = tx.QueryRowContext(ctx, "SELECT password_hash,email,install_version FROM qsl_platform_users WHERE id=?", u.ID).Scan(&hash, &u.Email, &u.version)
	}
	if err != nil {
		return err
	}
	if strings.Contains(identity, "@") && !strings.EqualFold(identity, u.Email) {
		return wrongLogin
	}
	ip, _, _ := net.SplitHostPort(c.R.RemoteAddr)
	if err = c.verifyPassword(tx, authDigest(ip+u.install), input.Password, hash, true); err != nil {
		return err
	}
	if fresh {
		if _, err = tx.ExecContext(ctx, "INSERT INTO "+c.Table("qsl_admin_accounts")+"(install_version,password_hash,email,auth_version) VALUES(?,?,?,?)", u.install, hash, u.Email, u.version); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	ttl, cookieAge := idleSeconds, 0
	if input.Remember {
		ttl, cookieAge = rememberSeconds, rememberSeconds
	}
	token := sessionToken()
	if _, err = tx.ExecContext(ctx, "DELETE FROM "+c.Table("admin_sessions")+" WHERE expires_at<=?", dbTime(now)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO "+c.Table("admin_sessions")+"(token_hash,auth_version,expires_at,idle_timeout) VALUES(?,?,?,?)", authDigest(token), u.version, dbTime(now.Add(time.Duration(ttl)*time.Second)), !input.Remember); err != nil {
		return err
	}
	ua := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, c.R.UserAgent()))
	if len(ua) > 255 {
		ua = ua[:255]
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO "+c.Table("admin_session_details")+"(token_hash,created_at,last_seen_at,user_agent) VALUES(?,?,?,?)", authDigest(token), dbTime(now), dbTime(now), string(ua)); err != nil {
		return err
	}
	if err = c.securityEvent(tx, "login_success", 0); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if !u.Root {
		token = u.ID + "." + token
	}
	c.setCookie(token, cookieAge)
	c.User = u
	data := c.siteData()
	data["browser_session"], data["idle"], data["ttl"] = browserID(token), !input.Remember, ttl
	return c.JSON(200, data)
}
