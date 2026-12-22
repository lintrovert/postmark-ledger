package main

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

//go:embed settings.sql
var preferencesDDL string

type installOptions struct {
	username, version, password, email, origin string
}

func initializeFromEnvironment() error {
	dsn := os.Getenv("POSTMARK_MYSQL_DSN")
	if dsn == "" {
		return errors.New("安装必须通过 POSTMARK_MYSQL_DSN 指定专用空库")
	}
	host, err := configuredSiteHost()
	if err != nil {
		return err
	}
	cfg := installOptions{
		username: os.Getenv("POSTMARK_ROOT_USERNAME"), version: os.Getenv("POSTMARK_ROOT_VERSION"),
		password: os.Getenv("POSTMARK_ROOT_PASSWORD"), email: os.Getenv("POSTMARK_ROOT_EMAIL"),
		origin: "http://127.0.0.1:8091",
	}
	if host != "" {
		cfg.origin = "https://" + host
	}
	db, err := configuredDatabase(dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	return initializeDatabase(db, cfg)
}

var installFailure = errors.New("未能安装，请核对数据库、建表权限及脚本。若已产生部分表，请改用新的专用空库")
var installNotEmpty = errors.New("安装已停止，仅允许在专用空库中安装")

// DDL 不能依赖事务回滚。持有连接级命名锁完成空库检查，独立建表且绝不清理已有对象。
func initializeDatabase(db *sql.DB, cfg installOptions) error {
	if !usernameRE.MatchString(cfg.username) || strings.EqualFold(cfg.username, "demo") {
		return errors.New("POSTMARK_ROOT_USERNAME 无效")
	}
	if !inviteHashRE.MatchString(cfg.version) {
		return errors.New("POSTMARK_ROOT_VERSION 应为 64 位小写十六进制安装版本")
	}
	if !validPassword(cfg.password) {
		return errors.New("POSTMARK_ROOT_PASSWORD 至少 8 位，须包含两类字符，最多 72 字节")
	}
	if cfg.email != "" && !bareMailbox(cfg.email) {
		return errors.New("POSTMARK_ROOT_EMAIL 邮箱格式无效")
	}
	if len(cfg.origin) > 255 {
		return errors.New("站点域名过长")
	}
	statements, err := projectSchema("")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return installFailure
	}
	defer conn.Close()
	var name string
	if err = conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&name); err != nil || name == "" {
		return installFailure
	}
	if slices.Contains([]string{"mysql", "sys", "information_schema", "performance_schema", "phpmyadmin"}, strings.ToLower(name)) || strings.HasPrefix(strings.ToLower(name), "postmark_u_") {
		return installNotEmpty
	}
	key := "postmark-init-" + authDigest(name)[:32]
	var held int
	if err = conn.QueryRowContext(ctx, "SELECT GET_LOCK(?,5)", key).Scan(&held); err != nil || held != 1 {
		return installFailure
	}
	defer func() {
		release, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		_, _ = conn.ExecContext(release, "SELECT RELEASE_LOCK(?)", key)
	}()
	var objects int
	if err = conn.QueryRowContext(ctx, `SELECT
        (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE())+
        (SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE())+
        (SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=DATABASE())`).Scan(&objects); err != nil {
		return installFailure
	}
	if objects != 0 {
		return installNotEmpty
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(cfg.password), bcrypt.DefaultCost)
	if err != nil {
		return installFailure
	}
	for _, statement := range append(statements, preferencesDDL) {
		statement = strings.Replace(statement, "CREATE TABLE IF NOT EXISTS ", "CREATE TABLE ", 1)
		statement = strings.Replace(statement, "INSERT IGNORE INTO ", "INSERT INTO ", 1)
		if _, err = conn.ExecContext(ctx, statement); err != nil {
			return installFailure
		}
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return installFailure
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO qsl_admin_accounts(install_version,password_hash,email,auth_version) VALUES(?,?,?,?)", cfg.version, string(hashed), cfg.email, sessionToken()); err != nil {
		return installFailure
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO qsl_platform_settings(id,registration_open,invites_enabled,site_url) VALUES(1,0,0,?)", cfg.origin); err != nil {
		return installFailure
	}
	if err = tx.Commit(); err != nil {
		return installFailure
	}
	return nil
}
