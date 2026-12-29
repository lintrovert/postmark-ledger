package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

var resetCodePattern = regexp.MustCompile(`^[A-F0-9]{32}$`)
var resetInvalid = apiError(422, "重置链接无效、已过期或已使用，请重新申请。")

type resetInput struct {
	Action     string `json:"action"`
	Identifier string `json:"identifier"`
	Token      string `json:"token"`
	Password   string `json:"new_password"`
	Confirm    string `json:"new_password_confirm"`
}

func passwordReset(c *RequestContext) error {
	var in resetInput
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	in.Identifier = strings.TrimSpace(in.Identifier)
	if in.Identifier == "" || len(in.Identifier) > 254 || strings.IndexFunc(in.Identifier, unicode.IsControl) >= 0 {
		return apiError(422, "请填写账号或已验证邮箱。")
	}
	request := in.Action == "request"
	var resetOrigin string
	if request {
		if !c.Server.Demo && c.Server.sender == nil {
			return apiCode(503, "MAIL_UNAVAILABLE", "本站暂未启用重置邮件，请联系管理员。")
		}
		if !c.Server.Demo {
			var err error
			resetOrigin, err = c.recoveryOrigin()
			if err != nil {
				return err
			}
		}
	} else if in.Action == "confirm" {
		in.Token = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(in.Token), "-", ""))
		if !resetCodePattern.MatchString(in.Token) {
			return resetInvalid
		}
		if !validPassword(in.Password) || in.Password != in.Confirm {
			return apiError(422, "新密码不符合要求或两次输入不一致。")
		}
	} else {
		return apiError(422, "不支持的密码找回操作。")
	}
	if err := c.publicLimit("password-reset"); err != nil {
		return err
	}
	response := map[string]any{"message": "若账号或邮箱符合找回条件，重置链接将发送至已验证邮箱。"}
	if c.Server.Demo {
		response["message"] = "请使用演示账号 demo 或已验证邮箱。"
	}
	var code string
	var success bool
	ctx := c.Context()
	err := c.write(func(tx *sql.Tx) error {
		u, err := c.loginTarget(tx, in.Identifier)
		if err != nil {
			if _, ok := err.(*httpError); ok {
				return nil
			}
			return err
		}
		if u.Demo {
			return nil
		}
		var hash string
		err = tx.QueryRowContext(ctx, "SELECT email,password_hash,auth_version FROM "+u.table("qsl_admin_accounts")+" WHERE install_version=?"+c.Server.lock(), u.install).Scan(&u.Email, &hash, &u.version)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.Contains(in.Identifier, "@") && !strings.EqualFold(in.Identifier, u.Email) {
			return nil
		}
		c.User = u
		verification, err := c.emailStatus(tx)
		if err != nil {
			return err
		}
		if !verification.Verified {
			return nil
		}
		var install, version, emailHash, tokenHash string
		var expires, requested, window int64
		var failures, count int
		err = tx.QueryRowContext(ctx, `SELECT install_version,auth_version,email_hash,COALESCE(token_hash,''),expires_at,failures,requested_at,window_start,requests FROM qsl_password_resets WHERE owner=?`+c.Server.lock(), u.ID).Scan(&install, &version, &emailHash, &tokenHash, &expires, &failures, &requested, &window, &count)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		now := time.Now().Unix()
		if request {
			if window+3600 <= now {
				window, count = now, 0
			}
			if count >= 5 || requested+60 > now {
				return nil
			}
			code = strings.ToUpper(sessionToken()[:32])
			if err = c.upsert(tx, "qsl_password_resets", "owner", "install_version,auth_version,email_hash,token_hash,expires_at,failures,requested_at,window_start,requests", u.ID, u.install, u.version, authDigest(u.Email), authDigest(code), now+900, 0, now, window, count+1); err != nil {
				return err
			}
			return c.securityEvent(tx, "password_reset_requested", 0)
		}
		if tokenHash == "" || expires <= now || install != u.install || version != u.version || emailHash != authDigest(u.Email) {
			return nil
		}
		if subtle.ConstantTimeCompare([]byte(tokenHash), []byte(authDigest(in.Token))) != 1 {
			if failures >= 4 {
				if _, err = tx.ExecContext(ctx, "DELETE FROM qsl_recovery_mail WHERE owner=? AND kind='reset'", u.ID); err != nil {
					return err
				}
				_, err = tx.ExecContext(ctx, "UPDATE qsl_password_resets SET token_hash=NULL,failures=5 WHERE owner=?", u.ID)
			} else {
				_, err = tx.ExecContext(ctx, "UPDATE qsl_password_resets SET failures=failures+1 WHERE owner=?", u.ID)
			}
			return err
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) == nil {
			return apiError(422, "新密码不能与原密码相同。")
		}
		next, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE "+u.table("qsl_admin_accounts")+" SET password_hash=?,auth_version=? WHERE install_version=?", string(next), sessionToken(), u.install); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM "+u.table("admin_sessions")+" WHERE auth_version=?", u.version); err != nil {
			return err
		}
		ip, _, _ := net.SplitHostPort(c.R.RemoteAddr)
		if _, err = tx.ExecContext(ctx, "DELETE FROM "+u.table("admin_login_attempts")+" WHERE client_hash IN (?,?)", authDigest(ip+u.install), authDigest("account-change:"+u.install)); err != nil {
			return err
		}
		if err = c.invalidateRecovery(tx, false); err != nil {
			return err
		}
		success = true
		return c.securityEvent(tx, "password_reset_completed", 0)
	})
	if err != nil {
		return err
	}
	if request {
		if code != "" {
			if c.Server.Demo {
				response["demo_token"], response["simulated"] = code, true
			} else {
				// 公开接口对有效与无效账号均返回同一提示，避免通过 SMTP 时延暴露账号。
				link := resetOrigin + "/password-reset#" + url.Values{"token": {code}, "account": {c.User.Username}}.Encode()
				c.Server.data.mail.Add(1)
				go func(s *Server, user User, secret string) { defer s.data.mail.Done(); s.sendReset(user, secret, link) }(c.Server, c.User, code)
			}
		}
		return c.JSON(200, response)
	}
	if !success {
		return resetInvalid
	}
	return c.JSON(200, map[string]any{"reauthenticate": true, "message": "密码已重置，旧会话已退出，请使用新密码登录。"})
}

func (s *Server) sendReset(u User, code, link string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s.sender(ctx, u.Email, siteName()+" · 找回密码", "请在 15 分钟内打开以下链接设置新密码。链接仅可使用一次。\n\n"+link+"\n\n如非本人操作，请忽略此邮件。"); err != nil {
		_, _ = s.accounts.Exec("UPDATE qsl_password_resets SET token_hash=NULL,expires_at=0 WHERE owner=? AND token_hash=?", u.ID, authDigest(code))
	}
}
