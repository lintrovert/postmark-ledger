package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecoverAfterRestart(t *testing.T) {
	t.Setenv("POSTMARK_AI_MASTER_KEY", "")
	t.Setenv("POSTMARK_DB_DIR", filepath.Join(t.TempDir(), "protected"))
	src, target := isolatedMariaTarget(t)
	ctx := context.Background()
	version := strings.Repeat("c", 64)
	addr := "member@example.invalid"
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, e := src.Exec(q, args...); check(e) }
	exec("INSERT INTO qsl_admin_accounts(install_version,password_hash,auth_version,email) VALUES(?,?,?,?)", version, "not-used", version, addr)
	exec("INSERT INTO admin_email_verifications(install_version,verified_email_hash,verified_at) VALUES(?,?,?)", version, authDigest(addr), dbTime(time.Now()))
	s := newMySQLServer(src, "owner", version)
	c := s.backgroundContext(ctx)
	c.User.Email = addr
	c.User.version = version
	link := "https://example.invalid/password-reset#token=synthetic"
	queue := func() {
		now := time.Now().Unix()
		code := sessionToken()
		check(c.write(func(tx *sql.Tx) error {
			if e := c.upsert(tx, "qsl_password_resets", "owner", "install_version,auth_version,email_hash,token_hash,expires_at,failures,requested_at,window_start,requests", "root", version, version, authDigest(addr), authDigest(code), now+900, 0, now, now, 1); e != nil {
				return e
			}
			return c.queueRecovery(tx, code, link, now)
		}))
	}
	queue()
	var raw string
	check(src.QueryRow("SELECT envelope FROM qsl_recovery_mail").Scan(&raw))
	if strings.Contains(raw, link) || strings.Contains(raw, "synthetic") {
		t.Fatal("恢复凭据未加密")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("POSTMARK_DB_DIR"), "database.key")); err != nil {
		t.Fatal(err)
	}
	attempts := 0
	s.sender = func(context.Context, string, string, string) error { attempts++; return errors.New("临时不可用") }
	check(s.recoveryCycle(ctx))
	check(s.recoveryCycle(ctx))
	if attempts != 1 {
		t.Fatal("缺少退避")
	}
	exec("UPDATE qsl_recovery_mail SET next_attempt=0")
	db, e := target.open()
	check(e)
	next := newMySQLServer(db, "owner", version)
	defer next.Close()
	next.sender = func(_ context.Context, to, subject, body string) error {
		if to != addr || !strings.Contains(body, link) {
			t.Error("重试收件地址或内容异常")
		}
		attempts++
		return nil
	}
	check(next.recoveryCycle(ctx))
	check(s.recoveryCycle(ctx))
	if attempts != 2 {
		t.Fatal("重启后未恢复或已重复投递", attempts)
	}
	queue()
	exec("UPDATE qsl_password_resets SET token_hash=NULL")
	check(next.recoveryCycle(ctx))
	if attempts != 2 {
		t.Fatal("已撤销请求不应重发")
	}
	queue()
	next.sender = func(context.Context, string, string, string) error { attempts++; return uncertainSMTP }
	check(next.recoveryCycle(ctx))
	check(next.recoveryCycle(ctx))
	if attempts != 3 {
		t.Fatal("不确定结果不得自动重试")
	}
	queue()
	exec("UPDATE qsl_recovery_mail SET expires_at=0")
	check(next.recoveryCycle(ctx))
	if attempts != 3 {
		t.Fatal("已过期请求不应重发")
	}
	check(s.Close())
}
