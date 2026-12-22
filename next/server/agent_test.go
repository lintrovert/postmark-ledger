package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func agentCall(t *testing.T, s *Server, cookie *http.Cookie, method, path string, data any, want int) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s，预期 %d，实际 %d %s", method, path, want, w.Code, w.Body)
	}
	return w
}
func agentSignIn(t *testing.T, s *Server, admin bool) *http.Cookie {
	t.Helper()
	name, pwd := "demo", "Demo1234!"
	if admin {
		name, pwd = "admin", "Local1234!"
	}
	w := agentCall(t, s, nil, "POST", "/api/auth", map[string]string{"username": name, "password": pwd}, 200)
	if len(w.Result().Cookies()) == 0 {
		t.Fatal("登录没有返回会话")
	}
	return w.Result().Cookies()[0]
}
func agentMessageTest(t *testing.T, s *Server, cookie *http.Cookie, in any) agentResponse {
	t.Helper()
	w := agentCall(t, s, cookie, "POST", "/api/agent", in, 200)
	var result struct {
		Data agentResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Data
}

func TestAgentConversation(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, false)
	first := agentMessageTest(t, s, cookie, agentInput{Message: "帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳，收到后和之前的东西一起寄回来"})
	d := first.Draft
	if !first.Mock || first.Intent != "create" || d == nil || d.Region != "南昌" || d.Keyword != "滕王阁" || !d.Nearby || len(d.Items) != 2 || d.Total == nil || *d.Total != 2 || d.ReturnRequest != "收到后和之前的东西一起寄回来" {
		t.Fatalf("初稿不符 %+v %+v", first, d)
	}
	if d.Items[0].StampName != "风景戳" || d.Items[1].StampName != "普通日戳" || d.Items[0].Participant != "本人" || !strings.Contains(strings.Join(first.Warnings, " "), "一起寄回") {
		t.Fatalf("分配或提醒错误 %+v %+v", d.Items, first.Warnings)
	}
	if len(first.Candidates) != 1 || first.Candidates[0].Name != "胜利路邮政所" || len(first.Sources) != 1 || first.Candidates[0].Postal != "330008" || !strings.Contains(first.Candidates[0].Address, "胜利路144号") {
		t.Fatalf("找戳未使用公开资料和名录 %+v", first)
	}
	repeated := agentMessageTest(t, s, cookie, agentInput{Message: agentExample, Previous: d})
	if repeated.Draft == nil || len(repeated.Draft.Items) != 2 || !strings.Contains(strings.Join(repeated.Warnings, " "), "未自动累加") {
		t.Fatalf("重复留言不能自动增加条目 %+v", repeated)
	}
	hold := agentMessageTest(t, s, cookie, agentInput{Message: "不要寄回，等我通知", Previous: d})
	if hold.Draft == nil || hold.Draft.ReturnRequest != "不要寄回，等我通知" {
		t.Fatalf("没有保留暂缓要求 %+v", hold)
	}
	more := agentMessageTest(t, s, cookie, agentInput{Message: "风景戳再加两张", Previous: d})
	if more.Draft == nil || more.Draft.Total == nil || *more.Draft.Total != 4 || *more.Draft.Items[0].Quantity != 3 || *more.Draft.Items[1].Quantity != 1 || more.Draft.ReturnRequest != d.ReturnRequest || len(more.Changes) != 2 {
		t.Fatalf("增量错误 %+v %+v", more, more.Draft)
	}
	changed := agentMessageTest(t, s, cookie, agentInput{Message: "先别合并寄回", Previous: more.Draft})
	if changed.Draft == nil || changed.Draft.ReturnRequest != "先别合并寄回" || len(changed.Draft.Items) != 2 {
		t.Fatalf("否定指令丢失 %+v", changed.Draft)
	}
	find := agentMessageTest(t, s, cookie, agentInput{Message: "南昌滕王阁的风景日戳去哪里盖？", Previous: changed.Draft})
	if find.Intent != "stamp" || find.Guide == nil || find.Guide.Region != "南昌" || find.Guide.Keyword != "滕王阁" || len(find.Candidates) != 1 || find.Draft != nil {
		t.Fatalf("查戳不应误建单 %+v", find)
	}
	missing := agentMessageTest(t, s, cookie, agentInput{Message: "帮我寄两张明信片去示例市样例路邮政所，一张风景戳，一张普通日戳"})
	if !strings.Contains(strings.Join(missing.Warnings, " "), "重名") {
		t.Fatalf("未提醒重名 %+v %+v", missing, missing.Draft)
	}
	collision := agentMessageTest(t, s, cookie, agentInput{Message: "去南昌胜利路邮政所，共两张，小甲两张明信片盖风景戳，小乙一张明信片盖普通日戳"})
	if !strings.Contains(strings.Join(collision.Warnings, " "), "数量冲突") || len(collision.Draft.Items) != 2 || collision.Draft.Items[0].Participant != "小甲" || collision.Draft.Items[1].Participant != "小乙" {
		t.Fatalf("参与人或总数错误 %+v %+v", collision.Draft, collision.Warnings)
	}
	same := agentMessageTest(t, s, cookie, map[string]any{"review": d, "office": map[string]string{"institution_name": "南昌胜利路邮政所", "address": "江西省南昌市东湖区胜利路 1 号（模拟）"}})
	if !strings.Contains(strings.Join(same.Warnings, " "), "重复建单") {
		t.Fatalf("未检查相似未回信件 %+v", same.Warnings)
	}
}

func TestAgentOperationsArePreviews(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, false)
	msg := func(text string) agentResponse { return agentMessageTest(t, s, cookie, agentInput{Message: text}) }
	check := msg("检查还没寄出的信件")
	if check.Intent != "check" || check.Total != 1 || check.Action != nil || check.Letters[0].Status != "pending" {
		t.Fatalf("待寄筛选错误 %+v", check)
	}
	for _, op := range []struct{ Text, Intent, Status string }{{"有哪些信可以登记回收", "receive", "sent"}, {"帮我登记寄出", "mail", "pending"}} {
		r := msg(op.Text)
		if r.Intent != op.Intent || r.Action == nil || !r.Action.RequiresConfirmation || len(r.Letters) != 1 || r.Letters[0].Status != op.Status {
			t.Fatalf("预览不符 %+v", r)
		}
		after := msg("检查信件 " + r.Action.LetterNo)
		if len(after.Letters) != 1 || after.Letters[0] != r.Letters[0] {
			t.Fatalf("预览不应改动信件 %+v", after)
		}
	}
	wrong := msg("登记回收 " + check.Letters[0].LetterNo)
	if wrong.Action != nil || wrong.Intent != "check" {
		t.Fatalf("不应核收待寄信件 %+v", wrong)
	}
	result := msg("检查南昌的信件")
	if result.Total != 2 {
		t.Fatalf("未按地区筛选 %+v", result)
	}
	other := agentSignIn(t, s, true)
	isolated := agentMessageTest(t, s, other, agentInput{Message: "检查 " + check.Letters[0].LetterNo})
	if isolated.Total != 0 {
		t.Fatalf("不应跨账号查询 %+v", isolated)
	}
	if _, err := s.accounts.Exec("UPDATE qsl_platform_users SET permissions=? WHERE username='demo'", `{"receive_units":false}`); err != nil {
		t.Fatal(err)
	}
	agentCall(t, s, cookie, "POST", "/api/agent", agentInput{Message: "登记回收"}, 403)
	agentCall(t, s, cookie, "POST", "/api/agent", map[string]any{"message": "登记寄出", "confirm": true}, 400)
	agentCall(t, s, nil, "POST", "/api/agent", agentInput{Message: "检查"}, 401)
}

func TestAgentConfigAndRate(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	user := agentSignIn(t, s, false)
	admin := agentSignIn(t, s, true)
	w := agentCall(t, s, user, "GET", "/api/agent/settings", nil, 200)
	if agentHas(w.Body.String(), "timeout", "url", "key", "configured") {
		t.Fatalf("非站长不可读取模型配置 %s", w.Body)
	}
	agentCall(t, s, user, "POST", "/api/agent/test", map[string]string{}, 403)
	agentCall(t, s, user, "POST", "/api/agent/settings", map[string]string{}, 403)
	agentCall(t, s, admin, "POST", "/api/agent/settings", map[string]string{"key": "example"}, 422)
	agentCall(t, s, admin, "POST", "/api/agent/settings", map[string]string{"url": "https://example.invalid"}, 422)
	w = agentCall(t, s, admin, "POST", "/api/agent/settings", map[string]any{"enabled": true, "timeout": 15, "model": "qwen-plus"}, 200)
	if !strings.Contains(w.Body.String(), `"mock":true`) || !strings.Contains(w.Body.String(), `"timeout":15`) {
		t.Fatalf("演示配置不符 %s", w.Body)
	}
	for i := 0; i < 5; i++ {
		agentCall(t, s, admin, "POST", "/api/agent/test", map[string]string{}, 200)
	}
	agentCall(t, s, admin, "POST", "/api/agent/test", map[string]string{}, 429)
}

func TestAgentReconciliation(t *testing.T) {
	for w, n := range map[string]int{"六": 6, "十二": 12, "一百零二": 102, "两百": 200, "一千": 1000, "３": 3, "两三": 0, "一百二": 0, "9999": 0} {
		got := agentNumber(agentNormalize(w))
		if n == 0 && got != nil || n != 0 && (got == nil || *got != n) {
			t.Errorf("数量错误 %s", w)
		}
	}
	first := agentDraft{ReturnRequest: "先别寄回，等我通知", Total: agentNumber("2"), Items: []agentItem{{"甲", "明信片", "风景戳", agentNumber("2")}, {"乙", "明信片", "风景日戳", agentNumber("1")}}}
	unchanged, ok := agentIncrement("风景戳再加两张", &first)
	if !ok || len(agentDiff(&first, unchanged)) != 0 || len(unchanged.Warnings) == 0 {
		t.Fatal("不应改动同名行")
	}
	changed, ok := agentIncrement("甲风景戳再加两张", &first)
	if !ok || *changed.Total != 4 || *changed.Items[0].Quantity != 4 || *first.Items[0].Quantity != 2 {
		t.Fatalf("未保留已存在的数量冲突 %+v", changed)
	}
	changed.ReturnRequest = "马上寄回"
	agentReconcile(changed, "风景戳再加两张", &first)
	if changed.ReturnRequest != first.ReturnRequest || !strings.Contains(strings.Join(agentDraftWarnings(changed), " "), "数量冲突") {
		t.Fatalf("核对失败 %+v", changed)
	}
	if agentNegative("分别寄回") != "" || agentNegative("先别合并寄回") == "" || agentNegative("不要和上次一起寄") == "" {
		t.Fatal("寄回要求识别错误")
	}
	copy := agentClone(&first)
	copy.Items = append(copy.Items, copy.Items[0])
	if !strings.Contains(strings.Join(agentDraftWarnings(copy), " "), "需求可能重复") {
		t.Fatal("重复物品须提醒")
	}
}

func TestAgentLoopbackModel(t *testing.T) {
	const answer = `{"intent":"create","draft":{"region":"南昌","keyword":"滕王阁","nearby":true,"return_request":"寄回","total_quantity":2,"items":[{"participant":"","name":"明信片","stamp_name":"风景戳","quantity":2}],"warnings":[]}}`
	calls := 0
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Error("请求鉴权不正确")
		}
		body, _ := io.ReadAll(r.Body)
		if agentHas(string(body), "旧单敏感信息", "enable_search", "example.invalid", "private.invalid") || !strings.Contains(string(body), `"enable_thinking":false`) || !strings.Contains(string(body), `"type":"json_object"`) {
			t.Error("发送了历史记录或参数不符")
		}
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/unexpected", 302)
			return
		case "/quota":
			w.WriteHeader(429)
			fmt.Fprint(w, "private.invalid")
			return
		case "/oversize":
			fmt.Fprint(w, strings.Repeat("x", 262145))
			return
		case "/unexpected":
			t.Error("请求不应跟随跳转")
			return
		}
		text, reason := answer, "stop"
		switch r.URL.Path {
		case "/truncated":
			reason = "length"
		case "/unknown":
			text = `{"intent":"write","draft":null}`
		case "/extra":
			text = strings.Replace(answer, `"nearby"`, `"address":"编造地址","nearby"`, 1)
		case "/fake":
			text = strings.Replace(answer, "滕王阁", "虚构邮政所", 1)
		case "/number":
			text = strings.Replace(answer, `"quantity":2`, `"quantity":0`, 1)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []agentChoice{{agentMessage{"assistant", text}, reason}}})
	}))
	defer local.Close()
	cfg := agentConfig{Model: "qwen-flash", URL: local.URL, Key: "synthetic", Timeout: 5, Enabled: true}
	prior := &agentDraft{Warnings: []string{"旧单敏感信息"}}
	parsed, err := agentExtract(context.Background(), cfg, agentExample, prior)
	if err != nil || parsed.Draft == nil || parsed.Draft.Keyword != "滕王阁" || calls != 1 {
		t.Fatalf("合成响应错误 %+v %v", parsed, err)
	}
	for _, path := range []string{"/quota", "/oversize", "/redirect", "/truncated", "/unknown", "/extra", "/number"} {
		cfg.URL = local.URL + path
		if _, err = agentExtract(context.Background(), cfg, agentExample, prior); err == nil || strings.Contains(err.Error(), "private.invalid") {
			t.Errorf("错误处理不符合预期 %s %v", path, err)
		}
	}
	cfg.URL = local.URL + "/fake"
	parsed, err = agentExtract(context.Background(), cfg, agentExample, prior)
	if err != nil || parsed.Draft.Keyword != "" {
		t.Fatalf("不可将模型推断网点作为检索词 %+v", parsed)
	}
	before := calls
	for _, s := range []string{"寄给我 １３８ ００００ ００００", "私人地址：示例村", "test@example.invalid", "PM-20261222-FAKE", "https://private.invalid"} {
		if _, err = agentExtract(context.Background(), cfg, s, nil); err == nil {
			t.Errorf("未拦截 %s", s)
		}
	}
	prior.ReturnRequest = "寄回地址：合成市小区1栋"
	if _, err = agentExtract(context.Background(), cfg, agentExample, prior); err == nil || calls != before {
		t.Fatal("隐私信息不应外发")
	}
}
