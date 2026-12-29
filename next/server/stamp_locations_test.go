package main

import (
	"strings"
	"testing"
)

func TestPlaceDirectory(t *testing.T) {
	s := coreDemo(t)
	c := s.backgroundContext(t.Context())
	if len(publicPlaceRefs) < 3 {
		t.Fatal("地点资料未加载")
	}
	for _, ref := range publicPlaceRefs {
		hit, ok := referenceLocation(ref)
		if !ok || hit.active() || hit.receiver(c) != nil {
			t.Fatalf("参考地点不能自动认定有效持戳或函寄 %+v", ref)
		}
	}
	for _, name := range []string{"303", "南昌303", "南昌的303景区", "双子塔303观光厅", "南昌双子塔303观光厅", "高空邮局", "南昌高空邮局", "303观光厅"} {
		got, e := lookupOfficeStamps(c, officeStampQuery{Office: name, Region: "南昌市"})
		if e != nil || got.Office != nil || len(got.Locations) != 1 || got.Locations[0].Mark.Kind != "" || got.Locations[0].LocationName != "高空邮局" {
			t.Fatalf("%s %+v %+v", name, e, got)
		}
	}
	r := guideLocal(c, guideNewPlan("南昌", "303观光厅", "风景日戳"))
	if len(r.Candidates) > 0 || len(r.Locations) != 1 || hasSignalHit(&r) {
		t.Fatalf("景区介绍不能证明持戳 %+v", r)
	}
	a := letterClient{t: t, server: s}
	a.login("admin", "Local1234!")
	for _, q := range []string{"南昌有哪些主题邮局", "南昌有哪些景区盖戳点", "南昌双子塔303观光厅有哪些戳", "南昌303的风景戳在哪里盖？", "查一下南昌高空邮局有哪些邮戳", "南昌303", "303", "上海野生动物园有哪些戳", "春坤山景区游客中心有哪些戳"} {
		var answer agentResponse
		a.call("POST", "agent", letterBody{"message": q}, 200, &answer)
		n := len(answer.Locations)
		if answer.OfficeStamps != nil {
			n += len(answer.OfficeStamps.Locations)
		}
		if n != 1 || len(answer.Candidates) != 0 || answer.Mode == "model" {
			t.Fatalf("%s -> %s %d %v", q, answer.Reply, n, answer.Guide)
		}
	}
	for _, q := range []string{"南昌双子塔303观光厅有哪些戳", "那能函寄吗？", "在几楼", "需要门票吗"} {
		var answer agentResponse
		a.call("POST", "agent", letterBody{"message": q, "conversation": strings.Repeat("a", 32)}, 200, &answer)
		if answer.OfficeStamps == nil || len(answer.OfficeStamps.Locations) != 1 || answer.OfficeStamps.Locations[0].Destination != nil {
			t.Fatalf("追问没有保留现场限制 %s %s", q, answer.Reply)
		}
		if q == "那能函寄吗？" && !strings.Contains(answer.Reply, "请勿直接寄往现场") {
			t.Fatal("函寄提示缺失")
		}
	}
	var group officeStampResult
	a.call("POST", "agent/office-stamps", letterBody{"location_type": "theme_post_office", "region": "南昌"}, 200, &group)
	if len(group.Locations) != 1 || group.Office != nil || group.Locations[0].Destination != nil {
		t.Fatal("地区主题场馆列表")
	}
	a.call("POST", "agent/office-stamps", letterBody{"location_type": "invalid"}, 422, nil)
	a.call("POST", "agent/office-stamps", letterBody{"location_type": "scenic_area", "office": "电话13812345678"}, 422, nil)
	if v := matchingLocations(c, officeStampQuery{Office: "303", Region: "杭州市"}); len(v) != 0 {
		t.Fatal("跨市误配")
	}
}

func TestWebLocationEvidence(t *testing.T) {
	s := coreDemo(t)
	c := s.backgroundContext(t.Context())
	body := `{"matches":[],"locations":[{"index":1,"location_name":"白塔游客中心","location_type":"visitor_center","venue_name":"怀古景区","location_detail":"虚构门牌","mail_office_name":"虚构邮局"}]}`
	cases := []struct {
		line string
		ok   bool
	}{
		{"星州市怀古景区白塔游客中心可盖“青瓦”风景日戳", true},
		{"星州市怀古景区白塔游客中心可盖“青瓦”旅游纪念章", false},
		{"星州市怀古景区白塔游客中心附近的邮局可盖青瓦风景日戳", false},
		{"星州市怀古景区有白塔游客中心。青瓦风景日戳可在其他地方加盖", false},
		{"星州市怀古景区白塔游客中心可盖“青瓦”文化日戳", false},
		{"星州市怀古景区白塔游客中心未核实有青瓦风景日戳", false},
		{"河州市怀古景区白塔游客中心可盖青瓦风景日戳", false},
	}
	for _, tc := range cases {
		r := guideResult{guidePlan: *guideNewPlan("星州", "青瓦", "风景日戳")}
		d := guideNative{articles: map[int]string{1: tc.line}}
		d.Output.Choices = []agentChoice{{Message: agentMessage{"assistant", body}}}
		d.Output.SearchInfo.Results = []guideSource{{1, "当地游客中心的服务介绍", "https://www.chinapost.com.cn/cn/report/2605/1234-1.html"}}
		guideAttach(c, &r, d)
		if (len(r.Locations) == 1) != tc.ok || len(r.Candidates) > 0 {
			t.Fatalf("%s 匹配结果 %+v", tc.line, r)
		}
		if tc.ok {
			p := r.Locations[0]
			if p.Destination != nil || p.MailOffice != "" || p.LocationDetail != "" || p.Holding != "unconfirmed" || !strings.Contains(p.Mark.Link.URL, "chinapost") {
				t.Fatal("地点变成了默认收件局")
			}
		}
	}
}
