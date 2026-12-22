package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func testPublicLetters(t *testing.T, a letterClient) {
	t.Helper()
	visitor := letterClient{t: t, server: a.server}
	scope := ""
	if a.server.Demo {
		scope = "&tenant=" + demoUserID
	}
	postcard := letterBody{"record_kind": "postcard", "institution_name": "模拟收件人", "address": "明信片收件地址",
		"postcard_subject": "春日", "return_address": "签收后才可见的地址", "notes": "内部资料"}
	var card letterRecord
	a.call("POST", "letters", postcard, 201, &card)
	path := "letter-public?token=" + card.PublicToken + scope
	var public map[string]any
	visitor.call("GET", path, nil, 200, &public)
	if _, ok := public["return_address"]; ok || public["institution_name"] != nil || public["notes"] != nil {
		t.Fatal("签收前不应提供地址或内部信息")
	}
	visitor.call("POST", path, letterBody{"message": "过早签收"}, 422, nil)
	a.call("PUT", fmt.Sprintf("letters?id=%d", card.ID), letterBody{"revision": card.Revision, "sent_date": letterToday(), "action": "send"}, 200, &card)
	visitor.call("POST", path, letterBody{"message": "已妥收"}, 200, &public)
	visitor.call("POST", path, letterBody{"message": "重复签收"}, 200, &public)
	if public["visitor_message"] != "已妥收" || public["return_address"] != "签收后才可见的地址" || public["delivered_date"] != letterToday() {
		t.Fatal("明信片签收状态或留言不符")
	}

	var r letterRecord
	a.call("POST", "letters", letterSample(), 201, &r)
	testLetterPrintQuery(t, a, r, card)
	pkg := "postmark-public?token=" + r.PublicToken + scope
	if a.server.Demo {
		visitor.call("GET", "postmark-public?token="+r.PublicToken, nil, 404, nil)
	}
	visitor.call("GET", "letter-public?token="+r.PublicToken+scope, nil, 404, nil)
	visitor.call("GET", "return-public?token="+r.PublicToken+scope, nil, 404, nil)
	visitor.call("POST", pkg, letterBody{"message": " "}, 422, nil)
	visitor.call("POST", pkg, letterBody{"message": "仅供寄出人查看"}, 200, nil)
	visible := visitor.request("GET", pkg, nil)
	if visible.Code != 200 {
		t.Fatalf("总包公开页读取失败 %s", visible.Body)
	}
	for _, secret := range []string{"模拟甲", "模拟乙", "example.test", "内部备注甲", "仅供寄出人查看", "public_token", "participant_id"} {
		if strings.Contains(visible.Body.String(), secret) {
			t.Fatal("总包展示了参与人或内部资料")
		}
	}

	printPath := fmt.Sprintf("letter-units-print?letter_id=%d", r.ID)
	visitor.call("GET", printPath, nil, 401, nil)
	var printed struct {
		Cards []letterPrintCard `json:"cards"`
	}
	a.call("GET", printPath, nil, 200, &printed)
	if len(printed.Cards) != 4 || printed.Cards[0].LetterID != r.ID || !printed.Cards[0].Unit || printed.Cards[0].SentDate != nil {
		t.Fatal("单件标签预览错误")
	}
	u := printed.Cards[1]
	single := "postmark-public?unit=1&token=" + u.PublicToken + scope
	var item struct {
		Items   []map[string]any `json:"items"`
		Letter  map[string]any   `json:"letter"`
		Contact map[string]any   `json:"contact"`
		Package bool             `json:"package"`
	}
	visitor.call("GET", single, nil, 200, &item)
	if len(item.Items) != 1 || item.Items[0]["display_code"] != u.RecordNo || item.Package {
		t.Fatal("单件二维码只能展示对应物品")
	}
	visitor.call("POST", single, letterBody{"message": "单件留言"}, 200, nil)
	poolPath := fmt.Sprintf("letter-pool?letter_id=%d", r.ID)
	var p letterPool
	a.call("GET", poolPath, nil, 200, &p)
	if len(p.Messages) != 2 || letterValue(p.Messages[0].Code) != u.RecordNo || p.Plan.CodesPrinted {
		t.Fatal("留言归属不符或预览提前冻结了编码")
	}
	mark := letterBody{"letter_ids": []int64{r.ID}, "units": []letterBody{{"token": u.PublicToken, "code": "错误编码"}}}
	a.call("POST", "letter-print-mark", mark, 422, nil)
	a.call("GET", poolPath, nil, 200, &p)
	if p.Plan.CodesPrinted {
		t.Fatal("核对失败后不能冻结编码")
	}
	mark["units"] = []letterBody{{"token": u.PublicToken, "code": u.RecordNo}}
	a.call("POST", "letter-print-mark", mark, 200, nil)
	a.call("DELETE", "unit-delete", letterBody{"unit_id": printed.Cards[0].ID, "revision": r.Revision}, 200, &p)
	if !p.Plan.CodesPrinted || len(p.Units) != 3 || p.Units[0].Code != u.RecordNo || p.Units[0].PublicToken != u.PublicToken {
		t.Fatal("删除后其他已打印的标签必须保持一致")
	}
	a.call("PUT", fmt.Sprintf("letters?id=%d", r.ID), letterBody{"revision": p.Letter.Revision, "sent_date": letterToday(), "action": "send"}, 200, &r)
	a.call("DELETE", "unit-delete", letterBody{"unit_id": u.ID, "revision": r.Revision}, 409, nil)
	direct := printed.Cards[3]
	directPage := visitor.request("GET", "postmark-public?unit=1&token="+direct.PublicToken+scope, nil)
	if directPage.Code != 200 || strings.Contains(directPage.Body.String(), "合成路百号") || !strings.Contains(directPage.Body.String(), `"participant_mode":true`) {
		t.Fatal("实寄后应对参与人隐藏邮局地址")
	}
	a.call("POST", "letter-receive?token="+r.PublicToken, letterBody{"revision": r.Revision, "returned_date": letterToday()}, 200, nil)
	returned := visitor.request("GET", pkg, nil)
	if returned.Code != 200 || strings.Contains(returned.Body.String(), "合成路百号") {
		t.Fatal("整封回收后应对参与人隐藏邮局地址")
	}
}

func testLetterPrintQuery(t *testing.T, a letterClient, first, second letterRecord) {
	t.Helper()
	picked := fmt.Sprintf("&ids=%d,%d", second.ID, first.ID)
	var page struct {
		Cards  []letterPrintCard `json:"cards"`
		Counts map[string]int    `json:"counts"`
		Total  int               `json:"total"`
	}
	a.call("GET", "letters?view=print"+picked, nil, 200, &page)
	if page.Total != 2 || page.Cards[0].ID != second.ID || page.Cards[1].ID != first.ID || page.Counts["pending"] != 1 || page.Counts["delivered"] != 1 {
		t.Fatal("所选打印顺序或状态统计错误")
	}
	a.call("GET", "letters?view=print"+picked+"&status=pending", nil, 409, nil)
	a.call("GET", "letters?view=print&q="+first.LetterNo+"&sort=sent_asc&page=99", nil, 200, &page)
	if page.Total != 1 || len(page.Cards) != 1 || page.Cards[0].PublicToken != first.PublicToken {
		t.Fatal("打印搜索或分页结果不正确")
	}
	for _, bad := range []string{"ids=1,1", "ids=0", "ids=1,x", "sort=bad", "from=2001-02-29", "from=2001-01-02&to=2001-01-01", "incoming=2"} {
		a.call("GET", "letters?view=print&"+bad, nil, 422, nil)
	}
	w := a.request("GET", "letters?view=export"+picked, nil)
	if w.Code != 200 || w.Header().Get("X-Export-Count") != "2" || !strings.HasPrefix(w.Body.String(), "\ufeff") || !strings.Contains(w.Body.String(), first.LetterNo) || strings.Contains(w.Body.String(), second.PublicToken) {
		t.Fatalf("导出结果不正确 %d", w.Code)
	}
	var row letterRecord
	a.call("POST", "letters", letterBody{"institution_name": "模拟 CSV", "notes": "=模拟公式\r\n第二行"}, 201, &row)
	w = a.request("GET", "letters?view=export&q="+row.LetterNo, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "'=模拟公式\r\n第二行") {
		t.Fatal("CSV 公式应按文本导出，多行备注应保留")
	}
	a.call("DELETE", fmt.Sprintf("letters?id=%d", row.ID), letterBody{"revision": row.Revision}, 200, nil)
}

func testPublicBatch(t *testing.T, a letterClient, id int64, no string) {
	t.Helper()
	var printed struct {
		Cards []letterPrintCard `json:"cards"`
	}
	a.call("GET", fmt.Sprintf("return-print?batch_id=%d", id), nil, 200, &printed)
	if len(printed.Cards) != 1 || !printed.Cards[0].ReturnBatch || printed.Cards[0].RecordNo != no || printed.Cards[0].SentDate != nil {
		t.Fatal("寄回标签不应更改寄出状态")
	}
	visitor := letterClient{t: t, server: a.server}
	row := printed.Cards[0]
	path := "return-public?token=" + row.PublicToken
	if row.TenantID != "" {
		path += "&tenant=" + row.TenantID
	}
	w := visitor.request("GET", path, nil)
	var body struct {
		Data struct {
			Batch map[string]any `json:"batch"`
			Count int            `json:"count"`
		} `json:"data"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Data.Count != 1 || body.Data.Batch["batch_no"] != no {
		t.Fatalf("寄回总包内容不符 %s", w.Body)
	}
	if strings.Contains(w.Body.String(), "模拟核对地址") || strings.Contains(w.Body.String(), "example.invalid") {
		t.Fatal("寄回总包不能展示参与人资料")
	}
}
