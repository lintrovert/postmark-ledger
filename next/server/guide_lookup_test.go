package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func guideTestArea(t *testing.T) *RequestContext {
	t.Helper()
	path := filepath.Join(t.TempDir(), "synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec("CREATE TABLE offices (id INTEGER PRIMARY KEY,name TEXT,region TEXT,address TEXT,postal_code TEXT)")
	if err != nil {
		t.Fatal(err)
	}
	// 合成行政区：同名支局跨区、同名异类、长名称干扰，以及仅存在于文章里的主题邮局。
	names := []string{"青石路邮政支局", "飞鸟基地邮政所", "桥西邮政所", "港口邮政所", "港口邮政支局", "灯塔邮政支局", "灯塔邮政支局", "青石路邮政支局", "白帆邮政所"}
	for i, name := range names {
		region := "示范省鹤州市青河县"
		if i == 6 {
			region = "示范省鹤州市木兰县"
		} else if i == 7 {
			region = "示范省星州市青林区"
		}
		if _, err = db.Exec("INSERT INTO offices(name,region,address,postal_code) VALUES(?,?,?,?)", name, region, region+"公园路"+string(rune('A'+i))+"段", "000123"); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("POSTMARK_OFFICES_DB", path)
	t.Setenv("POSTMARK_OFFICES_READONLY", "1")
	t.Setenv("POSTMARK_GUIDE_REFERENCES", "")
	return &RequestContext{Server: &Server{}, R: httptest.NewRequest("GET", "/", nil)}
}
func TestOfficeNameBoundary(t *testing.T) {
	c := guideTestArea(t)
	for _, name := range []string{"青石路支局", "青石路邮电支局", "中国邮政（青石路邮政支局）", "中国邮政集团有限公司鹤州市青石路支局", "鹤州青石路邮局", "青石路邮局（青石路邮政支局）", "青石路邮政支局"} {
		row, ok := stampCatalogMatch(c, "鹤州", name)
		if !ok || row.Name != "青石路邮政支局" {
			t.Errorf("合法简称未匹配 %q", name)
		}
	}
	for _, name := range []string{"飞鸟邮局", "飞鸟主题邮局", "灯塔邮局", "港口邮局", "星州市青石路支局", "青石邮局", "青石路支局（白帆邮政所）", "附近的青石路支局", "青石路邮局（南店）"} {
		if row, ok := stampCatalogMatch(c, "鹤州", name); ok {
			t.Errorf("相似或歧义名称不应匹配 %s -> %s", name, row.Name)
		}
	}
	if _, ok := stampCatalogMatch(c, "鹤州市木兰县", "灯塔邮局"); !ok {
		t.Fatal("区县歧义未解决")
	}
	if _, ok := stampCatalogMatch(c, "鹤州", "港口支局"); !ok {
		t.Fatal("明确支局未匹配")
	}
}
func TestGuideCitationsAndJSON(t *testing.T) {
	for _, input := range []string{
		"{\"matches\":[{\"index\":3,\"office_name\":\"青石路支局\"}]}",
		"分析结果：\n```json\n{\"matches\":[{\"index\":\"3\",\"office_name\":\"青石路支局[ref_3]\"}]}\n```",
		"{\"matches\":[{\"index\":3,\"office_name\":\"青石路支局\"[ref_3]}]}",
		"[{\"source_index\":\"[3]\",\"office_name\":\"青石路支局\"}]",
		"资料 [3]：{\"matches\":[{\"index\":3,\"office_name\":\"青石路支局\"}]} [3]",
	} {
		claims, ok := parseGuideClaims(input)
		if !ok || len(claims) != 1 || claims[0].Name != "青石路支局" || claims[0].Index != 3 {
			t.Errorf("提取失败 %q %+v", input, claims)
		}
	}
	for _, v := range []string{`{"matches":[{"index":3,"office_name":"青石路支局"}`, `{"matches":[{"index":3,"office_name":"青石路支局[ref_4]"}]}`, `{"matches":[{"index":2,"office_name":"青石路支局","evidence":"没有这枚戳"}]}`, `{"matches":[{"index":1.1,"office_name":"青石路支局"}]}`} {
		if rows, _ := parseGuideClaims(v); len(rows) > 0 {
			t.Errorf("拒绝歧义或损坏引用 %q", v)
		}
	}
	var src guideSource
	if json.Unmarshal([]byte(`{"index":"3","url":"https://www.chinapost.com.cn/cn/report/2603/123-1.htm","title":"合成资料"}`), &src) != nil || src.Index != 3 {
		t.Fatal("来源编号解析错误")
	}
}
func TestGuideSourceBinding(t *testing.T) {
	c := guideTestArea(t)
	p := guideNewPlan("鹤州", "青石桥", "文化日戳")
	data := guideNative{}
	data.Output.SearchInfo.Results = []guideSource{
		{1, "青石桥文化日戳在邮政支局启用", "https://post.example.gov.cn/t20260210_245723.html?from=tracking"},
		{2, "鹤州青石桥文化日戳集邮记录", "https://www.sohu.com/a/12456789_234567"},
		{3, "鹤州青石桥风景戳", "https://www.chinapost.com.cn/cn/report/2312/879-1.htm"},
		{4, "邮票收藏", "https://news.example.cn/content/2026/02/08/3486650.html"},
		{5, "青石桥文化日戳", "https://www.xiaohongshu.com/explore/111111111111111111111111"},
		{5, "同一索引另一页", "https://www.xiaohongshu.com/explore/222222222222222222222222"},
	}
	data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[{"index":1,"office_name":"鹤州青石路支局","evidence":"青石路支局启用青石桥文化日戳"},{"index":2,"office_name":"小桥主题邮局","evidence":"小桥主题邮局有青石桥文化日戳"},{"index":3,"office_name":"桥西邮政所"},{"index":4,"office_name":"白帆邮政所"},{"index":5,"office_name":"白帆邮政所"},{"index":98,"office_name":"港口支局"}]}`}, "stop"}}
	r := guideResult{guidePlan: *p}
	guideAttach(c, &r, data)
	if len(r.Candidates) != 1 || r.Candidates[0].Name != "青石路邮政支局" || r.Candidates[0].Citation != 1 || len(r.Leads) != 1 || r.Leads[0].Name != "小桥主题邮局" || strings.Contains(r.Sources[0].URL, "?") {
		t.Fatalf("结果或证据绑定异常 %+v", r)
	}
	for _, bad := range []string{"https://notchinapost.com.cn/path", "https://local.gov.cn.evil.cn/20250101/news.html", "https://official.example.gov.cn/redirect?url=https://example.org", "https://www.xiaohongshu.com/search_result?keyword=xxx", "https://127.0.0.1/news/20260211.html", "https://user:password@www.sohu.com/a/12345_456", "http://mp.weixin.qq.com/s/abcdefghijklm", "https://www.chinapost.com.cn/%2e%2e/report.html"} {
		if _, ok := guideValidateSource(guideSource{1, "文化日戳", bad}); ok {
			t.Errorf("非法链接 %s", bad)
		}
	}
}
func TestGuideNeverMatchesLongerOffice(t *testing.T) {
	c := guideTestArea(t)
	out := agentNewResponse()
	out.Intent = "stamp"
	out.Draft = &agentDraft{Region: "鹤州", Keyword: "飞鸟邮局"}
	agentLookup(c, &out, agentInput{Message: "鹤州飞鸟邮局的普通日戳"}, func(_ *RequestContext, _ *agentResponse, _ agentInput, _ *guideResult) {})
	if len(out.Candidates) != 0 || out.Guide == nil || out.Guide.Keyword != "飞鸟邮局" {
		t.Fatal("查询截短后误命中长名称")
	}
}
func TestGuideMixedLocationAndIndirectSource(t *testing.T) {
	p := guideNewPlan("鹤州", "青河县，青石路邮局的普通日戳", "普通日戳")
	if p == nil || p.Keyword != "青河县 青石路邮局" {
		t.Fatalf("未能识别地点及网点 %+v", p)
	}
	c := guideTestArea(t)
	var data guideNative
	data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[{"index":1,"office_name":"青石路邮局","evidence":"青石路邮局加盖普通日戳"}]}`}, "stop"}}
	data.Output.SearchInfo.Results = []guideSource{{1, "鹤州青石路邮局日戳介绍", "https://mbd.baidu.com/ma/s/article?private=123"}}
	r := guideResult{guidePlan: *p}
	guideAttach(c, &r, data)
	b, _ := json.Marshal(r)
	if len(r.Candidates) > 0 || len(r.Leads) != 1 || strings.Contains(string(b), "private=") || r.Leads[0].Source.URL != "" {
		t.Fatal("聚合链接不应提供可用地址或保留原始链接")
	}
}
func TestGuideRegionAndOfficialReport(t *testing.T) {
	c := guideTestArea(t)
	d := &agentDraft{Region: "鹤州"}
	inferFromDirectory(c, d, "在鹤州青河县，青石路邮局的普通日戳去哪里盖？")
	if d.Keyword != "青河县 青石路邮局" {
		t.Fatalf("原文地名拆分失败 %s", d.Keyword)
	}
	p := guideNewPlan("鹤州", "星光", "文化日戳")
	source := guideSource{1, "全省邮政服务动态", "https://www.chinapost.com.cn/cn/report/2401/1234-1.htm"}
	ref := guideClaim{1, "青石路支局", "青石路支局启用星光文化日戳"}
	if guideClaimScore(*p, source, ref) == 0 {
		t.Fatal("报道总标题丢失有效机构线索")
	}
	ref.Evidence = "有其他文化日戳"
	if guideClaimScore(*p, source, ref) != 0 {
		t.Fatal("机构报道缺少指定戳和网点的关联")
	}
	if sourceRank(guideSource{2, "外地文化日戳趣事", source.URL}, *p) != 0 {
		t.Fatal("无关网页污染查戳结果")
	}
}
func TestCatalogAddressRepeatedRegions(t *testing.T) {
	const region = "示范省鹤州市青河县"
	for _, input := range []string{region + "星桥路33号", region + region + "星桥路33号", region + "示范鹤州市青河县星桥路33号", region + "鹤州市青河县星桥路33号"} {
		if got := catalogAddress(region, input); got != region+"星桥路33号" {
			t.Errorf("未正确识别重复区划 %q", got)
		}
	}
	for _, address := range []string{region + "青河县路2号", region + "鹤州市青河县街道1号", region + "鹤州市云溪县星桥路1号", region + "长安路1号", region + region, "小镇西街"} {
		if got := catalogAddress(region, address); got != address {
			t.Errorf("原地址被错误修改 %q", got)
		}
	}
}
