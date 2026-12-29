package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestJournalIsolationAndEvidence(t *testing.T) {
	s := coreDemo(t)
	owner := coreLogin(t, s, "admin", "Local1234!")
	member := coreLogin(t, s, "demo", "Demo1234!")
	today := letterToday()
	request := `{"entry":{"type":"wish","office":"东湖邮政支局","stamp_name":"江湾春晓","stamp_kind":"风景日戳","state":"wanted","remind_days":7,"valid_until":"` + today + `"}}`
	if s.Demo == false {
		t.Fatal("只可用于演示库")
	}
	info, _ := coreRequest(t, s, owner, "POST", "/api/stamp-book", request, 200)
	coreRequest(t, s, owner, "POST", "/api/stamp-book", request, 409)
	mine, _ := coreRequest(t, s, owner, "GET", "/api/stamp-book", "", 200)
	other, _ := coreRequest(t, s, member, "GET", "/api/stamp-book", "", 200)
	if len(other["records"].([]any)) != 0 || len(mine["alerts"].([]any)) != 1 {
		t.Fatal("收藏隔离或到期提醒失败")
	}
	req := `{"key":"` + info["key"].(string) + `","revision":1}`
	coreRequest(t, s, member, "DELETE", "/api/stamp-book", req, 409)
	coreRequest(t, s, owner, "DELETE", "/api/stamp-book", req, 200)
	coreRequest(t, s, owner, "POST", "/api/stamp-book", `{"entry":{"type":"branch","office":"东湖邮政支局"}}`, 200)
	db, e := atlasDB(s.backgroundContext(context.Background()))
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"pending", "approved"} {
		_, e = db.Exec("INSERT INTO postmark_atlas_shared(id,province,city,district,office_name,stamp_name,stamp_kind,updated_at,visibility) VALUES(?,?,?,?,?,?,?,?,?)", v, "江西省", "南昌市", "东湖区", "东湖邮政支局", v, "风景日戳", dbTime(time.Now().Add(5*time.Second)), v)
		if e != nil {
			t.Fatal(e)
		}
	}
	mine, _ = coreRequest(t, s, owner, "GET", "/api/stamp-book", "", 200)
	b, _ := json.Marshal(mine["alerts"])
	if !strings.Contains(string(b), "approved") || strings.Contains(string(b), "pending") {
		t.Fatalf("审核可见范围 %s", b)
	}
	coreRequest(t, s, owner, "POST", "/api/agent/import", `{"link":"https://127.0.0.1/absent"}`, 422)
	r, _ := coreRequest(t, s, owner, "POST", "/api/agent/import", `{"text":"杭州市，湖滨邮政所启用“江湾春晓”风景日戳，可函寄。","link":"https://www.xiaohongshu.com/explore/1234567890abcdef12345678?token=hidden"}`, 200)
	entry := r["entry"].(map[string]any)
	if entry["stamp_name"] != "江湾春晓" || strings.Contains(entry["source_url"].(string), "hidden") {
		t.Fatalf("攻略提取失败 %+v", entry)
	}
	coreRequest(t, s, owner, "POST", "/api/agent/import", `{"text":"电话 13800000000","use_model":true}`, 422)
	coreRequest(t, s, member, "POST", "/api/agent/search-test", `{}`, 403)
	coreRequest(t, s, owner, "POST", "/api/agent/search-test", `{"search_model":"qwen-flash","confirm":true}`, 200)
}
func TestPersonalReceiptsAndFees(t *testing.T) {
	s := coreDemo(t)
	owner := coreLogin(t, s, "admin", "Local1234!")
	coreRequest(t, s, owner, "POST", "/api/receipt-match", `{}`, 422)
	got, _ := coreRequest(t, s, owner, "POST", "/api/receipt-match", `{"place":"北湖","count":4}`, 200)
	rows := got["rows"].([]any)
	raw, _ := json.Marshal(rows)
	if len(rows) != 1 || strings.Contains(string(raw), "token") || !strings.Contains(string(raw), "件数") {
		t.Fatalf("候选或冲突提示错误 %s", raw)
	}
	data, _ := coreRequest(t, s, owner, "GET", "/api/letter-pool?letter_id=1", "", 200)
	rev := data["letter"].(map[string]any)["revision"]
	path := "/api/letter-notes?id=1"
	req := map[string]any{"letter_revision": rev, "fees": map[string]any{"rule": "equal", "outbound": 100, "return": 1, "forward": 200}}
	in, _ := json.Marshal(req)
	answer, _ := coreRequest(t, s, owner, "PUT", path, string(in), 200)
	coreRequest(t, s, owner, "PUT", path, string(in), 409)
	parts := answer["shares"].([]any)
	if len(parts) != 2 || parts[0].(map[string]any)["amount"] != float64(151) || parts[1].(map[string]any)["amount"] != float64(150) {
		t.Fatalf("分摊不平 %+v", parts)
	}
	delete(req, "fees")
	req["outcome"] = noteOutcome{Result: "complete"}
	in, _ = json.Marshal(req)
	coreRequest(t, s, owner, "PUT", path, string(in), 200)
	stats, _ := coreRequest(t, s, owner, "GET", "/api/office-stats?q=湖滨", "", 200)
	result := stats["rows"].([]any)[0].(map[string]any)
	if result["success"] != float64(1) || result["median_days"] != float64(10) || result["rated"] != float64(1) {
		t.Fatal(result)
	}
	p := &letterPool{Items: []letterItem{{Quantity: 3}}, Members: []letterMember{{ID: 1, Allocations: []letterAllocation{{Quantity: 2}}}}}
	parts2, e := feeShares(p, feeInput{Rule: "units", Out: 100})
	if e != nil || parts2[0].Amount != 33 || parts2[1].Amount != 67 {
		t.Fatal("件数分摊失败")
	}
	if _, e = feeShares(p, feeInput{Rule: "manual", Out: 100, Manual: map[string]int64{"1": 50, "self": 49}}); e == nil {
		t.Fatal("未检测到尾差")
	}
}
func TestBuiltinTrackingOptIn(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	path := "/api/tracking-settings"
	coreRequest(t, s, admin, "PUT", path, `{"provider":"51tracking","interval_minutes":30,"auto_enabled":true}`, 200)
	if err := s.trackingCycle(context.Background()); err != nil || s.trackingHealth().Last != 0 {
		t.Fatal("外部模式不应运行")
	}
	coreRequest(t, s, admin, "PUT", path, `{"provider":"51tracking","interval_minutes":30,"auto_enabled":true,"internal_scheduler":true}`, 200)
	if err := s.trackingCycle(context.Background()); err != nil || s.trackingHealth().Success != 2 {
		t.Fatalf("自动查询失败 %v %+v", err, s.trackingHealth())
	}
	if err := s.trackingCycle(context.Background()); err != nil || s.trackingHealth().Success != 0 {
		t.Fatal("重复调用物流接口")
	}
}

func TestControlledImport(t *testing.T) {
	for _, src := range []string{"https://127.0.0.1/a", "https://example.test", "https://xhslink.com/a/Ab123456", "https://www.xiaohongshu.com/explore/1234567890abcdef12345678?token=demo", "https://www.chinapost.com.cn/admin", "https://www.chinapost.com.cn./cn/report/2605/1234-1.html"} {
		if _, ok := importSource(src); ok {
			t.Fatal("不支持的读取地址", src)
		}
	}
	for _, src := range []string{"https://www.chinapost.com.cn/cn/report/2605/1234-1.html", "https://www.xiaohongshu.com/explore/1234567890abcdef12345678"} {
		if _, ok := importSource(src); !ok {
			t.Fatal("合法出处不能读取", src)
		}
	}
	s := coreDemo(t)
	owner := coreLogin(t, s, "admin", "Local1234!")
	coreRequest(t, s, owner, "POST", "/api/agent/import", `{"link":"https://www.xiaohongshu.com/explore/1234567890abcdef12345678","read_public":true,"use_model":true}`, 422)
}
