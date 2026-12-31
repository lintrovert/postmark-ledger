package main

import (
	"database/sql"
	"os"
	"regexp"
	"strings"
	"time"
)

// 成员数据库沿用项目已有的建表脚本。脚本目录只能由服务端指定。
var memberSchemas = []string{"rate-limits", "platform-audit", "security-events", "recovery-directory", "email-verification", "password-recovery", "platform", "auth", "settings", "appearance", "postmark", "pooling", "tracking", "dispatch", "tracking-legs", "workdesk", "atlas", "atlas-review-notes"}
var memberNameRE = regexp.MustCompile(`\b(CREATE TABLE IF NOT EXISTS|REFERENCES|CONSTRAINT|LIKE|INSERT IGNORE INTO) ([a-z_]+)\b`)

func (s *Server) memberDDL(id string) ([]string, error) {
	prefix := memberPrefix(id)
	if s.Demo {
		return []string{demoAccountTables(prefix)}, nil
	}
	return businessDDL(s.postgres(), prefix)
}

func projectSchema(prefix string) ([]string, error) {
	dir := os.Getenv("POSTRACE_SCHEMA_DIR")
	if dir == "" {
		return nil, apiCode(503, "SCHEMA_DIR_MISSING", "开通成员需由管理员指定项目的 database 脚本目录。")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, apiError(503, "成员建表脚本目录无效。")
	}
	defer root.Close()
	var statements []string
	for _, name := range memberSchemas {
		raw, err := root.ReadFile(name + ".sql")
		if err != nil {
			return nil, apiError(503, "成员建表脚本不完整。")
		}
		for _, stmt := range strings.Split(string(raw), ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			if !strings.HasPrefix(stmt, "CREATE TABLE IF NOT EXISTS ") && stmt != "INSERT IGNORE INTO postmark_tracking_settings(id) VALUES(1)" {
				return nil, apiError(503, "成员建表脚本版本不受支持。")
			}
			statement := memberNameRE.ReplaceAllString(stmt, "${1} `"+prefix+"${2}`")
			if stmt == statement {
				return nil, apiError(503, "无法确定成员数据表。")
			}
			statements = append(statements, statement)
		}
	}
	return statements, nil
}

// MySQL 建表会隐式提交事务。命名锁与原站共用，开通过程可重试，全部建表成功后才允许登录。
func (c *RequestContext) provisionMember(id, actor string) error {
	if !userIDPattern.MatchString(id) {
		return apiError(422, "成员编号无效。")
	}
	statements, err := c.Server.memberDDL(id)
	if err != nil {
		return err
	}
	ctx := c.Context()
	conn, err := c.Server.accounts.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if !c.Server.Demo {
		release, e := acquireDBLock(ctx, conn, c.Server.postgres(), "qsl-provision-"+id)
		if e != nil {
			return e
		}
		defer release()
	}
	var status string
	err = conn.QueryRowContext(ctx, "SELECT status FROM qsl_platform_users WHERE id=? AND database_name IS NULL", id).Scan(&status)
	if err == sql.ErrNoRows {
		return apiError(409, "账号不存在或已开通。")
	}
	if err != nil {
		return err
	}
	if status != "pending" && status != "provisioning" {
		return apiError(409, "该账号状态不允许开通。")
	}
	if status == "pending" {
		if _, err = conn.ExecContext(ctx, "UPDATE qsl_platform_users SET status='provisioning' WHERE id=? AND status='pending'", id); err != nil {
			return err
		}
	}
	for _, stmt := range statements {
		if _, err = conn.ExecContext(ctx, stmt); err != nil {
			return apiCode(503, "PROVISION_PENDING", "成员数据表尚未准备完毕，请检查建表权限后重试开通。")
		}
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := dbTime(time.Now())
	res, err := tx.ExecContext(ctx, "UPDATE qsl_platform_users SET database_name=?,status='active',approved_at=? WHERE id=? AND status='provisioning' AND database_name IS NULL", "member_"+id, now, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return apiError(409, "成员状态已改变，请重新检查。")
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO qsl_platform_audit(actor,action,target,details,created_at) VALUES(?,'approve',?,'{"status":"active"}',?)`, actor, id, now); err != nil {
		return err
	}
	return tx.Commit()
}
