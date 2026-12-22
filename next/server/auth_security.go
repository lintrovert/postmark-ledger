package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

type sessionRow struct {
	ID        string `json:"id"`
	Current   bool   `json:"current"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	LastSeen  string `json:"last_seen_at"`
	Agent     string `json:"user_agent"`
	hash      string
}

func (c *RequestContext) sessionRows(tx *sql.Tx) ([]sessionRow, error) {
	rows, err := tx.QueryContext(c.Context(), `SELECT s.token_hash,s.expires_at,COALESCE(d.created_at,''),COALESCE(d.last_seen_at,''),COALESCE(d.user_agent,'')
    FROM `+c.Table("admin_sessions")+` s LEFT JOIN `+c.Table("admin_session_details")+` d ON d.token_hash=s.token_hash
    WHERE s.auth_version=? AND s.expires_at>? ORDER BY (s.token_hash=?) DESC,s.expires_at DESC,s.token_hash LIMIT 101`, c.User.version, dbTime(time.Now()), c.session.hash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]sessionRow, 0)
	for rows.Next() {
		var s sessionRow
		if err = rows.Scan(&s.hash, &s.ExpiresAt, &s.CreatedAt, &s.LastSeen, &s.Agent); err != nil {
			return nil, err
		}
		s.Current = c.session.hash == s.hash
		mac := hmac.New(sha256.New, []byte(c.session.token))
		mac.Write([]byte("qsl-session:" + c.User.version + ":" + s.hash))
		s.ID = hex.EncodeToString(mac.Sum(nil))
		s.CreatedAt, s.ExpiresAt, s.LastSeen = apiTime(s.CreatedAt), apiTime(s.ExpiresAt), apiTime(s.LastSeen)
		result = append(result, s)
	}
	return result, rows.Err()
}

func accountSessions(c *RequestContext) error {
	tx, err := c.Server.accounts.BeginTx(c.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	sessions, err := c.sessionRows(tx)
	if err != nil {
		return err
	}
	if len(sessions) == 0 || !sessions[0].Current {
		return expiredSession
	}
	return c.JSON(200, map[string]any{"sessions": sessions[:min(100, len(sessions))], "has_more": len(sessions) > 100})
}

func validPassword(s string) bool {
	if len(s) > 72 || utf8.RuneCountInString(s) < 8 {
		return false
	}
	classes := make(map[int]bool)
	for _, r := range s {
		switch {
		case unicode.Is(unicode.C, r):
			return false
		case unicode.IsUpper(r):
			classes[1] = true
		case unicode.IsLower(r):
			classes[2] = true
		case unicode.IsDigit(r):
			classes[3] = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			classes[4] = true
		}
	}
	return len(classes) >= 2
}

func (c *RequestContext) invalidateRecovery(tx *sql.Tx, clearEmail bool) error {
	ctx := c.Context()
	query := "UPDATE " + c.Table("admin_email_verifications") + " SET challenge_email_hash=NULL,challenge_auth_version=NULL,challenge_hash=NULL,expires_at=0,failures=0"
	if clearEmail {
		query += ",verified_at=NULL,verified_email_hash=NULL"
		if _, err := tx.ExecContext(ctx, "DELETE FROM qsl_recovery_directory WHERE owner=?", c.User.ID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, query+" WHERE install_version=?", c.User.install); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE qsl_password_resets SET token_hash=NULL,expires_at=0,failures=0 WHERE owner=?", c.User.ID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM qsl_recovery_mail WHERE owner=?", c.User.ID)
	return err
}

func accountSecurity(c *RequestContext) error {
	var in struct {
		Action   string  `json:"action"`
		Current  string  `json:"current_password"`
		Password string  `json:"new_password"`
		Confirm  string  `json:"new_password_confirm"`
		Email    *string `json:"email"`
		Session  string  `json:"session_id"`
	}
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	if in.Current == "" || len(in.Current) > 72 {
		return apiError(422, "请填写当前密码。")
	}
	email := c.User.Email
	switch in.Action {
	case "password":
		if !validPassword(in.Password) {
			return apiError(422, "密码至少 8 位，包含大小写字母、数字、符号中的任意两类，最多 72 字节。")
		}
		if in.Password != in.Confirm {
			return apiError(422, "两次新密码不一致。")
		}
		if in.Password == in.Current {
			return apiError(422, "新密码不能与当前密码相同。")
		}
	case "email":
		if in.Email == nil {
			return apiError(422, "请填写邮箱。")
		}
		email = strings.TrimSpace(*in.Email)
		if email != "" {
			address, err := mail.ParseAddress(email)
			if err != nil || len(email) > 254 || address.Address != email {
				return apiError(422, "邮箱格式不正确。")
			}
		}
	case "revoke_session", "revoke_others":
	default:
		return apiError(422, "不支持的账号操作。")
	}
	var revoked int64
	ctx := c.Context()
	err := c.write(func(tx *sql.Tx) error {
		var hash, previousEmail string
		err := tx.QueryRowContext(ctx, `SELECT a.password_hash,a.email FROM `+c.Table("qsl_admin_accounts")+` a JOIN `+c.Table("admin_sessions")+` s ON a.auth_version=s.auth_version
        WHERE a.install_version=? AND a.auth_version=? AND s.token_hash=? AND s.expires_at>?`+c.Server.lock(), c.User.install, c.User.version, c.session.hash, dbTime(time.Now())).Scan(&hash, &previousEmail)
		if err == sql.ErrNoRows {
			return expiredSession
		}
		if err != nil {
			return err
		}
		if err = c.verifyPassword(tx, authDigest("account-change:"+c.User.install), in.Current, hash, false); err != nil {
			return err
		}
		var res sql.Result
		event := ""
		switch in.Action {
		case "email":
			if email == previousEmail {
				return nil
			}
			if _, err = tx.ExecContext(ctx, "UPDATE "+c.Table("qsl_admin_accounts")+" SET email=? WHERE install_version=?", email, c.User.install); err != nil {
				return err
			}
			if !c.User.Root {
				if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_users SET email=? WHERE id=? AND install_version=?", email, c.User.ID, c.User.install); err != nil {
					return err
				}
			}
			if err = c.invalidateRecovery(tx, true); err != nil {
				return err
			}
			event = "email_changed"
		case "password":
			next, hashErr := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
			if hashErr != nil {
				return hashErr
			}
			if _, err = tx.ExecContext(ctx, "UPDATE "+c.Table("qsl_admin_accounts")+" SET password_hash=?,auth_version=? WHERE install_version=?", string(next), sessionToken(), c.User.install); err != nil {
				return err
			}
			if err = c.invalidateRecovery(tx, false); err != nil {
				return err
			}
			res, err = tx.ExecContext(ctx, "DELETE FROM "+c.Table("admin_sessions")+" WHERE auth_version=?", c.User.version)
			event = "password_changed"
		case "revoke_others":
			res, err = tx.ExecContext(ctx, "DELETE FROM "+c.Table("admin_sessions")+" WHERE auth_version=? AND token_hash<>? AND expires_at>?", c.User.version, c.session.hash, dbTime(time.Now()))
			event = "sessions_revoked"
		case "revoke_session":
			sessions, lookupErr := c.sessionRows(tx)
			if lookupErr != nil {
				return lookupErr
			}
			target := ""
			for _, s := range sessions[:min(len(sessions), 100)] {
				if !s.Current && s.ID == in.Session {
					target = s.hash
					break
				}
			}
			if target == "" {
				return apiError(422, "会话无效或为当前会话，请刷新后重试。")
			}
			res, err = tx.ExecContext(ctx, "DELETE FROM "+c.Table("admin_sessions")+" WHERE auth_version=? AND token_hash=? AND expires_at>?", c.User.version, target, dbTime(time.Now()))
			event = "session_revoked"
		}
		if err != nil {
			return err
		}
		if res != nil {
			revoked, err = res.RowsAffected()
			if err != nil {
				return err
			}
		}
		return c.securityEvent(tx, event, revoked)
	})
	if err != nil {
		return err
	}
	if in.Action == "password" {
		c.setCookie("", -1)
	}
	return c.JSON(200, map[string]any{"email": email, "reauthenticate": in.Action == "password", "revoked_sessions": revoked})
}

func securityEvents(c *RequestContext) error {
	before, err := beforeID(c)
	if err != nil {
		return err
	}
	query := "SELECT id,event,affected_count,created_at FROM " + c.Table("admin_security_events") + " WHERE install_version=?"
	args := []any{c.User.install}
	if before > 0 {
		query += " AND id<?"
		args = append(args, before)
	}
	rows, err := c.Server.accounts.QueryContext(c.Context(), query+" ORDER BY id DESC LIMIT 51", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	events := make([]map[string]any, 0)
	var cursor any
	for rows.Next() {
		if len(events) == 50 {
			cursor = events[49]["id"]
			break
		}
		var id, event, created string
		var affected int
		if err = rows.Scan(&id, &event, &affected, &created); err != nil {
			return err
		}
		events = append(events, map[string]any{"id": id, "event": event, "affected_count": affected, "created_at": apiTime(created)})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"events": events, "next_cursor": cursor})
}
