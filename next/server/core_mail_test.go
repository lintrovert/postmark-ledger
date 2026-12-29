package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCoreSimulatedRecovery(t *testing.T) {
	s := coreDemo(t)
	s.sender = func(context.Context, string, string, string) error {
		t.Error("演示环境调用了真实发信通路")
		return nil
	}
	session := coreLogin(t, s, "demo", "Demo1234!")
	coreRequest(t, s, session, "POST", "/api/mail-test", `{"confirm":false}`, 422)
	test, _ := coreRequest(t, s, session, "POST", "/api/mail-test", `{"confirm":true}`, 200)
	if test["simulated"] != true {
		t.Fatal("演示环境缺少模拟标识")
	}
	endpoint := "/api/password-reset"
	data, _ := coreRequest(t, s, nil, "POST", endpoint, `{"action":"request","identifier":"demo@example.invalid"}`, 200)
	token, _ := data["demo_token"].(string)
	if data["simulated"] != true || !resetCodePattern.MatchString(token) {
		t.Fatal("演示重置链接缺失")
	}
	again, _ := coreRequest(t, s, nil, "POST", endpoint, `{"action":"request","identifier":"demo"}`, 200)
	if again["demo_token"] != nil {
		t.Fatal("重置申请缺少频率限制")
	}
	body := `{"action":"confirm","identifier":"demo","token":"` + token + `","new_password":"Example123!","new_password_confirm":"Example123!"}`
	coreRequest(t, s, nil, "POST", endpoint, strings.Replace(body, token, strings.Repeat("F", 32), 1), 422)
	coreRequest(t, s, nil, "POST", endpoint, body, 200)
	coreRequest(t, s, nil, "POST", endpoint, body, 422)
	coreRequest(t, s, session, "GET", "/api/account", "", 401)
	coreLogin(t, s, "demo", "Example123!")
}

func corePostcardNotice(t *testing.T, s *Server, session *http.Cookie) {
	t.Helper()
	coreRequest(t, s, session, "PUT", "/api/letter-mail-settings", `{"enabled":true,"bilingual":true}`, 200)
	card, _ := coreRequest(t, s, session, "POST", "/api/letters", `{"record_kind":"postcard","institution_name":"演示收件人","postcard_subject":"示例明信片","notification_email":"postcard@example.invalid"}`, 201)
	url := "/api/letter-mail?id=" + strconv.Itoa(int(card["id"].(float64)))
	preview, _ := coreRequest(t, s, session, "GET", url, "", 200)
	if preview["email"] != "postcard@example.invalid" || !strings.Contains(preview["body"].(string), "English") {
		t.Fatal("明信片模板展开失败")
	}
	body := `{"action":"send","confirm":true,"preview_digest":"` + preview["preview_digest"].(string) + `"}`
	coreRequest(t, s, session, "PUT", "/api/letter-mail-settings", `{"subject_zh":"新主题 {letter_no}"}`, 200)
	coreRequest(t, s, session, "POST", url, body, 409)
	current, _ := coreRequest(t, s, session, "GET", url, "", 200)
	body = strings.Replace(body, preview["preview_digest"].(string), current["preview_digest"].(string), 1)
	sent, _ := coreRequest(t, s, session, "POST", url, body, 200)
	if sent["simulated"] != s.Demo || sent["status"] != "sent" {
		t.Fatal("通知状态异常")
	}
	coreRequest(t, s, session, "POST", url, body, 409)
}

func TestCoreSimulatedNotifications(t *testing.T) {
	s := coreDemo(t)
	s.sender = func(context.Context, string, string, string) error {
		t.Error("演示环境调用了真实发信通路")
		return nil
	}
	session := coreLogin(t, s, "demo", "Demo1234!")
	corePostcardNotice(t, s, session)
	db, err := demoLetters(&RequestContext{Server: s, User: User{ID: demoUserID}})
	if err != nil {
		t.Fatal(err)
	}
	url := "/api/letter-mail?id=1&member_id=1"
	if _, err = db.Exec("UPDATE postmark_pool_plans SET expected_send_date=? WHERE letter_id=1", letterToday()); err != nil {
		t.Fatal(err)
	}
	coreRequest(t, s, session, "GET", "/api/letter-mail?id=1&member_id=2", "", 422)
	preview, _ := coreRequest(t, s, session, "GET", url, "", 200)
	if preview["email"] != "demo@example.invalid" || !strings.Contains(preview["body"].(string), "已收到") {
		t.Fatal("回收通知未正确展开")
	}
	body := `{"action":"send","confirm":true,"preview_digest":"` + preview["preview_digest"].(string) + `"}`
	sent, _ := coreRequest(t, s, session, "POST", url, body, 200)
	if sent["simulated"] != true || sent["status"] != "sent" {
		t.Fatal("模拟回收通知状态错误")
	}
	coreRequest(t, s, session, "POST", url, body, 409)
}

func coreOfflineSender(t *testing.T, s *Server, admin *http.Cookie) {
	t.Setenv("POSTMARK_DB_DIR", t.TempDir())
	t.Setenv("POSTMARK_AI_MASTER_KEY", "")
	t.Helper()
	type mailResult struct{ to, body string }
	captured := make(chan mailResult, 10)
	s.sender = func(_ context.Context, to, subject, body string) error {
		captured <- mailResult{to, body}
		return nil
	}
	awaitMail := func(want string) string {
		t.Helper()
		select {
		case m := <-captured:
			if m.to != want {
				t.Fatalf("模拟邮件收件人异常 %q", m.to)
			}
			return m.body
		case <-time.After(time.Second):
			t.Fatal("未捕获到模拟邮件")
		}
		return ""
	}
	coreRequest(t, s, admin, "POST", "/api/mail-test", `{"confirm":true}`, 422)
	data, _ := coreRequest(t, s, admin, "POST", "/api/email-verification", `{"action":"send"}`, 200)
	if data["demo_token"] != nil {
		t.Fatal("正式环境回显了验证凭证")
	}
	code := regexp.MustCompile(`[0-9a-f]{64}`).FindString(awaitMail("admin@example.invalid"))
	if code == "" {
		t.Fatal("邮件未包含验证码")
	}
	coreRequest(t, s, admin, "POST", "/api/email-verification", `{"action":"confirm","token":"`+code+`"}`, 200)
	coreRequest(t, s, admin, "POST", "/api/mail-test", `{"confirm":true}`, 200)
	awaitMail("admin@example.invalid")
	coreRequest(t, s, admin, "POST", "/api/mail-test", `{"confirm":true}`, 429)
	corePostcardNotice(t, s, admin)
	awaitMail("postcard@example.invalid")
	data, _ = coreRequest(t, s, nil, "POST", "/api/password-reset", `{"action":"request","identifier":"admin"}`, 200)
	missing, _ := coreRequest(t, s, nil, "POST", "/api/password-reset", `{"action":"request","identifier":"not_found"}`, 200)
	if len(data) != 1 || data["message"] != missing["message"] {
		t.Fatal("找回接口泄露账号状态")
	}
	body := awaitMail("admin@example.invalid")
	link, err := url.Parse(strings.Split(body, "\n")[2])
	if err != nil || link.Path != "/password-reset" || link.RawQuery != "" {
		t.Fatal("重置链接格式错误")
	}
	fields, err := url.ParseQuery(link.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	confirm, _ := json.Marshal(map[string]string{"action": "confirm", "identifier": fields.Get("account"), "token": fields.Get("token"), "new_password": "Reset123!", "new_password_confirm": "Reset123!"})
	coreRequest(t, s, nil, "POST", "/api/password-reset", string(confirm), 200)
	coreRequest(t, s, nil, "POST", "/api/password-reset", string(confirm), 422)
	coreRequest(t, s, admin, "GET", "/api/account", "", 401)
	coreLogin(t, s, "admin", "Reset123!")
}
