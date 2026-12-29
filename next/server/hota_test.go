package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUpdateRolesAndDemo(t *testing.T) {
	t.Setenv("POSTMARK_HOTA_PUBLIC_KEY", "")
	t.Setenv("POSTMARK_HOTA_TOKEN", "test-private-credential")
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	user := coreLogin(t, s, "demo", "Demo1234!")
	for _, path := range []string{"/api/hota", "/api/changelog"} {
		coreRequest(t, s, nil, "GET", path, "", 401)
	}
	coreRequest(t, s, user, "GET", "/api/hota", "", 403)
	coreRequest(t, s, user, "POST", "/api/hota", `{"action":"install"}`, 403)
	coreRequest(t, s, admin, "POST", "/api/hota", `{"action":"settings","channel":"beta","policy":"auto","accept_push":true,"consent":true}`, 403)
	coreRequest(t, s, admin, "POST", "/api/hota", `{"action":"check","url":"https://untrusted.example.invalid"}`, 400)
	state, _ := coreRequest(t, s, admin, "GET", "/api/hota", "", 200)
	if state["ready"] != false || state["channel"] != "release" || state["automatic"] != false || state["source"] != "https://letterota.npcteam.com" {
		t.Errorf("预留源设置异常 %v", state)
	}
	news, _ := coreRequest(t, s, user, "GET", "/api/changelog", "", 200)
	if len(news) != 1 || news["current"].(map[string]any)["notes"] == "" {
		t.Fatal("普通用户应只看到当前版本的更新日志")
	}
	raw, _ := json.Marshal(state)
	if strings.Contains(string(raw), "test-private-credential") {
		t.Fatal("不得向浏览器返回更新凭据")
	}
}
