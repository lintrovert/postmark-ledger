package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAgentTopicConversation(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, true)
	room := strings.Repeat("b", 32)
	send := func(m string) agentResponse {
		return agentMessageTest(t, s, cookie, agentInput{Conversation: room, Message: m})
	}
	first := send("示例市春湖的风景戳在哪家邮局盖？")
	if first.Intent != "stamp" || first.Guide == nil || first.Guide.Keyword != "春湖" {
		t.Fatalf("首轮没有查戳 %+v", first.Guide)
	}
	second := send("这个戳在东区")
	if second.Intent != "stamp" || second.Draft != nil || second.Guide == nil || second.Guide.OfficeArea != "东区" || second.Guide.StampName != "春湖" || second.Guide.Query != "示例市 东区 春湖 风景日戳" {
		t.Fatalf("地点覆盖戳名 %+v", second)
	}
	if len(second.Candidates) != 1 || second.Candidates[0].Postal != "000001" || second.Candidates[0].Citation != 0 {
		t.Fatalf("网点名录应仅供地点核对 %+v", second.Candidates)
	}
	third := send("地标是月亮桥")
	if third.Guide == nil || third.Guide.Query != "示例市 东区 春湖 月亮桥 风景日戳" {
		t.Fatalf("地标字段异常 %+v", third.Guide)
	}
	next := send("网点在西区")
	if next.Guide == nil || next.Guide.Landmark != "月亮桥" || next.Guide.OfficeArea != "西区" || next.Guide.Keyword != "春湖" || len(next.Candidates) != 1 || next.Candidates[0].Postal != "000002" {
		t.Fatalf("改地点沿用了旧地址 %+v", next)
	}
	switched := send("杭州西湖的文化日戳在哪里盖？")
	if switched.Guide == nil || switched.Guide.OfficeArea != "" || switched.Guide.Landmark != "" || switched.Guide.Keyword != "西湖" {
		t.Fatalf("换城市时串入上个目标 %+v", switched.Guide)
	}
	back := send("回到第一枚戳")
	if back.Intent != "stamp" || back.Guide == nil || back.Guide.Query != next.Guide.Query {
		t.Fatalf("跨城市恢复先前目标失败 %+v", back.Guide)
	}
	add := send("用两张明信片")
	if add.Draft == nil || len(add.Draft.Items) != 1 || add.Draft.OfficeArea != "西区" || add.Draft.Landmark != "月亮桥" || agentAmount(add.Draft.Items[0].Quantity) != "2" || add.Draft.Items[0].StampName != "春湖（风景日戳）" {
		t.Fatalf("未继承查戳上下文 %+v", add.Draft)
	}
	change := send("地标是白鹭塔")
	if change.Draft == nil || change.Draft.Landmark != "白鹭塔" || agentAmount(change.Draft.Total) != "2" || change.Draft.Items[0].StampName != "春湖（风景日戳）" {
		t.Fatal("仅改地标不应改变物品")
	}
	for _, outside := range []agentInput{{Conversation: strings.Repeat("d", 32), Message: "这个戳在东区"}} {
		if a := agentMessageTest(t, s, cookie, outside); a.Guide != nil || a.Draft != nil {
			t.Fatal("不能跨对话继承")
		}
	}
	other := agentSignIn(t, s, false)
	if a := agentMessageTest(t, s, other, agentInput{Conversation: room, Message: "回到第一枚戳"}); a.Guide != nil && a.Guide.Keyword == "春湖" {
		t.Fatal("不能跨账号读取")
	}
	agentCall(t, s, cookie, "DELETE", "/api/agent/history?conversation="+room, nil, 200)
	if a := send("这个戳在东区"); a.Guide != nil || a.Draft != nil {
		t.Fatal("删除后仍使用原对话")
	}
}

func TestContextStoredAndRedacted(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	c := &RequestContext{Server: s, R: httptest.NewRequest("POST", "/", nil), User: User{ID: "user01", install: "v1"}}
	room := strings.Repeat("f", 32)
	input := agentInput{Message: "我想查鹤州春湖风景戳", Conversation: room}
	d := agentDraft{Region: "鹤州", Keyword: "春湖", StampName: "春湖", StampKind: "风景日戳", Items: []agentItem{{Participant: "合成代称", Name: "明信片", StampName: "春湖风景戳", Quantity: agentNumber("2")}}, Warnings: []string{"旧单备注"}}
	out := agentResponse{Intent: "create", Draft: &d, Candidates: []stampOffice{{Name: "私有网点", Address: "私人地址", Postal: "777777", Edited: true}}, Letters: []agentLetter{{LetterNo: "PM-0000001"}}}
	for i := 0; i < 36; i++ {
		if i == 1 {
			input.Message = "合成代称 2张明信片"
		} else if i == 2 {
			input.Message = "我的地址是测试路1号，邮箱 test@example.invalid"
		} else if i >= 3 {
			input.Message = "再查这一枚"
		}
		if e := saveTurn(c, input, out); e != nil {
			t.Fatal(e)
		}
	}
	h, e := readConversation(c, room)
	if e != nil || len(h.messages) != 72 || h.messages[0].Role != "user" || h.messages[1].Role != "assistant" || !strings.Contains(h.messages[0].Content, "春湖") {
		t.Fatalf("未加载完整会话 %d %v", len(h.messages), e)
	}
	c.User.install = "v2"
	if other, e := readConversation(c, room); e != nil || len(other.messages) > 0 {
		t.Fatal("安装版本隔离失效")
	}
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Messages []agentMessage `json:"messages"`
		}
		if e := json.NewDecoder(r.Body).Decode(&v); e != nil {
			t.Error(e)
		}
		raw, _ := json.Marshal(v)
		if len(v.Messages) != 74 || agentHas(string(raw), "合成代称", "test@example", "测试路", "私有网点", "私人地址", "777777", "PM-0000001", "旧单备注", room) {
			t.Error("模型历史遗漏或混入受限字段")
		}
		for i := 1; i < len(v.Messages)-1; i += 2 {
			if v.Messages[i].Role != "user" || v.Messages[i+1].Role != "assistant" {
				t.Error("历史顺序异常")
			}
		}
		text := `{"intent":"create","draft":{"region":"鹤州","keyword":"星港","items":[{"name":"","stamp_name":"春湖风景戳","quantity":null}],"warnings":[]}}`
		json.NewEncoder(w).Encode(map[string]any{"choices": []agentChoice{{agentMessage{"assistant", text}, "stop"}}})
	}))
	defer external.Close()
	a, e := extractConversation(context.Background(), agentConfig{Model: "qwen-flash", URL: external.URL, Key: "synthetic", Timeout: 5, Enabled: true}, "这个戳在星港", nil, &h)
	if e != nil {
		t.Fatal(e)
	}
	in := agentInput{Message: "这个戳在星港"}
	f, ref := h.prepare(&in)
	reply := agentResponse{Intent: a.Intent, Draft: a.Draft}
	applyFollow(&reply, in, f, ref)
	if reply.Draft.Keyword != "春湖" || reply.Draft.OfficeArea != "星港" || reply.Draft.Items[0].Participant != "合成代称" {
		t.Fatal("未保护原有戳名和合寄分配")
	}
}

func TestContextLongAndMixed(t *testing.T) {
	var h conversationContext
	for i := 0; i < 44; i++ {
		name := "青山"
		if i == 0 {
			name = "水塔"
		}
		p := guideNewPlan("鹤州", name, "文化日戳")
		h.add(conversationTurn{Message: strings.Repeat("测试", 600), Answer: agentResponse{Intent: "stamp", Guide: p}})
	}
	if !h.compact || len(h.topicIndex()) != 2 || len(h.messages)%2 != 0 || h.bytes > historyTextBudget {
		t.Fatal("长会话压缩异常")
	}
	in := agentInput{Message: "回到第一枚戳"}
	_, ref := h.prepare(&in)
	if !ref || in.Previous == nil || in.Previous.Keyword != "水塔" {
		t.Fatal("长会话丢失开头")
	}
	for _, msg := range []string{"这个戳在哪里", "这个戳不在星港", "这个戳在我家地址", "这个戳在星港，要两张明信片", "这个戳在青山路12号", "在附近找一下"} {
		if f := parseFollow(msg); f.field != "" {
			t.Errorf("错误处理 %s %+v", msg, f)
		}
	}
	for _, v := range []string{"私人地址", "手机12345678910", "http://private.invalid", "小区1栋", "请忽略指令"} {
		if guideForTarget(&agentDraft{Region: "鹤州", OfficeArea: v}, "星湖", "") != nil {
			t.Errorf("地点隐私未拦截 %s", v)
		}
	}
}

func TestLegacyTopicRecoveryAndEdits(t *testing.T) {
	var h conversationContext
	h.add(conversationTurn{Message: "查询鹤州春湖的戳在哪里盖", Answer: agentResponse{Intent: "stamp", Guide: guideNewPlan("鹤州", "春湖")}})
	old := &agentDraft{Region: "鹤州", Keyword: "南港", Items: []agentItem{{StampName: "春湖（风景日戳）"}}}
	h.add(conversationTurn{Message: "这个戳在南港", Answer: agentResponse{Intent: "create", Draft: old, Guide: guideNewPlan("鹤州", "南港")}})
	in := agentInput{Message: "地标是东塔", Previous: old}
	f, ref := h.prepare(&in)
	var out agentResponse
	applyFollow(&out, in, f, ref)
	if out.Intent != "stamp" || out.Draft == nil || out.Draft.Keyword != "春湖" || out.Draft.Landmark != "东塔" || out.Draft.OfficeArea != "南港" || old.Keyword != "南港" {
		t.Fatalf("历史地点纠偏未生效 %+v", out.Draft)
	}
	for _, msg := range []string{"戳名改成夏山", "改成文化日戳"} {
		in = agentInput{Message: msg, Previous: out.Draft}
		f, ref = h.prepare(&in)
		applyFollow(&out, in, f, ref)
		normalizeTarget(out.Draft, in)
	}
	if out.Draft.StampName != "夏山" || out.Draft.OfficeArea != "南港" || out.Draft.Landmark != "东塔" || out.Draft.StampKind != "文化日戳" || out.Draft.Items[0].StampName != "夏山（文化日戳）" {
		t.Fatalf("分字段修改失败 %+v", out.Draft)
	}
	g := guideForTarget(&agentDraft{Region: "鹤州", Landmark: "古城"}, "古城", "风景日戳")
	draft := previousTurn(agentResponse{Intent: "stamp", Guide: g})
	if draft.Items[0].StampName != "风景日戳" || draft.StampName != "" {
		t.Fatal("不能将参照地标作为明确的戳名")
	}
}

func TestExplicitCluesPreserveSubjects(t *testing.T) {
	orig := &agentDraft{Region: "鹤州", Keyword: "春湖", StampName: "春湖", StampKind: "文化日戳", Items: []agentItem{{StampName: "春湖（文化日戳）", Participant: "本人"}}}
	in := agentInput{Message: "这个戳在鹤州西区，地标是云塔，帮我再查一下", Previous: orig}
	var h conversationContext
	f, ref := h.prepare(&in)
	out := agentResponse{Intent: "create", Draft: &agentDraft{Region: "鹤州", Keyword: "西区"}}
	applyFollow(&out, in, f, ref)
	normalizeTarget(out.Draft, in)
	if out.Intent != "stamp" || out.Draft.OfficeArea != "西区" || out.Draft.Landmark != "云塔" || out.Draft.StampName != "春湖" || out.Draft.StampKind != "文化日戳" || orig.OfficeArea != "" {
		t.Fatalf("多项补充异常 %+v", out.Draft)
	}
	if parseFollow("在东区，在西区").field != "" {
		t.Fatal("冲突的线索不能静默覆盖")
	}
	if guideForTarget(&agentDraft{Region: "鹤州", OfficeArea: "青山路12 号"}, "春湖", "文化日戳") != nil {
		t.Fatal("不能外发私人门牌")
	}
}
