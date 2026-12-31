package main

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestCoreMySQL(t *testing.T) {
	t.Setenv("POSTMARK_17TRACK_KEY", "")
	db := isolatedLettersMySQL(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("SamplePass123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	phpHash := strings.Replace(string(hash), "$2a$", "$2y$", 1)
	rootVersion := strings.Repeat("9", 64)
	exec("INSERT INTO qsl_admin_accounts(install_version,password_hash,email,auth_version) VALUES(?,?,?,?)", rootVersion, phpHash, "admin@example.invalid", rootVersion)
	s := newMySQLServer(db, "admin", rootVersion)
	t.Cleanup(func() { s.Close() })
	admin := coreLogin(t, s, "admin", "SamplePass123!")
	t.Setenv("POSTMARK_AI_MASTER_KEY", "eGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGhoaGg=")
	t.Setenv("POSTMARK_AI_ENABLED", "0")
	t.Setenv("POSTMARK_SEARCH_PROVIDER", "off")
	room := strings.Repeat("7", 32)
	agentCall(t, s, admin, "POST", "/api/agent", map[string]any{"message": "我要一张合成样例明信片", "conversation": room}, 200)
	agentCall(t, s, admin, "GET", "/api/agent/history", nil, 200)
	var saved []byte
	if err := db.QueryRow("SELECT payload FROM postmark_agent_history WHERE conversation=?", room).Scan(&saved); err != nil || len(saved) == 0 || strings.Contains(string(saved), "合成样例") {
		t.Fatal("历史对话加密保存失败")
	}
	if !strings.Contains(agentCall(t, s, admin, "GET", "/api/agent/history?conversation="+room, nil, 200).Body.String(), "合成样例") {
		t.Fatal("历史对话无法恢复")
	}
	agentCall(t, s, admin, "DELETE", "/api/agent/history?conversation="+room, nil, 200)
	checkAutoGuide(t, s, admin)
	coreRequest(t, s, admin, "POST", "/api/email-verification", `{"action":"send"}`, 503)
	coreRequest(t, s, admin, "PUT", "/api/tracking-settings", `{"provider":"17track","interval_minutes":60}`, 422)
	if admin.Name != "postmark_browser_session" {
		t.Fatal("未兼容旧版会话名称")
	}
	profile, _ := coreRequest(t, s, admin, "GET", "/api/account", "", 200)
	if profile["preferences_writable"] != false {
		t.Fatal("缺少偏好表时未正确提示")
	}
	coreRequest(t, s, admin, "PUT", "/api/account", `{"theme":"dark"}`, 503)
	schema, err := os.ReadFile("settings.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(schema))
	t.Setenv("POSTMARK_SCHEMA_DIR", "../../database")
	coreMemberLifecycle(t, s, admin)
	coreRequest(t, s, admin, "PUT", "/api/account", `{"return_address":"管理员模拟地址","theme":"dark"}`, 200)
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"https://example.invalid","copyright_text":"演示平台"}`, 200)
	checkUpdateControls(t, s, admin, "SamplePass123!")
	var members []User
	var tokens []*http.Cookie
	for _, row := range []struct{ name, idChar, storage string }{
		{"member", "a", "member_"},
		{"member_old", "b", "postmark_u_"},
		{"demo", "c", "member_"},
	} {
		id := strings.Repeat(row.idChar, 32)
		u := User{ID: id, Username: row.name, storage: row.storage + id, install: strings.Repeat(row.idChar, 64)}
		if row.storage == "postmark_u_" {
			exec("CREATE DATABASE " + quoteTable(u.storage) + " CHARACTER SET utf8mb4")
		}
		for _, table := range []string{"admin_sessions", "admin_session_details", "admin_login_attempts", "admin_security_events", "qsl_admin_accounts", "qsl_owner_settings", "admin_email_verifications", "postmark_mail_templates", "postmark_settings"} {
			exec("CREATE TABLE " + u.table(table) + " LIKE " + quoteTable(table))
		}
		email := row.name + "@example.invalid"
		exec(`INSERT INTO qsl_platform_users(id,username,password_hash,email,display_name,status,database_name,install_version,created_at)
        VALUES(?,?,?,?,?,'active',?,?,UTC_TIMESTAMP())`, u.ID, u.Username, phpHash, email, u.Username, u.storage, u.install)
		exec("INSERT INTO qsl_recovery_directory(owner,email_hash,install_version) VALUES(?,?,?)", u.ID, authDigest(email), u.install)
		token := coreLogin(t, s, email, "SamplePass123!")
		if row.name == "demo" {
			coreRequest(t, s, token, "GET", "/api/settings", "", 200)
			coreRequest(t, s, token, "PUT", "/api/settings", `{"return_address":"尝试写入"}`, 403)
			coreRequest(t, s, token, "GET", "/api/account", "", 403)
			continue
		}
		members = append(members, u)
		tokens = append(tokens, token)
		coreRequest(t, s, token, "PUT", "/api/account", `{"return_address":"`+row.name+`","display_name":"示例","theme":"light"}`, 200)
		coreRequest(t, s, token, "PUT", "/api/letter-mail-settings?kind=pool_return", `{"body_zh":"{participant} 的模拟模板"}`, 200)
		coreRequest(t, s, token, "GET", "/api/account-sessions", "", 200)
	}
	for i, token := range tokens {
		data, _ := coreRequest(t, s, token, "GET", "/api/account", "", 200)
		if data["return_address"] != members[i].Username || data["theme"] != "light" {
			t.Fatal("不同成员之间的地址或偏好未隔离")
		}
	}
	member := members[0]
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"permissions","id":"`+member.ID+`","permissions":{"address":false}}`, 200)
	coreRequest(t, s, tokens[0], "GET", "/api/settings", "", 403)
	coreRequest(t, s, tokens[1], "GET", "/api/settings", "", 200)
	coreRequest(t, s, admin, "GET", "/api/platform", "", 200)
	coreRequest(t, s, admin, "GET", "/api/platform-audit", "", 200)
	coreRequest(t, s, tokens[1], "POST", "/api/account-security", `{"action":"email","current_password":"SamplePass123!","email":"test@example.invalid"}`, 200)
	coreRequest(t, s, tokens[1], "POST", "/api/account-security", `{"action":"password","current_password":"SamplePass123!","new_password":"SecondPass123!","new_password_confirm":"SecondPass123!"}`, 200)
	coreRequest(t, s, tokens[1], "GET", "/api/account", "", 401)
	coreLogin(t, s, members[1].Username, "SecondPass123!")
	exec("UPDATE qsl_platform_users SET database_name=? WHERE id=?", members[1].storage, member.ID)
	coreRequest(t, s, tokens[0], "GET", "/api/account", "", 403)
	profile, _ = coreRequest(t, s, admin, "GET", "/api/account", "", 200)
	if profile["return_address"] != "管理员模拟地址" || profile["theme"] != "dark" {
		t.Fatal("管理员数据被覆盖")
	}
	coreOfflineSender(t, s, admin)
}
