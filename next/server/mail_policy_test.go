package main

import (
	"testing"
)

func TestMailRules(t *testing.T) {
	cases := []struct{ raw, status, arrive, send string }{
		{"可函寄，来信须于2031年4月8日前寄达。", "accepted", "2031-04-08", ""},
		{"接受函寄，函寄截止2030年12月25日，以寄出邮戳为准。", "accepted", "", "2030-12-25"},
		{"暂停受理函寄，现场加盖。", "suspended", "", ""},
		{"仅限现场加盖。", "onsite", "", ""},
		{"本局不可以函寄。", "onsite", "", ""},
		{"没有明确说支持函寄。", "review", "", ""},
		{"现场加盖，欢迎来访。", "", "", ""},
		{"是否接受函寄待确认。", "review", "", ""},
		{"接受函寄，来信须在3月1日前寄达。", "review", "", ""},
		{"接受函寄，须在2030年2月30日前寄达。", "review", "", ""},
		{"函寄截止2030年5月3日。", "review", "", ""},
		{"函寄地址另见公告，须在2030.04.07前寄出。", "accepted", "", "2030-04-07"},
	}
	for _, c := range cases {
		p := parseMail(c.raw)
		if p == nil {
			if c.status != "" {
				t.Errorf("规则缺失 %s", c.raw)
			}
			continue
		}
		if p.Status != c.status || p.Arrive != c.arrive || p.Send != c.send {
			t.Errorf("%s %#v", c.raw, p)
		}
	}
	a := parseMail("接受函寄，来信须在2030年1月6日前寄达。")
	b := parseMail("仅现场加盖")
	if mergeMail(a, b).Status != "review" {
		t.Fatal("矛盾线索不得自动判断")
	}
	p, ok := stampValidity("文化日戳使用期为2030年1月1日至2030年1月31日，函寄截止2030年1月11日，以寄出邮戳为准。", "")
	if !ok || p.Until != "2030-01-31" {
		t.Fatal("受理日污染使用期限", p, ok)
	}
}
func TestOfficeMergeRestrictions(t *testing.T) {
	a := stampOffice{Name: "春风支局", Address: "测试用路"}
	b := a
	b.Mail = &mailPolicy{Status: "onsite"}
	b.ValidUntil = "2035-07-01"
	list, _ := stampMerge([]stampOffice{a}, []stampOffice{b})
	if len(list) != 1 || list[0].Mail == nil || list[0].Mail.Status != "onsite" || list[0].ValidUntil != b.ValidUntil {
		t.Fatal("合并图鉴和网页时丢失函寄限制")
	}
}
func TestOfficialMailEvidence(t *testing.T) {
	o := stampOffice{Name: "星河邮政支局", Region: "浙江省杭州市西湖区"}
	src := guideSource{Index: 1, Title: "杭州市星河邮政支局启用流云风景日戳", URL: "https://www.chinapost.com.cn/cn/report/2605/1111-1.html"}
	d := guideNative{articles: map[int]string{1: "杭州市星河邮政支局启用“流云”风景日戳，受理函寄，来信需在2030年8月9日前寄达。"}}
	m := sourceMail(d, src, o, "风景日戳", "流云", false)
	if m == nil || m.Arrive != "2030-08-09" || m.Status != "accepted" {
		t.Fatalf("%+v", m)
	}
	d.articles[1] = "杭州市星河邮政支局启用“流云”风景日戳，仅供现场加盖，不受理函寄。"
	restriction := sourceMail(d, src, o, "风景日戳", "流云", false)
	if restriction == nil || restriction.Status != "onsite" {
		t.Fatal("不受理函寄不等于无戳", restriction)
	}
	d.articles[1] = "杭州市星河邮政支局未提供“流云”风景日戳，暂不接受函寄。"
	if sourceMail(d, src, o, "风景日戳", "流云", false) != nil {
		t.Fatal("未持戳不得作为正向证据")
	}
	if sourceMail(d, src, o, "文化日戳", "流云", false) != nil || sourceMail(guideNative{}, src, o, "风景日戳", "流云", false) != nil {
		t.Fatal("串用类别或采用了模型推测")
	}
}
