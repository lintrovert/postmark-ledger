package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAgentStampOfficeAndLetter(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, true)
	for _, text := range []string{"我要求两个南昌八一起义纪念馆的风景戳 帮我查一下邮局的地址 生成两个明信片 和求戳信", "我要两个南昌八一起义纪念馆的风景戳，查邮局地址，生成两张明信片和求戳信"} {
		a := agentMessageTest(t, s, cookie, agentInput{Message: text})
		d := a.Draft
		if d == nil || d.Region != "南昌" || d.Keyword != "八一起义纪念馆" || d.Nearby || d.Total == nil || *d.Total != 2 || len(d.Items) != 1 || d.Items[0].Participant != "本人" || d.Items[0].Name != "明信片" || !strings.Contains(d.Items[0].StampName, "八一起义纪念馆") || agentAmount(d.Items[0].Quantity) != "2" {
			t.Fatalf("整句归纳错误 %+v %+v", d, a.Warnings)
		}
		if len(a.Candidates) != 1 || a.Candidates[0].Name != "广场邮政支局" || a.Candidates[0].Postal != "330003" || !strings.Contains(a.Candidates[0].Address, "孺子路36号") || a.Candidates[0].Distance != nil || a.Guide == nil || !strings.Contains(a.Guide.SearchURL, "xiaohongshu.com") {
			t.Fatalf("盖戳网点线索异常 %+v", a.Candidates)
		}
		fix := agentMessageTest(t, s, cookie, agentInput{Message: "在广场支局", Previous: d})
		if len(fix.Candidates) != 1 || fix.Draft.OfficeHint != "广场邮政支局" || len(fix.Draft.Items) != 1 {
			t.Fatal("网点简称没有解析")
		}
		more := agentMessageTest(t, s, cookie, agentInput{Message: "风景戳再加两张", Previous: fix.Draft})
		if more.Draft.Total == nil || *more.Draft.Total != 4 || more.Draft.OfficeHint != "广场邮政支局" {
			t.Fatalf("追加丢失要求 %+v", more.Draft)
		}
	}
	a := agentMessageTest(t, s, cookie, agentInput{Message: "帮我查南昌八一起义纪念馆的文化日戳在哪里盖"})
	if len(a.Candidates) > 0 {
		t.Fatal("将风景日戳的线索用于其他类别")
	}
}
func TestAgentHistoryAndPlaces(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	owner := agentSignIn(t, s, true)
	other := agentSignIn(t, s, false)
	room := strings.Repeat("1", 32)
	for _, tt := range []struct{ word, region, point string }{{"我要一枚杭州西湖的风景戳，内含两张明信片", "杭州", "西湖"}, {"我求一个沧州市铁狮子的文化日戳 内含两张明信片", "沧州市", "铁狮子"}, {"我要一个婺源县篁岭的风景戳 内含两张明信片", "婺源县", "篁岭"}} {
		a := agentMessageTest(t, s, owner, agentInput{Message: tt.word, Conversation: room})
		d := a.Draft
		if d == nil || d.Keyword != tt.point || d.Region != tt.region || len(d.Items) != 1 || d.Items[0].Participant != "本人" || d.Total == nil || *d.Total != 2 || d.StampCount == nil || *d.StampCount != 1 || a.Guide == nil {
			t.Fatalf("地点或数量错误 %+v %v", d, a.Warnings)
		}
		split := agentMessageTest(t, s, owner, agentInput{Message: "其余备用", Previous: d})
		if split.Draft == nil || len(split.Draft.Items) != 2 || split.Draft.Items[1].StampName != "备用（不盖戳）" || *split.Draft.Total != 2 {
			t.Fatal("备用数量有误")
		}
	}
	if strings.Contains(agentCall(t, s, other, "GET", "/api/agent/history?conversation="+room, nil, 200).Body.String(), "西湖") {
		t.Fatal("越权读取历史")
	}
	agentCall(t, s, other, "DELETE", "/api/agent/history?conversation="+room, nil, 200)
	if !strings.Contains(agentCall(t, s, owner, "GET", "/api/agent/history?conversation="+room, nil, 200).Body.String(), "西湖") {
		t.Fatal("跨账号删除历史")
	}
	agentCall(t, s, owner, "DELETE", "/api/agent/history?conversation="+room, nil, 200)
	if strings.Contains(agentCall(t, s, owner, "GET", "/api/agent/history", nil, 200).Body.String(), "篁岭") {
		t.Fatal("历史删除失败")
	}
}
func TestLookupThenAddItems(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, true)
	result := agentMessageTest(t, s, cookie, agentInput{Message: "杭州西湖风景戳"})
	if result.Intent != "stamp" || result.Guide == nil || result.Guide.Keyword != "西湖" {
		t.Fatal("只说戳名没有直接查戳")
	}
	d := agentDraft{Region: "杭州", Keyword: "西湖", Items: []agentItem{{Participant: "本人", StampName: "西湖（风景日戳）"}}}
	more := agentMessageTest(t, s, cookie, agentInput{Previous: &d, Message: "用两张明信片"})
	if more.Draft == nil || more.Draft.Keyword != "西湖" || len(more.Draft.Items) != 1 || more.Draft.Items[0].Name != "明信片" || *more.Draft.Items[0].Quantity != 2 {
		t.Fatal("查戳后追加载体失败")
	}
}
func checkAutoGuide(t *testing.T, s *Server, admin *http.Cookie) {
	t.Helper()
	t.Setenv("POSTMARK_SEARCH_PROVIDER", "bailian")
	t.Setenv("POSTMARK_AI_PROVIDER", "deepseek")
	t.Setenv("POSTMARK_DEEPSEEK_KEY", "synthetic-chat-only")
	t.Setenv("POSTMARK_BAILIAN_KEY", "synthetic-search-only")
	t.Setenv("POSTMARK_AI_ENABLED", "0")
	t.Setenv("POSTMARK_AI_URL", "")
	old := agentTransport
	defer func() { agentTransport = old }()
	calls := 0
	agentTransport = agentRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(r.Body)
		if r.URL.String() != agentNativeURL || r.Header.Get("Authorization") != "Bearer synthetic-search-only" || !strings.Contains(string(raw), "杭州 西湖 风景日戳") || agentHas(string(raw), "测试甲", "改成", "先别寄回", "明信片", "synthetic-chat-only") {
			t.Fatal("检索服务、查询词或隐私边界错误")
		}
		var data guideNative
		data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[]}`}, "stop"}}
		data.Output.SearchInfo.Results = []guideSource{{1, "西湖风景日戳", "https://www.xiaohongshu.com/explore/0123456789abcdef01234567"}}
		body, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	first := agentMessageTest(t, s, admin, agentInput{Message: "我要两张明信片去杭州西湖，盖风景戳，先别寄回"})
	if first.SearchStatus != "web" || len(first.Sources) != 1 || calls != 1 {
		t.Fatalf("收到需求后未执行自动搜索 %s %d %d", first.SearchStatus, len(first.Sources), calls)
	}
	second := agentMessageTest(t, s, admin, agentInput{Message: "风景戳再加两张", Previous: first.Draft})
	if second.SearchStatus != "cached" || calls != 1 {
		t.Fatal("仅变动数量时重复检索")
	}
	agentMessageTest(t, s, admin, agentInput{Review: first.Draft})
	if calls != 1 {
		t.Fatal("建单确认触发检索")
	}
	t.Setenv("POSTMARK_SEARCH_PROVIDER", "off")
}
