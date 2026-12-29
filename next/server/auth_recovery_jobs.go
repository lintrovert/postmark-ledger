package main

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"
)

var uncertainSMTP = errors.New("邮件已提交但未收到确定回执")

type recoveryTask struct {
	Owner, Install, Auth, EmailHash, TokenHash, Envelope, Email string
	Expires, Attempts                                           int64
}

func (j recoveryTask) scope() []byte {
	return []byte(strings.Join([]string{"postmark-recovery-v1", j.Owner, j.Install, j.Auth, j.EmailHash, j.TokenHash}, "\x00"))
}
func (s *Server) queueKey() (cipher.AEAD, error) {
	a, err := agentMaster()
	if err != nil || a != nil {
		return a, err
	}
	v := s.data.vault
	if v.dir == "" {
		v = environmentVault("")
	}
	if err = v.check(true); err != nil {
		return nil, err
	}
	return v.aead(true)
}
func (c *RequestContext) queueRecovery(tx *sql.Tx, code, link string, now int64) error {
	key, err := c.Server.queueKey()
	if err != nil {
		return apiError(503, "邮件队列加密不可用，请核对站点配置。")
	}
	u := c.User
	j := recoveryTask{Owner: u.ID, Install: u.install, Auth: u.version, EmailHash: authDigest(u.Email), TokenHash: authDigest(code)}
	envelope := "pm1." + base64.StdEncoding.EncodeToString(key.Seal(nil, nil, []byte(link), j.scope()))
	return c.upsert(tx, "qsl_recovery_mail", "owner,kind", "install_version,auth_version,email_hash,token_hash,envelope,expires_at,next_attempt,attempts", j.Owner, "reset", j.Install, j.Auth, j.EmailHash, j.TokenHash, envelope, now+900, now, 0)
}

// 请求结束后立即尝试一次。若重启时仍在等待，后台定时取出未过期记录。
func (s *Server) startRecovery(owner string) {
	s.data.mail.Add(1)
	go func() {
		defer s.data.mail.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = s.recoverNext(ctx, owner)
	}()
}

func (s *Server) recoverNext(ctx context.Context, owner string) error {
	if s.Demo || s.sender == nil {
		return nil
	}
	c := s.backgroundContext(ctx)
	now := time.Now().Unix()
	var task recoveryTask
	var link string
	err := c.write(func(tx *sql.Tx) error {
		q := `SELECT owner,install_version,auth_version,email_hash,token_hash,envelope,expires_at,attempts FROM qsl_recovery_mail WHERE kind='reset' AND envelope LIKE 'pm1.%' AND next_attempt<=?`
		args := []any{now}
		if owner != "" {
			q += " AND owner=?"
			args = append(args, owner)
		}
		j := &task
		err := tx.QueryRowContext(ctx, q+" ORDER BY next_attempt LIMIT 1"+s.lock(), args...).Scan(&j.Owner, &j.Install, &j.Auth, &j.EmailHash, &j.TokenHash, &j.Envelope, &j.Expires, &j.Attempts)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		discard := func() error {
			_, e := tx.ExecContext(ctx, "DELETE FROM qsl_recovery_mail WHERE owner=? AND kind='reset' AND token_hash=?", j.Owner, j.TokenHash)
			return e
		}
		if j.Expires <= now || j.Attempts >= 4 {
			return discard()
		}
		u, err := c.loadUser(tx, j.Owner, false)
		if err != nil {
			var issue *httpError
			if errors.As(err, &issue) {
				return discard()
			}
			return err
		}
		if u.Demo || u.install != j.Install {
			return discard()
		}
		err = tx.QueryRowContext(ctx, "SELECT a.email FROM "+u.table("qsl_admin_accounts")+" a JOIN "+u.table("admin_email_verifications")+" v ON v.install_version=a.install_version JOIN qsl_password_resets r ON r.owner=? AND r.install_version=a.install_version AND r.auth_version=a.auth_version WHERE a.install_version=? AND a.auth_version=? AND v.verified_email_hash=? AND r.token_hash=? AND r.email_hash=? AND r.expires_at>?", j.Owner, j.Install, j.Auth, j.EmailHash, j.TokenHash, j.EmailHash, now).Scan(&j.Email)
		if err == sql.ErrNoRows || err == nil && authDigest(j.Email) != j.EmailHash {
			return discard()
		}
		if err != nil {
			return err
		}
		a, err := s.queueKey()
		if err != nil {
			return err
		}
		enc, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(j.Envelope, "pm1."))
		if err != nil {
			return discard()
		}
		plain, err := a.Open(nil, nil, enc, j.scope())
		if err != nil {
			return discard()
		}
		link = string(plain)
		// 正在投递时若进程异常退出，提交结果未知，不反复发送同一链接。
		_, err = tx.ExecContext(ctx, `UPDATE qsl_recovery_mail SET attempts=attempts+1,next_attempt=expires_at WHERE owner=? AND kind='reset' AND token_hash=?`, j.Owner, j.TokenHash)
		return err
	})
	if err != nil || link == "" {
		return err
	}
	delivery, stop := context.WithTimeout(ctx, 17*time.Second)
	err = s.sender(delivery, task.Email, siteName()+" · 找回密码", "请在申请后 15 分钟内打开以下链接设置新密码。链接仅可使用一次。\n\n"+link+"\n\n如非本人操作，请忽略此邮件。")
	stop()
	post, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer cancel()
	if err != nil && !errors.Is(err, uncertainSMTP) && task.Attempts < 3 {
		next := time.Now().Unix() + int64(30<<task.Attempts)
		_, err = s.accounts.ExecContext(post, "UPDATE qsl_recovery_mail SET next_attempt=? WHERE owner=? AND kind='reset' AND token_hash=?", min(next, task.Expires), task.Owner, task.TokenHash)
		return err
	}
	_, err = s.accounts.ExecContext(post, "DELETE FROM qsl_recovery_mail WHERE owner=? AND kind='reset' AND token_hash=?", task.Owner, task.TokenHash)
	return err
}
func (s *Server) recoveryCycle(ctx context.Context) error { return s.recoverNext(ctx, "") }
