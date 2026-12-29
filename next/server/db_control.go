package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type databaseControl struct {
	gate    sync.RWMutex
	busy    atomic.Bool
	mail    sync.WaitGroup
	mu      sync.Mutex
	vault   databaseVault
	address databaseAddress
	ticket  databaseTicket
	job     databaseJob
	cancel  context.CancelFunc
	done    chan struct{}
	closed  bool
}
type databaseTicket struct {
	token, session, digest string
	expires                time.Time
	plan                   databasePlan
}
type databaseJob struct {
	ID        string `json:"id"`
	Stage     string `json:"stage"`
	Tables    int    `json:"tables"`
	Completed int    `json:"completed"`
	Rows      int64  `json:"rows"`
	Processed int64  `json:"processed"`
	Error     string `json:"error,omitempty"`
	session   string
	until     time.Time
}
type databaseAction struct {
	Action     string         `json:"action"`
	Target     databaseTarget `json:"target"`
	Password   string         `json:"current_password"`
	Ticket     string         `json:"ticket"`
	Confirm    string         `json:"confirm_database"`
	AllowPlain bool           `json:"allow_plain"`
}

func (s *Server) registerDatabase() {
	s.Handle("GET /api/database", databaseSettings, "root")
	s.Handle("POST /api/database", databaseSettings, "root")
}
func (d *databaseControl) stop() {
	d.mu.Lock()
	d.closed = true
	done := d.done
	if d.cancel != nil {
		d.cancel()
	}
	d.mu.Unlock()
	if done != nil {
		<-done
	}
	d.gate.Lock()
	d.mail.Wait()
	d.gate.Unlock()
}
func (s *Server) databaseProgress(w http.ResponseWriter, r *http.Request) {
	c := &RequestContext{Server: s, R: r, W: w}
	id, token, err := c.readCredential()
	d := &s.data
	d.mu.Lock()
	job := d.job
	d.mu.Unlock()
	if err != nil || id != "root" || job.ID == "" || r.URL.Query().Get("job") != job.ID || time.Now().After(job.until) || subtle.ConstantTimeCompare([]byte(job.session), []byte(authDigest(token))) != 1 {
		writeAPIError(w, apiError(403, "不能查看该迁移任务。"))
		return
	}
	_ = c.JSON(200, job)
}
func targetDigest(t databaseTarget) string { raw, _ := json.Marshal(t); return authDigest(string(raw)) }
func validateTarget(t *databaseTarget, allowPlain bool) error {
	if err := t.validate(); err != nil {
		return err
	}
	if !t.TLS && !localAddress(t.Host) && !allowPlain {
		return apiError(422, "跨主机连接默认需要校验 TLS。如确需明文连接，请明确确认。")
	}
	return nil
}
func requireEmptyDatabase(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = databaseName(ctx, conn, isPostgres(db)); err != nil {
		return err
	}
	return databaseEmpty(ctx, conn, isPostgres(db))
}
func databaseMessage(err error) string {
	switch {
	case errors.Is(err, installNotEmpty):
		return "目标必须是独立空库，不能覆盖现有表或视图。"
	case errors.Is(err, copyChanged):
		return "复制期间检测到源库变化，未切换。请暂停其他写入后使用空库重试。"
	case errors.Is(err, copyMismatch):
		return "校验未通过，继续使用原数据库。"
	case errors.Is(err, expiredSession):
		return "授权已失效，未切换数据库。请重新登录。"
	case errors.Is(err, copyUnsupported):
		return "发现无法对应的表、列或成员库，请先核对源库结构和程序版本。"
	case errors.Is(err, dbStorageError):
		return dbStorageError.Error()
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "操作超时或已取消，未切换数据库。"
	}
	var issue *httpError
	if errors.As(err, &issue) && issue.code == "SCHEMA_DIR_MISSING" {
		return "请为 MySQL 或 MariaDB 目标配置 POSTMARK_SCHEMA_DIR。"
	}
	return "数据库操作失败。请核对地址、账号权限和证书。若目标库已建表，请使用新的空库重试。"
}
func databaseSettings(c *RequestContext) error {
	s := c.Server
	d := &s.data
	if c.R.Method == "GET" {
		current := d.address
		if s.Demo {
			current = databaseAddress{Driver: "demo"}
		} else if current.Driver == "" {
			current.Driver = "mysql"
			if s.postgres() {
				current.Driver = "postgresql"
			}
		}
		d.mu.Lock()
		job := d.job
		d.mu.Unlock()
		data := map[string]any{"current": current, "demo": s.Demo, "drivers": []string{"mysql", "mariadb", "postgresql"}}
		if !s.Demo {
			data["transport"] = activeDBTransport(c.Context(), s.accounts, current.Driver)
		}
		if job.ID != "" && job.session == c.session.hash && time.Now().Before(job.until) {
			data["job"] = job
		}
		return c.JSON(200, data)
	}
	if s.Demo || c.User.Demo {
		return apiError(403, "演示站不连接或迁移真实业务库。")
	}
	if c.R.TLS == nil && s.siteHost == "" && (!localAddress(c.R.Host) || !localAddress(c.R.RemoteAddr)) {
		return apiError(403, "数据库操作仅允许在本站 HTTPS 或本机入口进行。")
	}
	var in databaseAction
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	if in.Action != "test" && in.Action != "preview" && in.Action != "migrate" {
		return apiError(422, "数据库操作无效。")
	}
	if err := validateTarget(&in.Target, in.AllowPlain); err != nil {
		return err
	}
	s.siteEdit.Lock()
	defer s.siteEdit.Unlock()
	if d.busy.Load() || s.tlsStatus().Busy || s.updates.Status().Installing {
		return apiError(409, "站点正在更新或迁移，请稍后再试。")
	}
	if err := c.confirmSystemChange(in.Password, "site_database", in.Action); err != nil {
		return err
	}
	in.Password = ""
	if in.Action == "migrate" {
		if in.Confirm != in.Target.Name {
			return apiError(422, "请准确输入目标数据库名确认迁移。")
		}
		d.mu.Lock()
		t := d.ticket
		if d.closed || t.token == "" || !time.Now().Before(t.expires) || t.session != c.session.hash || t.digest != targetDigest(in.Target) || subtle.ConstantTimeCompare([]byte(in.Ticket), []byte(t.token)) != 1 {
			d.mu.Unlock()
			return apiError(409, "预检已过期或连接信息已改变，请重新预检。")
		}
		d.ticket = databaseTicket{}
		d.job = databaseJob{ID: sessionToken(), Stage: "waiting", Tables: t.plan.Tables, Rows: t.plan.Rows, session: c.session.hash, until: c.session.expires}
		job := d.job
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		d.cancel = cancel
		d.done = make(chan struct{})
		d.busy.Store(true)
		d.mu.Unlock()
		go s.transferBusiness(ctx, in.Target, c.session.hash, c.User.version)
		return c.JSON(202, job)
	}
	ctx, cancel := context.WithTimeout(c.Context(), 90*time.Second)
	defer cancel()
	dest, err := in.Target.open()
	if err != nil {
		return apiError(422, databaseMessage(err))
	}
	defer dest.Close()
	err = requireEmptyDatabase(ctx, dest)
	if in.Action == "test" && errors.Is(err, installNotEmpty) {
		return c.JSON(200, map[string]any{"connected": true, "empty": false})
	}
	if err != nil {
		return apiError(422, databaseMessage(err))
	}
	if in.Action == "test" {
		return c.JSON(200, map[string]any{"connected": true, "empty": true})
	}
	if err = d.vault.preflight(); err != nil {
		return err
	}
	if _, err = businessDDL(isPostgres(dest), ""); err != nil {
		return apiError(422, databaseMessage(err))
	}
	plan, err := makeDatabasePlan(ctx, s.accounts, s.postgres())
	if err != nil {
		return apiError(422, databaseMessage(err))
	}
	t := databaseTicket{token: sessionToken(), session: c.session.hash, digest: targetDigest(in.Target), expires: time.Now().Add(10 * time.Minute), plan: plan}
	d.mu.Lock()
	d.ticket = t
	d.mu.Unlock()
	return c.JSON(200, map[string]any{"plan": plan, "ticket": t.token, "expires": t.expires.Unix()})
}

func (s *Server) transferBusiness(ctx context.Context, target databaseTarget, session, version string) {
	d := &s.data
	d.gate.Lock()
	var err error
	var dest *sql.DB
	defer func() {
		if recover() != nil {
			err = copyMismatch
		}
		if dest != nil {
			dest.Close()
		}
		d.mu.Lock()
		if err != nil {
			d.job.Stage = "failed"
			d.job.Error = databaseMessage(err)
		} else {
			d.job.Stage = "done"
		}
		d.cancel()
		d.cancel = nil
		d.busy.Store(false)
		close(d.done)
		d.mu.Unlock()
		d.gate.Unlock()
	}()
	d.mail.Wait()
	// 等待已进入请求完成后，重验发起者会话。期间撤销权限时不能切换。
	var count int
	if err = s.accounts.QueryRowContext(ctx, "SELECT COUNT(*) FROM admin_sessions s JOIN qsl_admin_accounts a ON a.auth_version=s.auth_version WHERE s.token_hash=? AND a.auth_version=? AND s.expires_at>?", session, version, dbTime(time.Now())).Scan(&count); err != nil || count != 1 {
		err = expiredSession
		return
	}
	if err = d.vault.preflight(); err != nil {
		return
	}
	dest, err = target.open()
	if err != nil {
		return
	}
	report := func(phase string, n int, rows int64) {
		d.mu.Lock()
		d.job.Stage = phase
		d.job.Completed = n
		d.job.Processed = rows
		d.mu.Unlock()
	}
	plan, e := copyDatabase(ctx, s.accounts, dest, report)
	if e != nil {
		err = e
		return
	}
	d.mu.Lock()
	d.job.Tables = plan.Tables
	d.job.Rows = plan.Rows
	d.mu.Unlock()
	report("activate", plan.Tables, plan.Rows)
	if err = dest.QueryRowContext(ctx, "SELECT COUNT(*) FROM qsl_admin_accounts WHERE install_version=? AND auth_version=?", s.rootVersion, version).Scan(&count); err != nil || count != 1 {
		err = copyMismatch
		return
	}
	if err = ctx.Err(); err != nil {
		return
	}
	if err = d.vault.save(databaseProfile{Target: target, Root: s.rootUsername, Version: s.rootVersion}, false); err != nil {
		return
	}
	old := s.accounts
	s.accounts = dest
	s.DB = dest
	dest = nil
	d.address = target.address()
	s.State.Delete("history.ready")
	s.State.Delete("journal.ready")
	s.State.Delete("tracking.health")
	s.State.Range(func(k, v any) bool {
		if str, ok := k.(string); ok && strings.HasPrefix(str, "guide.") {
			s.State.Delete(k)
		}
		return true
	})
	_ = old.Close()
}
