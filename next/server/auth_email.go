package main

import (
	"crypto/subtle"
	"database/sql"
	"strings"
	"time"
)

type emailStatus struct {
	Email      string `json:"email"`
	Verified   bool   `json:"verified"`
	VerifiedAt string `json:"verified_at"`
	Pending    bool   `json:"pending"`
	CanSend    bool   `json:"can_send"`
	Reason     string `json:"reason"`
	Simulated  bool   `json:"simulated"`
	DemoToken  string `json:"demo_token,omitempty"`
	challenge  string
}

func (c *RequestContext) emailStatus(tx *sql.Tx) (emailStatus, error) {
	status := emailStatus{Email: c.User.Email, Simulated: c.Server.Demo}
	var verifiedHash, verifiedAt, emailHash, version string
	var expires int64
	query := "SELECT COALESCE(verified_email_hash,''),COALESCE(verified_at,''),COALESCE(challenge_hash,''),COALESCE(challenge_email_hash,''),COALESCE(challenge_auth_version,''),COALESCE(expires_at,0) FROM " + c.Table("admin_email_verifications") + " WHERE install_version=?"
	var row *sql.Row
	if tx == nil {
		row = c.Server.accounts.QueryRowContext(c.Context(), query, c.User.install)
	} else {
		row = tx.QueryRowContext(c.Context(), query+c.Server.lock(), c.User.install)
	}
	err := row.Scan(&verifiedHash, &verifiedAt, &status.challenge, &emailHash, &version, &expires)
	if err != nil && err != sql.ErrNoRows {
		return status, err
	}
	status.Verified = status.Email != "" && verifiedHash == authDigest(status.Email) && verifiedAt != ""
	if status.Verified {
		status.VerifiedAt = apiTime(verifiedAt)
	}
	status.Pending = status.Email != "" && expires > time.Now().Unix() && version == c.User.version && emailHash == authDigest(status.Email) && status.challenge != ""
	switch {
	case status.Verified:
		status.Reason = "邮箱已验证。"
	case status.Email == "":
		status.Reason = "请先保存邮箱。"
	case c.Server.Demo:
		status.Reason = "仅在本机模拟验证，不发送邮件。"
		status.CanSend = true
	case c.Server.sender != nil:
		status.CanSend = true
	default:
		status.Reason = "独立版暂未启用邮件发送。"
	}
	return status, nil
}

func emailVerification(c *RequestContext) error {
	if c.R.Method == "GET" {
		status, err := c.emailStatus(nil)
		if err != nil {
			return err
		}
		return c.JSON(200, status)
	}
	var input struct {
		Action string `json:"action"`
		Token  string `json:"token"`
	}
	if err := c.DecodeStrict(&input); err != nil {
		return err
	}
	var token string
	err := c.write(func(tx *sql.Tx) error {
		// 发起或确认时重新核对当前账号，防止邮箱、密码变更后旧凭证仍生效。
		var email string
		err := tx.QueryRowContext(c.Context(), "SELECT email FROM "+c.Table("qsl_admin_accounts")+" WHERE install_version=? AND auth_version=?"+c.Server.lock(), c.User.install, c.User.version).Scan(&email)
		if err == sql.ErrNoRows {
			return expiredSession
		}
		if err != nil {
			return err
		}
		if email != c.User.Email {
			return apiError(409, "邮箱已变更，请刷新后重试。")
		}
		status, err := c.emailStatus(tx)
		if err != nil {
			return err
		}
		table := c.Table("admin_email_verifications")
		switch input.Action {
		case "send":
			if !c.Server.Demo && c.Server.sender == nil {
				return apiCode(503, "MAIL_UNAVAILABLE", "独立版暂未启用邮件发送。")
			}
			if !status.CanSend {
				return apiError(422, status.Reason)
			}
			token = sessionToken()
			now := time.Now().Unix()
			var last, window int64
			var sends int
			err = tx.QueryRowContext(c.Context(), "SELECT COALESCE(sent_at,0),COALESCE(window_start,0),COALESCE(sends,0) FROM "+table+" WHERE install_version=?", c.User.install).Scan(&last, &window, &sends)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if window+3600 <= now {
				window, sends = now, 0
			}
			if !c.Server.Demo && (last+60 > now || sends >= 5) {
				return apiError(429, "验证邮件发送过于频繁，请稍后再试。")
			}
			if err = c.upsert(tx, table, "install_version", "challenge_email_hash,challenge_auth_version,challenge_hash,expires_at,failures,sent_at,window_start,sends", c.User.install, authDigest(email), c.User.version, authDigest(token), now+600, 0, now, window, sends+1); err != nil {
				return err
			}
			return c.securityEvent(tx, "email_verification_requested", 0)
		case "confirm":
			if !status.Pending || len(input.Token) != 64 || subtle.ConstantTimeCompare([]byte(status.challenge), []byte(authDigest(input.Token))) != 1 {
				return apiError(422, "验证链接无效、已过期或已使用。")
			}
			if _, err = tx.ExecContext(c.Context(), "UPDATE "+table+" SET verified_email_hash=?,verified_at=?,challenge_hash=NULL,challenge_email_hash=NULL,challenge_auth_version=NULL,expires_at=0,failures=0 WHERE install_version=?", authDigest(email), dbTime(time.Now()), c.User.install); err != nil {
				return err
			}
			if err = c.upsert(tx, "qsl_recovery_directory", "owner", "email_hash,install_version", c.User.ID, authDigest(strings.ToLower(email)), c.User.install); err != nil {
				return err
			}
			return c.securityEvent(tx, "email_verified", 0)
		default:
			return apiError(422, "不支持的邮箱验证操作。")
		}
	})
	if err != nil {
		return err
	}
	if !c.Server.Demo && token != "" {
		if err := c.Server.sender(c.Context(), c.User.Email, siteName()+" · 验证邮箱", "请在个人设置的邮箱验证页粘贴以下验证码，10 分钟内有效。\n\n"+token+"\n\n如非本人操作，请忽略此邮件。"); err != nil {
			_, _ = c.Server.accounts.Exec("UPDATE "+c.Table("admin_email_verifications")+" SET challenge_hash=NULL,expires_at=0 WHERE install_version=? AND challenge_hash=?", c.User.install, authDigest(token))
			return apiError(502, "验证邮件发送失败，请检查站点邮件配置。")
		}
	}
	status, err := c.emailStatus(nil)
	if err != nil {
		return err
	}
	if c.Server.Demo {
		status.DemoToken = token
	}
	return c.JSON(200, status)
}
