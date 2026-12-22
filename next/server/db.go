package main

import (
	"context"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

var userIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var tablePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// 与 PHP member_table_prefix 一致，保留用户编号全部 128 位。
func memberPrefix(id string) string {
	if !userIDPattern.MatchString(id) {
		panic("无效的账号编号")
	}
	raw, _ := hex.DecodeString(id)
	return "u_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)) + "_"
}

func (u User) validStorage() bool {
	if u.Root {
		return u.ID == "root" && u.storage == ""
	}
	return userIDPattern.MatchString(u.ID) && (u.storage == "member_"+u.ID || u.storage == "postmark_u_"+u.ID)
}

func (u User) table(name string) string {
	if !u.validStorage() || !tablePattern.MatchString(name) {
		panic("账号数据表无效")
	}
	if u.Root {
		return quoteTable(name)
	}
	if u.storage == "member_"+u.ID {
		return quoteTable(memberPrefix(u.ID) + name)
	}
	return quoteTable(u.storage) + "." + quoteTable(name)
}

func quoteTable(name string) string {
	if !tablePattern.MatchString(name) {
		panic("数据表名无效")
	}
	return "`" + name + "`"
}

func (c *RequestContext) Table(name string) string       { return c.User.table(name) }
func (c *RequestContext) SharedTable(name string) string { return quoteTable(name) }

func newMySQLServer(db *sql.DB, rootUsername, rootVersion string) *Server {
	return newServer(db, false, rootUsername, rootVersion)
}

func configuredDatabase(dsn string) (*sql.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.DBName == "" || strings.HasPrefix(cfg.DBName, "postmark_u_") || cfg.MultiStatements || cfg.AllowAllFiles {
		return nil, errors.New("MySQL 连接参数无效，请指定平台库并关闭多语句和本地文件导入")
	}
	cfg.ParseTime = false
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 20 * time.Second
	cfg.WriteTimeout = 20 * time.Second
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, errors.New("MySQL 参数无效")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(3 * time.Minute)
	return db, nil
}

func openMySQL() (*Server, error) {
	username, version := os.Getenv("POSTMARK_ROOT_USERNAME"), os.Getenv("POSTMARK_ROOT_VERSION")
	dsn := os.Getenv("POSTMARK_MYSQL_DSN")
	if username == "" || version == "" || len(version) > 64 || dsn == "" {
		return nil, errors.New("请指定 -demo，或配置 POSTMARK_MYSQL_DSN、POSTMARK_ROOT_USERNAME、POSTMARK_ROOT_VERSION")
	}
	siteHost, err := configuredSiteHost()
	if err != nil {
		return nil, err
	}
	db, err := configuredDatabase(dsn)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	var count int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM qsl_admin_accounts WHERE install_version=?", version).Scan(&count); err != nil || count != 1 {
		db.Close()
		return nil, errors.New("无法确认 MySQL 平台库的管理员安装版本，请检查数据库和账号配置")
	}
	sender, err := configuredSender()
	if err != nil {
		db.Close()
		return nil, err
	}
	s := newMySQLServer(db, username, version)
	s.siteHost = siteHost
	s.sender = sender
	return s, nil
}

func (s *Server) lock() string {
	if s.Demo {
		return ""
	}
	return " FOR UPDATE"
}

func (s *Server) insertIgnore() string {
	if s.Demo {
		return "INSERT OR IGNORE INTO "
	}
	return "INSERT IGNORE INTO "
}

func dbTime(t time.Time) string { return t.UTC().Format(time.DateTime) }
func apiTime(s string) string {
	if s == "" {
		return ""
	}
	return strings.Replace(s, " ", "T", 1) + "Z"
}
