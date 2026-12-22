package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPrintLetterWording(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, true)
	agentCall(t, s, cookie, "POST", "/api/agent/letter", map[string]string{"style": "polite"}, 200)
	agentCall(t, s, cookie, "POST", "/api/agent/letter", map[string]string{"style": "私人称呼"}, 422)
	okText := letterWording{"您好！因喜欢集邮，特来信求戳，感谢您的帮助！", "您好！烦请加盖邮戳，谢谢！", "祝您工作顺利！"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if agentHas(string(body), "南昌", "个人电话", "滕王阁", "明信片", "PM-", "@example") {
			t.Error("传输了订单内容")
		}
		v := okText
		if r.URL.Path == "/bad" {
			v.Short = "请在九张戳卡上各盖一枚风景戳。"
		}
		text, _ := json.Marshal(v)
		json.NewEncoder(w).Encode(map[string]any{"choices": []agentChoice{{agentMessage{"assistant", string(text)}, "stop"}}})
	}))
	defer server.Close()
	cfg := agentConfig{Model: "qwen-flash", URL: server.URL, Key: "synthetic", Timeout: 5, Enabled: true}
	if text, err := agentLetterWording(context.Background(), cfg); err != nil || text != okText {
		t.Fatalf("求戳信生成失败 %v", err)
	}
	cfg.URL += "/bad"
	if _, err := agentLetterWording(context.Background(), cfg); err == nil {
		t.Fatal("模型不得改写数量或戳种")
	}
}

func TestPrintShortNumbersAndCombinedKinds(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, true)
	for _, v := range []string{"普通+风景", "普通日戳＋风景日戳", "文化日戳", "文化戳"} {
		d := agentMessageTest(t, s, cookie, agentInput{Message: "帮我寄一张明信片去南昌滕王阁，盖" + v}).Draft
		if d == nil || len(d.Items) != 1 || d.Items[0].Quantity == nil || *d.Items[0].Quantity != 1 || d.Items[0].StampName == "" {
			t.Fatalf("类别解析错误 %s %+v", v, d)
		}
		if agentHas(v, "风景") && d.Items[0].StampName != "普通日戳＋风景日戳" {
			t.Fatal("同件多戳被拆开", d.Items[0])
		}
	}
	guide := agentMessageTest(t, s, cookie, agentInput{Message: "南昌滕王阁的文化日戳去哪盖？"})
	if guide.Guide == nil || guide.Guide.StampKind != "文化日戳" || len(guide.Sources) != 0 {
		t.Fatalf("文化日戳引用了不适用的风景戳攻略 %+v", guide.Guide)
	}
	resp := agentMessageTest(t, s, cookie, agentInput{Message: "检查 PM-000003"})
	if len(resp.Letters) != 1 || resp.Letters[0].ID != 3 {
		t.Fatalf("短号查找失败 %+v", resp)
	}
	again := agentMessageTest(t, s, cookie, agentInput{Message: "检查 " + resp.Letters[0].LetterNo})
	if len(again.Letters) != 1 || again.Letters[0].ID != 3 {
		t.Fatal("原单号查询失败")
	}
	for _, bad := range []string{"PM-000000", "PC--00001", "PM-123", "PM-0000003", "RT-000003", "U-000003"} {
		if _, id := shortLookup(bad); id != 0 {
			t.Errorf("错误的短号被接受 %s", bad)
		}
	}
}
