package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func coreDemo(t *testing.T) *Server {
	t.Helper()
	s := newDemoServer()
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func coreRequest(t *testing.T, s *Server, cookie *http.Cookie, method, path, body string, want int) (map[string]any, *http.Cookie) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s 期望 %d，收到 %d %s", method, path, want, w.Code, w.Body)
	}
	var response struct {
		Data  map[string]any `json:"data"`
		Error string         `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if want >= 400 && response.Error == "" {
		t.Fatal("错误信息缺失")
	}
	var out *http.Cookie
	if cookies := w.Result().Cookies(); len(cookies) > 0 {
		out = cookies[0]
	}
	return response.Data, out
}

func coreLogin(t *testing.T, s *Server, username, password string) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	data, cookie := coreRequest(t, s, nil, "POST", "/api/auth", string(body), 200)
	if cookie == nil || cookie.Path != "/api/" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 0 ||
		data["browser_session"] != browserID(cookie.Value) || data["token"] != nil || data["authenticated"] != true {
		t.Fatal("浏览器会话字段不正确")
	}
	return cookie
}

func TestCoreSession(t *testing.T) {
	s := coreDemo(t)
	coreRequest(t, s, nil, "GET", "/api/site?session=1", "", 401)
	public, _ := coreRequest(t, s, nil, "GET", "/api/site", "", 200)
	if public["authenticated"] != false || public["permissions"] != nil || public["is_admin"] != false {
		t.Fatal("匿名访问泄露权限")
	}
	coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"demo","password":"bad"}`, 401)
	_, persistent := coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"demo","password":"Demo1234!","remember_browser":true}`, 200)
	if persistent.MaxAge != rememberSeconds {
		t.Fatal("持久会话时长不正确")
	}
	cookie := coreLogin(t, s, "demo@example.invalid", "Demo1234!")
	if !strings.HasPrefix(cookie.Value, demoUserID+".") {
		t.Fatal("会话未绑定账号")
	}
	data, _ := coreRequest(t, s, cookie, "GET", "/api/site?session=1&tenant=root", "", 200)
	if data["username"] != "demo" || data["is_admin"] != false {
		t.Fatal("会话串号")
	}
	for _, tc := range []struct {
		credential string
		want       int
	}{
		{browserID(cookie.Value), 200}, {browserID(persistent.Value), 401}, {cookie.Value, 200},
		{strings.TrimPrefix(cookie.Value, demoUserID+"."), 401}, {"invalid", 401},
	} {
		req := httptest.NewRequest("GET", "/api/site?session=1", nil)
		req.AddCookie(cookie)
		req.Header.Set("X-Admin-Token", tc.credential)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("会话凭据校验失败，收到 %d", w.Code)
		}
	}
	coreRequest(t, s, cookie, "POST", "/api/auth?action=activity", `{"age_seconds":3600}`, 422)
	coreRequest(t, s, cookie, "POST", "/api/auth?action=activity", `{"age_seconds":30}`, 200)
	_, cleared := coreRequest(t, s, cookie, "POST", "/api/auth?action=logout", "{}", 200)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatal("退出时未清除 Cookie")
	}
	coreRequest(t, s, cookie, "GET", "/api/account", "", 401)
	coreRequest(t, s, persistent, "POST", "/api/auth?action=session", "{}", 200)
	if _, err := s.accounts.Exec("UPDATE "+memberPrefix(demoUserID)+"admin_sessions SET expires_at=?", dbTime(time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	coreRequest(t, s, persistent, "POST", "/api/auth?action=activity", "{}", 401)
}

func TestCoreLoginLimitAndInput(t *testing.T) {
	s := coreDemo(t)
	for _, body := range []string{`{"username":"demo"}{}`, `null`, `{"username":"demo","role":"root"}`} {
		coreRequest(t, s, nil, "POST", "/api/auth", body, 400)
	}
	coreRequest(t, s, nil, "POST", "/api/auth", strings.Repeat(" ", (2<<20)+2), 413)
	for i := 0; i < 5; i++ {
		coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"demo","password":"wrong"}`, 401)
	}
	coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"demo","password":"Demo1234!"}`, 429)
	admin := coreLogin(t, s, "admin", "Local1234!")
	req := httptest.NewRequest("POST", "/api/auth?action=logout", nil)
	req.AddCookie(admin)
	req.Header.Set("Origin", "https://other.example.invalid")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("未拒绝跨站请求")
	}
	coreRequest(t, s, admin, "GET", "/api/site?session=1", "", 200)
}

func TestCoreAccountAndPermissions(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	member := coreLogin(t, s, "demo", "Demo1234!")
	for _, path := range []string{"/api/platform", "/api/platform-audit", "/api/appearance"} {
		coreRequest(t, s, member, "GET", path, "", 403)
	}
	coreRequest(t, s, member, "PUT", "/api/account", `{"display_name":"演示甲","theme":"dark","language":"ja","return_address":"  模拟回邮地址  "}`, 200)
	coreRequest(t, s, member, "PUT", "/api/account", `{"return_address":"禁止保存","language":"invalid"}`, 422)
	profile, _ := coreRequest(t, s, member, "GET", "/api/account", "", 200)
	if profile["return_address"] != "模拟回邮地址" || profile["display_name"] != "演示甲" || profile["theme"] != "dark" {
		t.Fatal("个人设置未持久化或事务未回滚")
	}
	rootProfile, _ := coreRequest(t, s, admin, "GET", "/api/account", "", 200)
	if rootProfile["return_address"] != "" || rootProfile["theme"] != "system" {
		t.Fatal("个人设置跨账号泄露")
	}
	coreRequest(t, s, member, "PUT", "/api/appearance", `{"copyright_text":"无权限"}`, 403)
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"http://foo.invalid/unsafe-path"}`, 422)
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"https://postmark.example.invalid/","copyright_text":"演示页脚"}`, 200)
	public, _ := coreRequest(t, s, nil, "GET", "/api/site", "", 200)
	footer := public["footer"].(map[string]any)
	if footer["copyright_text"] != "演示页脚" || footer["site_url"] != nil {
		t.Fatal("页脚字段范围不正确")
	}
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"permissions","id":"`+demoUserID+`","permissions":{"root":true}}`, 422)
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"permissions","id":"`+demoUserID+`","permissions":{"manage_records":false,"address":false,"notifications":false}}`, 200)
	coreRequest(t, s, member, "GET", "/api/settings", "", 403)
	coreRequest(t, s, member, "PUT", "/api/account", `{"return_address":"试图越权"}`, 403)
	coreRequest(t, s, member, "GET", "/api/letter-mail-settings", "", 403)
	profile, _ = coreRequest(t, s, member, "GET", "/api/account", "", 200)
	if _, ok := profile["return_address"]; ok {
		t.Fatal("地址权限关闭后仍返回地址")
	}
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"disable","id":"`+demoUserID+`"}`, 200)
	coreRequest(t, s, member, "GET", "/api/account", "", 403)
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"enable","id":"`+demoUserID+`"}`, 200)
	coreRequest(t, s, member, "GET", "/api/account", "", 401)
	audit, _ := coreRequest(t, s, admin, "GET", "/api/platform-audit?user="+demoUserID, "", 200)
	if len(audit["items"].([]any)) != 3 {
		t.Fatal("审计记录缺失")
	}
}

func TestCoreSecurity(t *testing.T) {
	s := coreDemo(t)
	a, b := coreLogin(t, s, "demo", "Demo1234!"), coreLogin(t, s, "demo", "Demo1234!")
	data, _ := coreRequest(t, s, a, "GET", "/api/account-sessions", "", 200)
	sessions := data["sessions"].([]any)
	if len(sessions) != 2 || sessions[0].(map[string]any)["current"] != true {
		t.Fatal("未正确列出登录会话")
	}
	id := sessions[1].(map[string]any)["id"].(string)
	coreRequest(t, s, a, "POST", "/api/account-security", `{"action":"revoke_session","current_password":"Demo1234!","session_id":"`+id+`"}`, 200)
	coreRequest(t, s, b, "GET", "/api/account", "", 401)
	coreRequest(t, s, a, "POST", "/api/account-security", `{"action":"email","email":"new@example.invalid","current_password":"bad"}`, 422)
	coreRequest(t, s, a, "POST", "/api/account-security", `{"action":"email","email":"new@example.invalid","current_password":"Demo1234!"}`, 200)
	coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"demo@example.invalid","password":"Demo1234!"}`, 401)
	coreRequest(t, s, a, "POST", "/api/account-security", `{"action":"password","new_password":"short","new_password_confirm":"short","current_password":"Demo1234!"}`, 422)
	coreRequest(t, s, a, "POST", "/api/account-security", `{"action":"password","new_password":"Another123!","new_password_confirm":"Another123!","current_password":"Demo1234!"}`, 200)
	coreRequest(t, s, a, "GET", "/api/account", "", 401)
	coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"demo","password":"Demo1234!"}`, 401)
	next := coreLogin(t, s, "demo", "Another123!")
	events, _ := coreRequest(t, s, next, "GET", "/api/security-events", "", 200)
	if len(events["events"].([]any)) < 6 {
		t.Fatal("安全事件缺失")
	}
}

func TestCoreMailTemplates(t *testing.T) {
	s := coreDemo(t)
	member := coreLogin(t, s, "demo", "Demo1234!")
	admin := coreLogin(t, s, "admin", "Local1234!")
	path := "/api/letter-mail-settings?kind=pool_return"
	coreRequest(t, s, member, "PUT", path, `{"subject_zh":"错误\n主题"}`, 422)
	coreRequest(t, s, member, "PUT", path, `{"body_zh":"{institution}"}`, 422)
	coreRequest(t, s, member, "PUT", path, `{"enabled":true,"body_zh":"{participant} 的模拟邮件"}`, 200)
	one, _ := coreRequest(t, s, member, "GET", path, "", 200)
	other, _ := coreRequest(t, s, admin, "GET", path, "", 200)
	if one["mail_ready"] != false || one["settings"].(map[string]any)["body_zh"] != "{participant} 的模拟邮件" || other["settings"].(map[string]any)["enabled"] != false {
		t.Fatal("邮件模板配置未隔离")
	}
}

func TestCoreWeb(t *testing.T) {
	if localAddress("0.0.0.0:8091") || localAddress(":8091") || !localAddress("[::1]:8091") {
		t.Fatal("回环绑定验证错误")
	}
	s := coreDemo(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{"index.html": "<p>演示入口</p>", "assets/app.js": "export{}", "secret.txt": "private", "assets/.env": "private", "assets/key.pem": "private", "assets/https.json": "private", "assets/.ssl-secret": "private"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	stop, err := s.serveWeb(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for path, code := range map[string]int{"/": 200, "/letters/1": 200, "/api/unknown": 404, "/assets/app.js": 200, "/assets/unknown.js": 404, "/secret.txt": 404, "/assets/.env": 404, "/assets/key.pem": 404, "/assets/https.json": 404, "/assets/.ssl-secret": 404, "/assets/%2e%2e/secret.txt": 404, "/assets/%5csecret.txt": 404} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != code || strings.Contains(w.Body.String(), "private") {
			t.Errorf("路径 %s 返回 %d", path, w.Code)
		}
	}
}

func TestCoreEmailConfirmation(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	member := coreLogin(t, s, "demo", "Demo1234!")
	status, _ := coreRequest(t, s, member, "GET", "/api/email-verification", "", 200)
	if status["verified"] != true {
		t.Fatal("演示参与人应已绑定合成邮箱")
	}
	pending, _ := coreRequest(t, s, admin, "POST", "/api/email-verification", `{"action":"send"}`, 200)
	if pending["pending"] != true || pending["simulated"] != true {
		t.Fatal("模拟验证未生效")
	}
	body := `{"action":"confirm","token":"` + pending["demo_token"].(string) + `"}`
	coreRequest(t, s, member, "POST", "/api/email-verification", body, 422)
	result, _ := coreRequest(t, s, admin, "POST", "/api/email-verification", body, 200)
	if result["verified"] != true || result["pending"] != false {
		t.Fatal("模拟邮箱确认失败")
	}
	coreRequest(t, s, admin, "POST", "/api/email-verification", body, 422)
	coreLogin(t, s, "admin@example.invalid", "Local1234!")
	coreRequest(t, s, admin, "POST", "/api/account-security", `{"action":"email","email":"next@example.invalid","current_password":"Local1234!"}`, 200)
	coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"admin@example.invalid","password":"Local1234!"}`, 401)
}

func TestCoreTracking(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	member := coreLogin(t, s, "demo", "Demo1234!")
	coreRequest(t, s, member, "GET", "/api/tracking-settings", "", 403)
	coreRequest(t, s, admin, "PUT", "/api/tracking-settings", `{"provider":"17track","interval_minutes":60,"key":"fake"}`, 422)
	coreRequest(t, s, admin, "PUT", "/api/tracking-settings", `{"provider":"17track","interval_minutes":10}`, 422)
	coreRequest(t, s, admin, "PUT", "/api/tracking-settings", `{"provider":"17track","interval_minutes":60,"plain_prefixes":"123,123，456"}`, 200)
	data, _ := coreRequest(t, s, admin, "GET", "/api/tracking-settings", "", 200)
	if data["provider"] != "17track" || data["plain_prefixes"] != "123,456" || data["configured"] != false || data["credentials"] != nil {
		t.Fatal("物流设置异常")
	}
}

func coreMemberLifecycle(t *testing.T, s *Server, admin *http.Cookie) {
	t.Helper()
	input := `{"username":"testmember","password":"Sample123!","display_name":"模拟成员"}`
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"registration","enabled":true}`, 200)
	created, _ := coreRequest(t, s, nil, "POST", "/api/register", input, 201)
	if created["status"] != "pending" {
		t.Fatal("注册申请未经审批即生效")
	}
	coreRequest(t, s, nil, "POST", "/api/auth", `{"username":"testmember","password":"Sample123!"}`, 401)
	id := created["id"].(string)
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"approve","id":"`+id+`"}`, 200)
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"approve","id":"`+id+`"}`, 409)
	member := coreLogin(t, s, "testmember", "Sample123!")
	coreRequest(t, s, member, "PUT", "/api/settings", `{"return_address":"新用户地址"}`, 200)
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"registration","enabled":false}`, 200)
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"invite_policy","enabled":true,"days":3}`, 200)
	coreRequest(t, s, member, "POST", "/api/invites", `{"action":"invite"}`, 403)
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"grant_invite","id":"`+id+`","enabled":true}`, 200)
	invite, _ := coreRequest(t, s, member, "POST", "/api/invites", `{"action":"invite"}`, 201)
	code := invite["code"].(string)
	coreRequest(t, s, nil, "POST", "/api/register", `{"username":"invited","password":"Sample123!","invite":"`+code+`"}`, 201)
	coreRequest(t, s, nil, "POST", "/api/register", `{"username":"another","password":"Sample123!","invite":"`+code+`"}`, 422)
	invited := coreLogin(t, s, "invited", "Sample123!")
	list, _ := coreRequest(t, s, invited, "GET", "/api/invites", "", 200)
	if len(list["invites"].([]any)) != 0 {
		t.Fatal("成员可见其他人的邀请码")
	}
	other, _ := coreRequest(t, s, invited, "GET", "/api/settings", "", 200)
	if other["return_address"] != "" {
		t.Fatal("新账号出现其他成员的地址")
	}
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"create","username":"adminadded","password":"Sample123!"}`, 201)
	coreLogin(t, s, "adminadded", "Sample123!")
}

func TestCoreRegistration(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	coreRequest(t, s, admin, "POST", "/api/platform", `{"action":"registration","enabled":false}`, 200)
	coreRequest(t, s, nil, "POST", "/api/register", `{"username":"notopen","password":"Sample123!"}`, 422)
	coreMemberLifecycle(t, s, admin)
}
