package main

import (
	"database/sql"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// 演示环境只使用进程内数据库，账号与会话复用正式环境的查询和权限校验。
const demoUserID = "01111111111111111111111111111111"
const demoRootVersion = "demo-root-install"

func newDemoServer() *Server {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		panic(err)
	}
	db.SetMaxOpenConns(1)
	mustExec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			panic(err)
		}
	}
	mustExec(`
PRAGMA foreign_keys=ON;
CREATE TABLE qsl_platform_users(id TEXT PRIMARY KEY,username TEXT COLLATE NOCASE UNIQUE,password_hash TEXT,email TEXT,display_name TEXT,status TEXT DEFAULT 'pending',can_invite INT DEFAULT 0,ban_until TEXT,permissions TEXT,database_name TEXT,install_version TEXT,created_at TEXT,approved_at TEXT);
CREATE TABLE qsl_platform_settings(id INT PRIMARY KEY,registration_open INT DEFAULT 0,invites_enabled INT DEFAULT 0,invite_days INT DEFAULT 7,site_url TEXT DEFAULT 'http://127.0.0.1:8091');
CREATE TABLE qsl_platform_audit(id INTEGER PRIMARY KEY,actor TEXT,action TEXT,target TEXT,details TEXT,created_at TEXT);
CREATE TABLE qsl_platform_invites(token_hash TEXT PRIMARY KEY,issuer TEXT,expires_at TEXT,used_by TEXT,revoked INT DEFAULT 0,created_at TEXT,banned INT DEFAULT 0,deleted INT DEFAULT 0);
CREATE TABLE postmark_request_limits(client_hash TEXT PRIMARY KEY,window_start INT,attempts INT DEFAULT 0);
CREATE TABLE qsl_recovery_directory(owner TEXT PRIMARY KEY,email_hash TEXT,install_version TEXT);
CREATE TABLE qsl_password_resets(owner TEXT PRIMARY KEY,install_version TEXT,auth_version TEXT,email_hash TEXT,token_hash TEXT,expires_at INT,failures INT,requested_at INT,window_start INT,requests INT);
CREATE TABLE qsl_recovery_mail(owner TEXT,kind TEXT);
CREATE TABLE postmark_tracking_settings(id INT PRIMARY KEY,provider TEXT,auto_enabled INT,participant_refresh INT,interval_minutes INT,plain_prefixes TEXT,credentials TEXT);
INSERT INTO postmark_tracking_settings VALUES(1,'17track',0,0,360,'7000,7120',NULL);
INSERT INTO qsl_platform_settings(id,registration_open,invites_enabled) VALUES(1,1,1);
`)
	for _, row := range []struct{ id, username, password, name, version string }{
		{"root", "admin", "Local1234!", "站点管理员", demoRootVersion},
		{demoUserID, "demo", "Demo1234!", "演示用户", "demo-member-install"},
	} {
		hash, err := bcrypt.GenerateFromPassword([]byte(row.password), bcrypt.MinCost)
		if err != nil {
			panic(err)
		}
		email := row.username + "@example.invalid"
		prefix := ""
		if row.id != "root" {
			prefix = memberPrefix(row.id)
			mustExec(`INSERT INTO qsl_platform_users(id,username,password_hash,email,display_name,status,database_name,install_version,created_at) VALUES(?,?,?,?,?,'active',?,?,?)`, row.id, row.username, string(hash), email, row.name, "member_"+row.id, row.version, dbTime(time.Now()))
		}
		mustExec(demoAccountTables(prefix))
		mustExec("INSERT INTO "+prefix+"qsl_admin_accounts VALUES(?,?,?,?)", row.version, string(hash), email, row.version)
		if row.id == demoUserID {
			mustExec("INSERT INTO "+prefix+"admin_email_verifications(install_version,verified_email_hash,verified_at) VALUES(?,?,?)", row.version, authDigest(email), dbTime(time.Now()))
			mustExec("INSERT INTO qsl_recovery_directory VALUES(?,?,?)", row.id, authDigest(email), row.version)
		}
	}
	mustExec("CREATE TABLE postmark_preferences(owner TEXT,install_version TEXT,theme TEXT,language TEXT,display_name TEXT,PRIMARY KEY(owner,install_version))")
	return newServer(db, true, "admin", demoRootVersion)
}

func demoAccountTables(prefix string) string {
	return strings.ReplaceAll(`
CREATE TABLE @qsl_admin_accounts(install_version TEXT PRIMARY KEY,password_hash TEXT,email TEXT,auth_version TEXT);
CREATE TABLE @admin_sessions(token_hash TEXT PRIMARY KEY,auth_version TEXT,expires_at TEXT,idle_timeout INTEGER);
CREATE TABLE @admin_session_details(token_hash TEXT PRIMARY KEY REFERENCES @admin_sessions(token_hash) ON DELETE CASCADE,created_at TEXT,last_seen_at TEXT,user_agent TEXT);
CREATE TABLE @admin_login_attempts(client_hash TEXT PRIMARY KEY,failures INTEGER DEFAULT 0,blocked_until INTEGER DEFAULT 0);
CREATE TABLE @admin_security_events(id INTEGER PRIMARY KEY,install_version TEXT,event TEXT,affected_count INTEGER,created_at TEXT);
CREATE TABLE @admin_email_verifications(install_version TEXT PRIMARY KEY,verified_email_hash TEXT,verified_at TEXT,challenge_email_hash TEXT,challenge_auth_version TEXT,challenge_hash TEXT,expires_at INT,failures INT,sent_at INT,window_start INT,sends INT);
CREATE TABLE @qsl_owner_settings(id INTEGER PRIMARY KEY,return_address TEXT);
CREATE TABLE @qsl_appearance_settings(id INTEGER PRIMARY KEY,copyright_text TEXT,icp_number TEXT,police_number TEXT,police_url TEXT);
CREATE TABLE @postmark_settings(id INTEGER PRIMARY KEY,mail_enabled INT,bilingual INT);
CREATE TABLE @postmark_mail_templates(record_kind TEXT,language TEXT,subject TEXT,body TEXT,PRIMARY KEY(record_kind,language));
`, "@", prefix)
}
