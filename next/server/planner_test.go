package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestNewCalendarAndPostalPlan(t *testing.T) {
	s := coreDemo(t)
	a := letterClient{t: t, server: s}
	a.login("admin", "Local1234!")
	foreign := letterClient{t: t, server: s}
	foreign.login("demo", "Demo1234!")
	today := letterToday()
	next := shiftDate(today, 1)
	plan := mailPlan{Day: today, Days: 4, Buffer: 1, Original: "原网点", Address: "样例区函寄路 7 号", Postal: "010001", Marks: []plannedMark{{Name: "云亭", Until: next}}}
	if x := plan.assess(""); x.Warning == "" || x.Last != shiftDate(today, -4) || x.Closed {
		t.Fatalf("应提示寄达时已过期 %+v", x)
	}
	if shiftDate("2026-12-29", 4) != "2027-01-02" || shiftDate("2028-02-28", 1) != "2028-02-29" {
		t.Fatal("跨年或闰日错误")
	}
	bad := letterSample()
	bad["mail_plan"] = plan
	a.call("POST", "letters", bad, 422, nil)
	a.call("GET", "letters?view=list", nil, 200, nil)
	d := letterSample()
	d["institution_name"] = "合成测试邮局"
	d["address"] = plan.Address
	d["postal_code"] = plan.Postal
	d["mail_plan"] = plan
	var first letterRecord
	a.call("POST", "letters", d, 201, &first)
	if first.ID == 0 {
		t.Fatal("创建失败")
	}
	api := fmt.Sprintf("mail-plan?id=%d", first.ID)
	var got struct {
		Plan     *mailPlan `json:"plan"`
		Revision int64     `json:"revision"`
		Version  int       `json:"letter_revision"`
	}
	a.call("GET", api, nil, 200, &got)
	if got.Plan == nil || got.Revision != 1 || got.Plan.Days != 4 || got.Plan.Postal != "010001" || got.Plan.Original != "原网点" {
		t.Fatalf("计划未恢复 %+v", got)
	}
	foreign.call("GET", api, nil, 422, nil)
	expired := plan
	expired.Day = shiftDate(next, 1)
	a.call("PUT", api, letterBody{"letter_revision": got.Version, "revision": 1, "plan": expired}, 422, nil)
	plan.Address = "另一个样例路 7 号"
	plan.Days = 1
	input := letterBody{"letter_revision": got.Version, "revision": 1, "plan": plan}
	a.call("PUT", api, input, 200, &got)
	a.call("PUT", api, input, 409, nil)
	var loaded letterRecord
	a.call("GET", fmt.Sprintf("letters?id=%d", first.ID), nil, 200, &loaded)
	if loaded.Address != plan.Address || got.Revision != 2 {
		t.Fatal("印刷地址与计划不一致")
	}
	other := letterSample()
	other["institution_name"] = "合成测试邮局"
	other["address"] = plan.Address
	other["postal_code"] = plan.Postal
	a.call("POST", "letters", other, 201, nil)
	separate := letterSample()
	separate["institution_name"] = "合成测试邮局"
	separate["address"] = plan.Address
	separate["postal_code"] = plan.Postal
	separate["notes"] = "暂缓，不合寄"
	a.call("POST", "letters", separate, 201, nil)
	var p struct {
		Events []calendarItem  `json:"events"`
		Groups []suggestedPair `json:"suggestions"`
	}
	a.call("GET", "agenda?month="+today[:7], nil, 200, &p)
	if len(p.Events) == 0 || len(p.Groups) != 1 || len(p.Groups[0].IDs) != 2 {
		t.Fatalf("同局合寄不正确 %+v", p)
	}
	a.call("GET", "agenda?month=2026-13", nil, 422, nil)
	a.call("PUT", api, letterBody{"letter_revision": got.Version, "revision": 2, "clear": true}, 200, &got)
	if got.Plan != nil {
		t.Fatal("清除失败")
	}
}
func TestSeparateMailAddress(t *testing.T) {
	p := parseMail("可函寄，函寄地址：浙江省杭州市临平区示例路15号，邮编：001231。")
	if p == nil || p.Address != "浙江省杭州市临平区示例路15号" || p.Postal != "001231" {
		t.Fatalf("地址提取失败 %+v", p)
	}
	other := parseMail("可函寄，函寄地址：浙江省杭州市模拟路8号。")
	if x := mergeMail(p, other); !x.AddressConflict || x.Address != "" {
		t.Fatal("地址冲突未处理")
	}
	for _, s := range []string{"可函寄，实际地址待核。", "寄至任意街", "函寄地址：样例市测试路某小区1栋103室", "来函地址：样例市环城街13812345678"} {
		if q := parseMail(s); q != nil && q.Address != "" {
			t.Fatal("非公开机构地址进入建议")
		}
	}
}
func TestBatchImportProgress(t *testing.T) {
	s := coreDemo(t)
	a := letterClient{t: t, server: s}
	a.login("admin", "Local1234!")
	var r struct {
		Entries []bookEntry `json:"entries"`
	}
	a.call("POST", "agent/import", letterBody{"region": "样例市", "text": "东风邮政支局启用“湖水”“飞鸟”风景日戳，有效至2031年2月5日。西林邮政所启用“驿站”文化日戳，有效至2032年1月1日。"}, 200, &r)
	if len(r.Entries) != 3 || r.Entries[0].Office != "东风邮政支局" || r.Entries[1].Until != "2031-02-05" || r.Entries[2].Until != "2032-01-01" || r.Entries[2].Office != "西林邮政所" {
		t.Fatalf("多局多戳串行 %+v", r)
	}
	input := letterBody{"entries": r.Entries, "confirmed": true}
	var got map[string]any
	a.call("POST", "stamp-book/batch", input, 200, &got)
	if got["saved"] != float64(3) {
		t.Fatal("批量导入不完整")
	}
	a.call("POST", "stamp-book/batch", input, 200, &got)
	if got["skipped"] != float64(3) {
		t.Fatal("幂等跳过失败")
	}
	var first letterRecord
	d := letterSample()
	d["institution_name"] = "东风邮政支局"
	d["requested_postmark"] = "湖水（风景日戳）"
	d["address"] = "样例市测试路"
	a.call("POST", "letters", d, 201, &first)
	getState := func() string {
		var v struct {
			Records []journalRow `json:"records"`
		}
		a.call("GET", "stamp-book", nil, 200, &v)
		for _, row := range v.Records {
			if row.Progress != nil && row.Progress.ID == first.ID {
				return row.Progress.State
			}
		}
		return ""
	}
	if getState() != "planned" {
		t.Fatal("待寄状态未联动")
	}
	db, _ := demoLetters(s.backgroundContext(t.Context()))
	change := func(fields string) {
		if _, e := db.Exec("UPDATE postmark_letters SET "+fields+" WHERE id=?", first.ID); e != nil {
			t.Fatal(e)
		}
	}
	change("sent_date='" + letterToday() + "'")
	if getState() != "sent" {
		t.Fatal("已寄未联动")
	}
	change("returned_date='" + letterToday() + "'")
	if getState() != "received" {
		t.Fatal("回信不代表已盖到")
	}
	a.call("PUT", fmt.Sprintf("letter-notes?id=%d", first.ID), letterBody{"letter_revision": first.Revision, "outcome": noteOutcome{Result: "complete"}}, 200, nil)
	if getState() != "got" {
		t.Fatal("完整反馈未联动")
	}
}
func TestWatchSearchLimits(t *testing.T) {
	s := coreDemo(t)
	a := letterClient{t: t, server: s}
	a.login("admin", "Local1234!")
	var calls int
	fetch := func(c *RequestContext, cfg agentConfig, prompt, query string) (guideNative, error) {
		calls++
		if strings.Contains(query, "私有笔记") || !strings.Contains(query, "公告") {
			t.Fatalf("非公开词进入检索 %s", query)
		}
		return guideNative{}, nil
	}
	ctx := context.Background()
	run := func() {
		if err := s.runWatch(ctx, fetch); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if calls != 0 {
		t.Fatal("默认不联网")
	}
	req := letterBody{"enabled": true, "hour": 0, "daily_limit": 1, "interval_days": 1, "consent": false, "current_password": "Local1234!"}
	a.call("PUT", "search-schedule", req, 422, nil)
	req["consent"] = true
	a.call("PUT", "search-schedule", req, 200, nil)
	for _, region := range []string{"杭州市", "太原市"} {
		a.call("POST", "stamp-book", letterBody{"entry": bookEntry{Type: "area", Region: region, Online: true, Note: "私有笔记"}}, 200, nil)
	}
	a.call("POST", "stamp-book", letterBody{"entry": bookEntry{Type: "area", Region: "测试路13812345678", Online: true}}, 422, nil)
	run()
	run()
	if calls != 1 {
		t.Fatal("未按日限额", calls)
	}
	req["revision"] = 1
	req["enabled"] = false
	a.call("PUT", "search-schedule", req, 200, nil)
	run()
	if calls != 1 {
		t.Fatal("关闭后仍在查询")
	}
}
func TestBatchFeeReconcile(t *testing.T) {
	s := coreDemo(t)
	a := letterClient{t: t, server: s}
	a.login("admin", "Local1234!")
	db, _ := demoLetters(s.backgroundContext(t.Context()))
	for _, q := range []string{
		"INSERT INTO postmark_dispatch_batches(id,batch_no,participant_id,display_name,return_address,status,public_token) VALUES(5,'BATCH-5','test','合成','测试地址','draft','token-test')",
		"UPDATE postmark_units SET origin_status='received',received_date='2025-01-01' WHERE member_id IS NOT NULL",
		"INSERT INTO postmark_dispatch_entries(unit_id,batch_id) SELECT id,5 FROM postmark_units WHERE member_id IS NOT NULL AND letter_id<=2",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	endpoint := "batch-fees?id=5"
	var result struct {
		Cost dispatchCost `json:"cost"`
		Rev  int          `json:"revision"`
	}
	in := letterBody{"total": 301, "rule": "equal", "batch_revision": 1}
	a.call("PUT", endpoint, in, 200, &result)
	if result.Rev != 1 || len(result.Cost.Parts) != 2 || result.Cost.Parts[0].Amount != 151 || result.Cost.Parts[1].Amount != 150 {
		t.Fatalf("分摊错误 %#v", result)
	}
	a.call("PUT", endpoint, in, 409, nil)
	in["revision"] = 1
	in["rule"] = "manual"
	in["manual"] = map[string]int{"1": 100, "2": 200}
	a.call("PUT", endpoint, in, 422, nil)
	in["manual"] = map[string]int{"1": 100, "2": 201}
	a.call("PUT", endpoint, in, 200, &result)
	var d map[string]any
	a.call("GET", "letter-notes?id=1", nil, 200, &d)
	if d["linked_total"] != float64(100) {
		t.Fatal("第一封信未联动", d)
	}
	a.call("GET", "letter-notes?id=2", nil, 200, &d)
	if d["linked_total"] != float64(201) {
		t.Fatal("第二封信未联动")
	}
	a.call("PUT", "dispatch?id=5", letterBody{"action": "cancel", "revision": 1}, 200, nil)
	a.call("GET", "letter-notes?id=1", nil, 200, &d)
	if d["linked_total"] != float64(0) {
		t.Fatal("撤销装包未解除费用")
	}
}
