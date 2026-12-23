package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfficeInventoryFlow(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, true)
	const path = "/api/agent/office-stamps"
	var result struct {
		Data officeStampResult `json:"data"`
	}
	call := func(q officeStampQuery) officeStampResult {
		result.Data = officeStampResult{}
		w := agentCall(t, s, cookie, "POST", path, q, 200)
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	agentCall(t, s, nil, "POST", path, officeStampQuery{Office: "样例路邮政所"}, 401)
	agentCall(t, s, cookie, "POST", path, officeStampQuery{Office: "我的地址12345号邮局"}, 422)
	agentCall(t, s, cookie, "POST", path, map[string]string{"office": "样例路邮政所", "recipient": "张三"}, 400)
	r := call(officeStampQuery{Office: "样例路邮政所"})
	if r.Office != nil || len(r.Stamps) != 0 || len(r.Choices) != 2 || r.Choices[0].ID == r.Choices[1].ID {
		t.Fatalf("重名不得自动选 %+v", r)
	}
	for _, o := range r.Choices {
		q := r.Query
		q.ID = o.ID
		got := call(q)
		if got.Office == nil || got.Office.Postal != o.Postal {
			t.Fatalf("选错网点 %+v", got)
		}
		if o.Postal == "000001" {
			if len(got.Stamps) != 1 || got.Stamps[0].Name != "样例园" || got.Stamps[0].Source != "已审核图鉴" {
				t.Fatalf("已审核记录异常 %+v", got)
			}
		} else if len(got.Stamps) != 0 {
			t.Fatal("同名分支串戳")
		}
		q.Office = "胜利路邮政所"
		agentCall(t, s, cookie, "POST", path, q, 409)
	}
	part := call(officeStampQuery{Office: "胜利", Region: "南昌"})
	if part.Office != nil || len(part.Choices) != 1 {
		t.Fatalf("关键词不应自动选局 %+v", part)
	}
	for _, msg := range []string{"南昌胜利路邮政所", "胜利路邮政所都有哪些戳？", "帮我查一下南昌胜利路邮政所有什么邮戳", "请问南昌市胜利路邮政所能盖哪些风景日戳？"} {
		reply := agentMessageTest(t, s, cookie, agentInput{Message: msg})
		entry := reply.OfficeStamps
		if reply.Intent != "office_stamps" || entry == nil || entry.Office == nil || entry.Office.Postal != "330008" || len(entry.Stamps) != 1 || entry.Stamps[0].Name != "滕王阁" || entry.Stamps[0].Link == nil || reply.Draft != nil {
			t.Fatalf("%s 反查不符 %+v %+v", msg, entry, reply)
		}
	}
	for _, msg := range []string{"南昌滕王阁风景戳在哪家邮局", "帮我寄两张明信片到胜利路邮政所", "胜利路邮政所有哪些信件待寄", "给我查一下附近邮局", "登记回收胜利路邮政所", "滕王阁附近的邮局"} {
		if _, ok := officeQuestion(agentInput{Message: msg}); ok {
			t.Fatalf("意图错分 %s", msg)
		}
	}
	if _, ok := officeQuestion(agentInput{Message: "胜利路邮政所", Previous: &agentDraft{}}); ok {
		t.Fatal("变更草稿不能触发查戳")
	}
}
func TestOfficeStampSources(t *testing.T) {
	office := stampOffice{Name: "松林路邮政所", Region: "示例市东区", Address: "示例市东区松林路1号", Postal: "012345"}
	r := officeStampResult{Office: &office}
	var data guideNative
	data.Output.SearchInfo.Results = []guideSource{{1, "示例市松林路邮政所新增风景日戳", "https://www.chinapost.com.cn/html/2024/11222.html?trace=abc"}, {2, "示例市盖戳", "https://example.invalid/fake"}, {3, "示例市文化日戳", "https://mp.weixin.qq.com/s/1234567890abc"}}
	data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"stamps":[
 {"index":1,"office_name":"松林路邮政所","stamp_name":"湖心亭","stamp_kind":"风景戳","evidence":"示例市东区松林路邮政所可加盖湖心亭风景日戳[ref_1]"},
 {"index":1,"office_name":"松林路邮政所","stamp_name":"湖心亭风景日戳","stamp_kind":"风景戳","evidence":"示例市东区松林路邮政所可加盖湖心亭风景日戳"},
 {"index":1,"office_name":"松林路邮政所","stamp_name":"西山","stamp_kind":"风景戳","evidence":"松林路邮政所不提供西山风景戳"},
 {"index":2,"office_name":"松林路邮政所","stamp_name":"南山","stamp_kind":"风景戳","evidence":"松林路邮政所可盖南山风景戳"},
 {"index":1,"office_name":"松林路邮政所","stamp_name":"东山","stamp_kind":"风景戳","evidence":"松林路邮政所可盖东山风景戳[ref_2]"},
 {"index":1,"office_name":"松林路邮政所","stamp_name":"别名","stamp_kind":"风景戳","evidence":"松林路邮政所可盖另一款风景戳"},
 {"index":1,"office_name":"松林路邮政所","stamp_name":"普通日戳","stamp_kind":"普通日戳","evidence":"邮局提供盖戳"},
 {"index":1,"office_name":"松林路邮政支局","stamp_name":"云湖","stamp_kind":"风景戳","evidence":"松林路邮政支局可盖云湖风景戳"},
 {"index":3,"office_name":"松林路邮政所","stamp_name":"老戏台","stamp_kind":"文化日戳","evidence":"示例市东区松林路邮政所加盖老戏台文化日戳至2020年5月1日","valid_until":"2020-05-01"}]}`}, "stop"}}
	attachOfficeStamps(&r, data)
	if len(r.Stamps) != 2 || r.Stamps[0].Name != "湖心亭" || r.Stamps[0].Link == nil || strings.Contains(r.Stamps[0].Link.URL, "?") || !r.Stamps[1].Expired {
		t.Fatalf("错误关联 %+v", r.Stamps)
	}
	if query := officeSearchTerms(office); !strings.Contains(query, office.Name) || agentHas(query, office.Postal, "1号") {
		t.Fatalf("搜索不应包含门牌或邮编 %s", query)
	}
}
func TestOfficeSearchMemory(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	c := &RequestContext{Server: s, R: httptest.NewRequest("GET", "/", nil)}
	calls := 0
	get := func(k string, refresh, fail bool) string {
		_, status := searchGuideMemo(c, agentConfig{Model: "mock"}, "office", k, refresh, false, func() (guideNative, error) {
			calls++
			var d guideNative
			if fail {
				return d, errors.New("离线")
			}
			d.Output.SearchInfo.Results = []guideSource{{1, "查戳记录", "https://www.chinapost.com.cn/html/2024/11222.html"}}
			return d, nil
		})
		return status
	}
	if get("松林", false, false) != "web" || get("高山", false, false) != "web" || get("松林", false, false) != "cached" || calls != 2 || get("松林", true, true) != "earlier" {
		t.Fatal("多局切换或失败回退有误")
	}
	c.User.ID = "second"
	if get("松林", false, true) != "failed" {
		t.Fatal("跨账号复用查询")
	}
}
func TestGuideCrossReferences(t *testing.T) {
	refs, ok := parseGuideClaims(`{"matches":[{"indices":[1,"2",2],"office_name":"松林路邮政所","evidence":"松林路邮政所启用茶亭风景戳[ref_1][ref_2]"}]}`)
	if !ok || len(refs) != 2 || refs[0].Index != 1 || refs[1].Index != 2 {
		t.Fatalf("多来源未识别 %+v", refs)
	}
	for _, v := range []string{`{"matches":[{"index":1,"source_index":2,"office_name":"松林路邮政所"}]}`, `{"matches":[{"indices":[1,2],"office_name":"松林路邮政所[ref_3]"}]}`} {
		if _, ok := parseGuideClaims(v); ok {
			t.Fatal("不应接受冲突引用")
		}
	}
	if _, ok := stampCutoff("活动于2025年1月1日启用", "2028-01-01"); ok {
		t.Fatal("不能推断截止日期")
	}
	if d, ok := stampCutoff("即日起至2024年6月1日", ""); !ok || d != "2024-06-01" {
		t.Fatal("遗漏截止日期")
	}
	if _, ok := stampCutoff("截至2024年6月1日", "2025-06-01"); ok {
		t.Fatal("日期不一致")
	}
	src := guideSource{1, "松林路文化日戳", "https://local.ifeng.com/c/1234567abc?from=abc"}
	if url, trust := canonicalSource(src.URL); trust < 2 || strings.Contains(url, "?") {
		t.Fatal("新闻永久链接未规范化")
	}
}
func TestRecentStampsByUserAndOffice(t *testing.T) {
	c := guideTestArea(t)
	c.User.ID = "member"
	p := guideNewPlan("鹤州", "石桥", "文化日戳")
	r := guideResult{guidePlan: *p}
	native := guideNative{}
	native.Output.SearchInfo.Results = []guideSource{{1, "鹤州启用石桥文化日戳", "https://post.example.gov.cn/doc/20260211/56778.html"}}
	native.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[{"index":1,"office_name":"青石路邮政支局","evidence":"青石路邮政支局可加盖石桥文化日戳"}]}`}, "stop"}}
	guideAttach(c, &r, native)
	if len(r.Candidates) != 1 || len(recentStamps(c)) != 1 {
		t.Fatalf("正查线索未保留 %+v", r)
	}
	source := recentStamps(c)[0]
	o := r.Candidates[0]
	if source.id != directoryID(o.Region, o.Name, o.Address) || source.mark.Name != "石桥" || source.mark.Link.Index != 1 {
		t.Fatal("记录没有绑定正确网点和来源")
	}
	next := guideResult{guidePlan: *p}
	recallOffices(c, &next)
	if len(next.Candidates) != 1 || next.Sources[0].Index != next.Candidates[0].Citation {
		t.Fatal("未回填近期线索")
	}
	for _, other := range []*guidePlan{guideNewPlan("星州", "石桥", "文化日戳"), guideNewPlan("鹤州", "石桥", "风景日戳")} {
		isolated := guideResult{guidePlan: *other}
		recallOffices(c, &isolated)
		if len(isolated.Candidates) > 0 {
			t.Fatal("跨地区、类别复用")
		}
	}
	c.User.ID = "owner"
	if len(recentStamps(c)) != 0 {
		t.Fatal("跨账户复用")
	}
	c.User.ID = "member"
	c.User.install = "updated"
	if len(recentStamps(c)) != 0 {
		t.Fatal("账户重装后不应复用")
	}
	if got := catalogAddress("示范壮族自治区鹤州市南区", "示范壮族自治区鹤州市南区示范鹤州市南区松林路1号"); got != "示范壮族自治区鹤州市南区松林路1号" {
		t.Fatalf("前缀重复 %s", got)
	}
	if d, ok := stampCutoff("使用时间为2025年8月1日至12月31日", "2025-12-31"); !ok || d != "2025-12-31" {
		t.Fatal("年内截止日未解析")
	}
}

func TestOfficeInventoryIsolation(t *testing.T) {
	c := guideTestArea(t)
	o := stampOffice{Name: "灯塔邮政支局", Region: "示范省鹤州市木兰县"}
	r := officeStampResult{Office: &o, RequireDistrict: true}
	var native guideNative
	native.Output.SearchInfo.Results = []guideSource{{1, "鹤州灯塔邮政支局启用风景日戳", "https://www.chinapost.com.cn/cn/report/2401/1234-1.htm"}}
	request := func(e string) {
		b, _ := json.Marshal(map[string]any{"stamps": []map[string]any{{"office_name": "灯塔支局", "stamp_name": "松塔", "stamp_kind": "风景日戳", "evidence": e, "index": 1}}})
		native.Output.Choices = []agentChoice{{agentMessage{"assistant", string(b)}, "stop"}}
		attachOfficeStamps(&r, native)
	}
	request("鹤州市青河县灯塔支局启用松塔风景日戳")
	if len(r.Stamps) != 0 || len(r.Related) != 1 {
		t.Fatal("相邻县区仅可展示相关文章")
	}
	if d, ok := stampCutoff("有效期2025年9月1日至2026年2月28日", ""); !ok || d != "2026-02-28" {
		t.Fatal("跨年公告期限未提取")
	}
	request("鹤州市木兰县灯塔支局启用松塔风景日戳，有效期2020-01-01至2020-12-31")
	if len(r.Stamps) != 1 || r.Stamps[0].Until != "2020-12-31" || !r.Stamps[0].Expired {
		t.Fatalf("公告期限未保留 %+v", r.Stamps)
	}
	rememberStamp(c, o, r.Stamps[0])
	if len(recentStamps(c)) != 0 {
		t.Fatal("已过期线索不可复用")
	}
}
func TestOfficeTopicVerification(t *testing.T) {
	c := guideTestArea(t)
	o, ok := stampCatalogMatch(c, "鹤州", "青石路支局")
	if !ok {
		t.Fatal("合成名录失效")
	}
	o.ID = directoryID(o.Region, o.Name, o.Address)
	initial := func(title string) officeStampResult {
		r := officeStampResult{Office: &o}
		var data guideNative
		data.Output.SearchInfo.Results = []guideSource{{1, title, "https://post.example.gov.cn/doc/20261212/123456.html"}}
		data.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"stamps":[{"index":1,"office_name":"青石路支局","stamp_name":"松塔","stamp_kind":"文化日戳","evidence":"鹤州启用松塔文化日戳，未给出门牌"}]}`}, "stop"}}
		attachOfficeStamps(&r, data)
		return r
	}
	titleOnly := officeStampResult{Office: &o}
	titleOnly.considerTitle(guideSource{Title: "鹤州市邮政启用“云桥”风景日戳"})
	if titleOnly.followUp == nil || titleOnly.followUp.Keyword != "云桥" || len(titleOnly.Stamps) > 0 {
		t.Fatal("标题仅可生成公开查询词")
	}
	unknown := initial("鹤州启用文化日戳")
	if unknown.followUp != nil || len(unknown.Stamps) > 0 {
		t.Fatal("不能按摘要虚构的名称继续查戳")
	}
	r := initial("鹤州启用松塔文化日戳")
	if r.followUp == nil || len(r.Stamps) > 0 {
		t.Fatal("标题只可作查询词")
	}
	var calls int
	search := func(p *guidePlan) (guideNative, error) {
		calls++
		if p.Query != "鹤州 松塔 文化日戳" {
			t.Fatal("二次查询混入原文")
		}
		var d guideNative
		d.Output.SearchInfo.Results = []guideSource{{2, "鹤州松塔文化日戳", "https://post.example.gov.cn/doc/20261212/456789.html"}}
		d.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[{"index":2,"office_name":"青石路邮政支局","evidence":"青石路邮政支局使用松塔文化日戳"}]}`}, "stop"}}
		return d, nil
	}
	r.Query.LocalOnly = true
	verifyOfficeTopic(c, agentConfig{}, &r, search)
	if calls != 0 {
		t.Fatal("只查本地不应触发联网")
	}
	r.Query.LocalOnly = false
	verifyOfficeTopic(c, agentConfig{}, &r, search)
	if calls != 1 || len(r.Stamps) != 1 || r.Stamps[0].Name != "松塔" || r.Stamps[0].Link.Index != 2 {
		t.Fatalf("未按局名核实 %+v", r.Stamps)
	}
	r.Stamps = nil
	o.ID = directoryID(o.Region, o.Name, "新地址")
	verifyOfficeTopic(c, agentConfig{}, &r, search)
	if calls != 1 || len(r.Stamps) > 0 {
		t.Fatal("缓存复用不得套用至新地址")
	}
}
