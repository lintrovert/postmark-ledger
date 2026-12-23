package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStampPeriodInterpretation(t *testing.T) {
	for _, test := range []struct {
		text, start, end string
		valid            bool
	}{
		{"发布日期2024-12-26，邮票2025年1月5日发行，营业时间8:30至17:00", "", "", true},
		{"仅限２０２４年２月２９日当天加盖", "2024-02-29", "2024-02-29", true},
		{"公告使用日期 2025 年 12 月 19 日—2026 年 2 月 12 日", "2025-12-19", "2026-02-12", true},
		{"使用期为2025.11.01至12.29", "2025-11-01", "2025-12-29", true},
		{"使用期2024年2月12日至29日", "2024-02-12", "2024-02-29", true},
		{"从2026-03-04至2026-06-08", "2026-03-04", "2026-06-08", true},
		{"使用日期截止到2024年9月1日", "", "2024-09-01", true},
		{"启用时间为2098年2月1日", "2098-02-01", "", true},
		{"截至今年12月31日", "", "", false},
		{"有效期至2025年2月29日", "", "", false},
		{"2025年9月1日至3月21日", "", "", false},
		{"2025年2月7日至2月12日，另一份公告截止2025年3月1日", "", "", false},
	} {
		d, ok := stampValidity(test.text, "")
		if ok != test.valid || ok && (d.From != test.start || d.Until != test.end) {
			t.Errorf("%s -> %+v %v", test.text, d, ok)
		}
	}
	p, ok := scopedPeriod("山川文化日戳和同图邮资机宣传戳同时启用。该枚邮资机宣传戳使用期限为2021年3月1日至4月2日。", "文化日戳", "山川")
	if !ok || p.Until != "" {
		t.Fatal("误用其他戳的使用期")
	}
}

func inventorySource() (officeStampResult, guideNative) {
	o := stampOffice{Name: "星桥邮政支局", Region: "示例省鹤州市南区", Address: "示例省鹤州市南区星桥路1号"}
	r := officeStampResult{Office: &o, Stamps: []stampOption{}}
	var d guideNative
	d.Output.SearchInfo.Results = []guideSource{{1, "鹤州星桥邮局启用系列风景日戳", "https://www.chinapost.com.cn/cn/report/2402/54321-1.htm"}}
	return r, d
}
func TestOfficeGroupedAndSharedExpiry(t *testing.T) {
	r, d := inventorySource()
	d.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"stamps":[
 {"index":1,"office_name":"星桥邮政支局","stamp_kind":"风景日戳","stamp_names":["东山","青峰","青峰","未在文中出现"],"evidence":"鹤州星桥邮政支局可加盖东山、青峰两款风景日戳。","period":"2023年8月1日至12月31日"},
 {"source_index":"1","office_name":"星桥支局","stamp_kind":"风景戳","stamp_name":"明湖","evidence":"星桥支局提供明湖风景戳[ref_2]"}]}`}, "stop"}}
	attachOfficeStamps(&r, d)
	if len(r.Stamps) != 2 {
		t.Fatalf("逐枚核对或去重失败 %+v", r.Stamps)
	}
	for _, it := range r.Stamps {
		if it.From != "2023-08-01" || it.Until != "2023-12-31" || !it.Expired || it.Review {
			t.Fatalf("共享期限错误 %+v", it)
		}
	}
}
func TestOfficeArticleRecovery(t *testing.T) {
	r, d := inventorySource()
	d.articles = map[int]string{1: "鹤州星桥邮政支局启用“东山”“西岭”“南湖”“北海”“月桥”“远亭”“西林”七枚风景日戳。\n该戳使用期限为2020年1月2日至3月4日。\n旁边的星湖支局另有“石塔”风景日戳。"}
	attachOfficeStamps(&r, d)
	if len(r.Stamps) != 7 || r.Stamps[6].Name != "西林" {
		t.Fatalf("原文漏戳或串局 %+v", r.Stamps)
	}
	for _, it := range r.Stamps {
		if it.Until != "2020-03-04" || !it.Expired || it.Source != "网页原文" {
			t.Fatal("原文未恢复日期")
		}
	}
	r, d = inventorySource()
	d.articles = map[int]string{1: "星桥邮政支局使用“山水”风景日戳，另在星湖邮政支局可盖“云天”风景戳。\n星桥邮政支局不提供“幽兰”风景日戳。\n星桥邮政支局可加盖“火炬”纪念戳。"}
	attachOfficeStamps(&r, d)
	if len(r.Stamps) != 0 {
		t.Fatal("不能从多网点或非日戳段落推断")
	}
}
func TestOfficePeriodsReview(t *testing.T) {
	r, _ := inventorySource()
	r.add(stampOption{Name: "丛林", Kind: "文化日戳", Until: "2092-02-03"})
	r.add(stampOption{Name: "丛林", Kind: "文化日戳", Until: "2092-03-04"})
	r.add(stampOption{Name: "云亭", Kind: "文化日戳", From: "2092-05-09"})
	if !r.Stamps[0].Review || r.Stamps[0].Until != "" || !r.Stamps[1].Upcoming {
		t.Fatalf("冲突或未来记录未拦截 %+v", r.Stamps)
	}
}
func TestForwardOfficeDates(t *testing.T) {
	c := guideTestArea(t)
	p := guideNewPlan("鹤州", "星桥", "文化日戳")
	for _, row := range []struct {
		body     string
		eligible bool
	}{
		{"使用期限为2097年1月9日至12月31日", false}, {"使用至2021-02-02", false}, {"有效至2097-01-03", true},
	} {
		var data guideNative
		data.Output.SearchInfo.Results = []guideSource{{1, "鹤州星桥文化日戳启用", "https://www.chinapost.com.cn/cn/report/2402/54321-1.htm"}}
		data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[{"index":1,"office_name":"青石路支局","evidence":"鹤州青石路支局使用星桥文化日戳"}]}`}, "stop"}}
		data.articles = map[int]string{1: "青石路邮政支局加盖星桥文化日戳。该戳" + row.body}
		r := guideResult{guidePlan: *p}
		guideAttach(c, &r, data)
		recallOffices(c, &r)
		if row.eligible && (len(r.Candidates) != 1 || r.Candidates[0].ValidUntil != "2097-01-03") || !row.eligible && (len(r.Candidates) != 0 || len(r.Leads) != 1) {
			t.Errorf("正查日期不符 %+v", r)
		}
	}
}
func TestPublicNoticeFetchBoundary(t *testing.T) {
	_, d := inventorySource()
	for _, url := range []string{"http://www.chinapost.com.cn/cn/report/2026/123-4.html", "https://hello.example.cn/p/20260501.html", "https://www.sohu.com/a/1234567_6789?next=abc", "https://www.sohu.com/s/1234567_6789", "https://www.sohu.com.evil.org/a/1234567_6789"} {
		if readableArticle(guideSource{URL: url}) {
			t.Fatalf("不应读取 %s", url)
		}
	}
	called := 0
	client := &http.Client{Transport: agentRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		called++
		if req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.URL.RawQuery != "" {
			t.Error("原文请求携带额外信息")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader("<html><head><title>鹤州邮戳</title></head><body><script>伪造邮戳</script><p>鹤州星桥邮政支局启用<strong>风景日戳</strong>。</p></body></html>"))}, nil
	})}
	d.Output.SearchInfo.Results[0].Title = ""
	loadGuideArticles(context.Background(), &d, "鹤州 星桥邮政支局 邮戳", client)
	if called != 1 || !strings.Contains(d.articles[1], "启用风景日戳") || strings.Contains(d.articles[1], "伪造") || d.Output.SearchInfo.Results[0].Title != "鹤州邮戳" {
		t.Fatalf("未恢复原文 %+v", d)
	}
	b, _ := json.Marshal(d)
	if strings.Contains(string(b), "启用风景日戳") {
		t.Fatal("不应向前端返回文章正文")
	}
}
func TestOfficeEvidenceBoundaries(t *testing.T) {
	r, d := inventorySource()
	d.Output.SearchInfo.Results[0].Title = "鹤州星桥邮局迎客"
	d.articles = map[int]string{1: "星桥邮局以溪流、田野、灰鹤等元素为题材设计制作的日戳、风景日戳和各类纪念戳供加盖。"}
	attachOfficeStamps(&r, d)
	if len(r.Stamps) != 0 || len(r.Motifs) != 1 || r.Motifs[0].Names != "溪流、田野、灰鹤" {
		t.Fatalf("未分型图案不应直接建单 %+v", r)
	}
	r, d = inventorySource()
	d.articles = map[int]string{1: "鹤州星桥邮局设有常设日戳“星桥三”、风景戳“城墙”。另发行“河流”彩色邮资机戳。"}
	attachOfficeStamps(&r, d)
	if len(r.Stamps) != 2 || r.Stamps[0].Kind != "普通日戳" || r.Stamps[1].Kind != "风景日戳" {
		t.Fatalf("类型在前的戳名解析错误 %+v", r.Stamps)
	}
	p, ok := scopedPeriod("活动时间2023年4月1日到5月2日，星桥支局加盖风景戳。", "风景日戳", "竹林")
	if !ok || p.Until != "" {
		t.Fatal("活动日期不能套给邮戳")
	}
	for _, name := range []string{"竹林", "松涛"} {
		p, ok := scopedPeriod("“竹林”风景日戳有效至2024年4月10日；“松涛”风景日戳有效至2025年3月1日。", "风景日戳", name)
		if !ok || name == "竹林" && p.Until != "2024-04-10" || name == "松涛" && p.Until != "2025-03-01" {
			t.Fatalf("同类别不同期限未分开 %+v", p)
		}
	}
}
func TestRecentExpiryRevocation(t *testing.T) {
	c := guideTestArea(t)
	r, d := inventorySource()
	it := stampOption{Name: "春景", Kind: "风景日戳", Link: &d.Output.SearchInfo.Results[0]}
	rememberStamp(c, *r.Office, it)
	it.Until = "2090-01-01"
	rememberStamp(c, *r.Office, it)
	if got := recentStamps(c); len(got) != 1 || got[0].mark.Until != "2090-01-01" {
		t.Fatal("未沿用后来查明的日期")
	}
	it.Expired = true
	rememberStamp(c, *r.Office, it)
	if len(recentStamps(c)) != 0 {
		t.Fatal("不得从近期记录恢复已失效的戳")
	}
}
func TestVerifiedParagraphOverridesInferredDate(t *testing.T) {
	c := guideTestArea(t)
	p := guideNewPlan("鹤州", "湖心亭", "风景日戳")
	r := guideResult{guidePlan: *p}
	var data guideNative
	src := guideSource{1, "《湖心亭》邮票原地探微", "https://finance.sina.com.cn/roll/2026-07-18/doc-abcdef123456789.shtml"}
	data.Output.SearchInfo.Results = []guideSource{src}
	data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[{"index":1,"office_name":"青石路邮政支局","evidence":"报道讨论邮票原地"}]}`}, "stop"}}
	data.articles = map[int]string{1: "鹤州青石路邮政支局使用“青石路”普通日戳，该支局还使用“湖心亭”风景日戳。\n另一家邮局分别于2010年5月1日和2014年1月2日启用过同题戳。"}
	guideAttach(c, &r, data)
	if len(r.Candidates) != 1 || r.Candidates[0].Name != "青石路邮政支局" {
		t.Fatalf("漏掉有明确原文的网点 %+v", r)
	}
	w, ok := periodFor(data, src, r.Candidates[0], "风景日戳", "湖心亭", "青石路邮政支局使用湖心亭风景日戳", "2010年5月1日至2014年1月1日", "", false)
	if !ok || w.Until != "" || w.From != "" {
		t.Fatalf("不得用下一次启用日期倒推有效期 %+v", w)
	}
	data.articles[1] = "鹤州青石路邮政支局使用“湖心亭”风景日戳，有效至2025年11月30日。"
	w, ok = periodFor(data, src, r.Candidates[0], "风景日戳", "湖心亭", "青石路邮政支局使用湖心亭风景日戳", "2010年5月1日至2014年1月1日", "", false)
	if !ok || w.Until != "2025-11-30" {
		t.Fatalf("未采用原文的明确期限 %+v", w)
	}
}
func TestJointExpiryRequiresExplicitCommonDate(t *testing.T) {
	r, d := inventorySource()
	src := d.Output.SearchInfo.Results[0]
	src.Title = "鹤州候鸟归来十五周年文化日戳启用"
	joint := "本次文化日戳由鹤州市星桥邮政支局使用红色，南区石塔邮政支局使用黑色，截止使用日期均为2028年12月31日。"
	d.articles = map[int]string{1: "鹤州星桥邮政支局首日为邮友加盖文化日戳。\n" + joint}
	for _, name := range []string{"候鸟归来十五周年", "湿地候鸟归来十五周年"} {
		w, ok := periodFor(d, src, *r.Office, "文化日戳", name, "鹤州市星桥邮政支局加盖文化日戳", "", "", false)
		if !ok || w.Until != "2028-12-31" {
			t.Errorf("多网点共用期限丢失 %s %+v", name, w)
		}
	}
	for _, p := range []string{strings.ReplaceAll(joint, "均为", "为"), strings.ReplaceAll(joint, "星桥", "白沙"), strings.ReplaceAll(joint, "文化日戳", "普通日戳")} {
		if _, ok := commonDeadline(*r.Office, src.Title, p, "文化日戳", "候鸟归来十五周年", false); ok {
			t.Fatal("不应跨网点或类别套用时间")
		}
	}
	d.Output.SearchInfo.Results[0].Title = "鹤州青杉路邮政局有风景日戳吗"
	d.articles = nil
	d.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"stamps":[{"index":1,"office_name":"星桥邮政支局","stamp_kind":"风景日戳","stamp_names":["松山"],"evidence":"鹤州星桥邮政支局可加盖松山风景日戳"}]}`}, "stop"}}
	attachOfficeStamps(&r, d)
	if len(r.Stamps) != 0 {
		t.Fatal("标题明确指向其他邮政局")
	}
}
func TestOfficeSourceQuality(t *testing.T) {
	r, data := inventorySource()
	data.Output.SearchInfo.Results[0].Title = "鹤州星桥邮政支局 - 邮编、地址及联系电话"
	data.Output.SearchInfo.Results[0].URL = "https://www.ip.cn/youju/245673.html"
	data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"stamps":[{"index":1,"office_name":"星桥邮政支局","stamp_kind":"风景日戳","stamp_names":["松山"],"evidence":"鹤州星桥邮政支局可加盖松山风景日戳"}]}`}, "stop"}}
	attachOfficeStamps(&r, data)
	if len(r.Stamps) > 0 || len(sourceIndex(data)) > 0 {
		t.Fatal("名录网页不能认定戳种")
	}
	r, data = inventorySource()
	data.Output.SearchInfo.Results[0].Title = "鹤州候鸟归来十五周年文化日戳启用！"
	data.articles = map[int]string{1: "近日启用候鸟归来十五周年文化日戳。\n本次文化日戳鹤州市星桥邮政支局使用红色，松桥邮政支局使用黑色，截至使用日期均为2028年12月31日。"}
	attachOfficeStamps(&r, data)
	if len(r.Stamps) != 1 || r.Stamps[0].Until != "2028-12-31" || r.Stamps[0].Name != "候鸟归来十五周年" {
		t.Fatalf("原文漏掉共同期限或戳名 %+v", r.Stamps)
	}
	r.add(stampOption{Name: "湿地候鸟归来十五周年", Kind: "文化日戳", Source: "网页线索", Link: &data.Output.SearchInfo.Results[0]})
	if len(r.Stamps) != 1 || r.Stamps[0].Until != "2028-12-31" {
		t.Fatal("同一公告不应重复列出同一枚戳")
	}
}
