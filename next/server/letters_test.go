package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

type letterClient struct {
	t      *testing.T
	server *Server
	cookie *http.Cookie
}

func (a letterClient) request(method, path string, body any) *httptest.ResponseRecorder {
	b, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	r := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(b))
	if a.cookie != nil {
		r.AddCookie(a.cookie)
	}
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.server.ServeHTTP(w, r)
	return w
}

func (a letterClient) call(method, path string, body any, status int, out any) {
	a.t.Helper()
	w := a.request(method, path, body)
	if w.Code != status {
		a.t.Fatalf("%s %s 应返回 %d，实际 %d，%s", method, path, status, w.Code, w.Body)
	}
	if out != nil {
		result := struct {
			Data any `json:"data"`
		}{out}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			a.t.Fatal(err)
		}
	}
}

func (a *letterClient) login(name, password string) {
	a.t.Helper()
	w := a.request("POST", "auth", map[string]string{"username": name, "password": password})
	if w.Code != 200 || len(w.Result().Cookies()) != 1 {
		a.t.Fatalf("登录合成账号失败 %d %s", w.Code, w.Body)
	}
	a.cookie = w.Result().Cookies()[0]
}

type letterBody = map[string]any

func letterSample() letterBody {
	return letterBody{"institution_name": "合成邮局%_甲", "address": "合成路百号", "requested_postmark": "风景戳、普通日戳",
		"notes": "内部备注甲", "ai_draft": letterBody{
			"id": "20260101" + letterRandom(10), "confirmed": true, "total_quantity": 4,
			"plan": letterBody{"stamp_type": "混合", "contact_enabled": true, "contact_phone": "不应写入"},
			"items": []letterBody{
				{"name": "明信片", "stamp_name": "风景戳", "stamp_number": "1", "quantity": 3},
				{"name": "信封", "stamp_name": "普通日戳", "stamp_number": "2", "quantity": 1, "mailing_mode": "direct"},
			},
			"members": []letterBody{
				{"display_name": "模拟甲", "email": "a@example.test", "return_address": "模拟回邮甲", "quantities": []int{2, 0}},
				{"display_name": "模拟乙", "email": "b@example.test", "return_address": "模拟回邮乙", "quantities": []int{0, 1}},
			},
		},
	}
}

func TestLettersDemo(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	a := letterClient{t: t, server: s}
	a.call("GET", "letters", nil, 401, nil)
	a.login("demo", "Demo1234!")
	var p letterPage
	a.call("GET", "letters?view=list", nil, 200, &p)
	if p.Total != 3 || p.Rows[0].Status != "pending" || p.Rows[1].Status != "sent" || p.Rows[2].Status != "returned" {
		t.Fatal("演示三种状态不完整")
	}
	root := letterClient{t: t, server: s}
	root.login("admin", "Local1234!")
	root.call("GET", "letters?token="+p.Rows[0].PublicToken, nil, 422, nil)
	c := &RequestContext{Server: s, User: User{ID: demoUserID}}
	db, err := demoLetters(c)
	if err != nil {
		t.Fatal(err)
	}
	testLetterWorkflow(t, a, db)
	root.call("GET", "letters?view=list&q="+url.QueryEscape("合成路"), nil, 200, &p)
	if p.Total != 0 {
		t.Fatal("不得跨账号查询信件")
	}
	permissions := func(value string) {
		if _, err := s.accounts.Exec("UPDATE qsl_platform_users SET permissions=? WHERE id=?", value, demoUserID); err != nil {
			t.Fatal(err)
		}
	}
	permissions(`{"cards":false}`)
	a.call("GET", "letters", nil, 403, nil)
	permissions(`{"manage_records":false}`)
	a.call("POST", "letters", letterSample(), 403, nil)
	permissions(`{"send_parcels":false,"receive_units":false,"remove_records":false}`)
	a.call("GET", "letters?view=list&q="+url.QueryEscape("北湖"), nil, 200, &p)
	r := p.Rows[0]
	path := fmt.Sprintf("letters?id=%d", r.ID)
	a.call("PUT", path, letterBody{"revision": r.Revision, "sent_date": "2020-01-01"}, 403, nil)
	a.call("POST", "unit-receive", letterBody{"token": r.PublicToken, "package": true, "confirmed": true}, 403, nil)
	a.call("DELETE", path, letterBody{"revision": r.Revision}, 403, nil)
	permissions("{}")
	testDispatchFlow(t, a, db)
}

func TestLettersMariaDB(t *testing.T) {
	db := isolatedLettersMySQL(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("Mock1234!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO qsl_admin_accounts(install_version,password_hash,auth_version) VALUES('letters',?,'letters')", hash); err != nil {
		t.Fatal(err)
	}
	a := letterClient{t: t, server: newMySQLServer(db, "owner", "letters")}
	a.login("owner", "Mock1234!")
	if _, err = db.Exec("CREATE TRIGGER fail_share BEFORE INSERT ON postmark_pool_shares FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='模拟最后一步失败'"); err != nil {
		t.Fatal(err)
	}
	a.call("POST", "letters", letterSample(), 503, nil)
	if _, err = db.Exec("DROP TRIGGER fail_share"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"letters", "destinations", "pool_plans", "pool_items", "pool_members", "pool_allocations", "pool_identities", "pool_shares", "units", "unit_sequences"} {
		var n int
		if err = db.QueryRow("SELECT COUNT(*) FROM postmark_" + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s 未完全回滚 %v", table, err)
		}
	}
	testLetterWorkflow(t, a, db)
	testDispatchFlow(t, a, db)
}

func testLetterWorkflow(t *testing.T, a letterClient, db *sql.DB) {
	body := letterSample()
	draft := body["ai_draft"].(letterBody)
	draft["confirmed"] = false
	a.call("POST", "letters", body, 422, nil)
	draft["confirmed"] = true
	draft["total_quantity"] = 5
	a.call("POST", "letters", body, 422, nil)
	draft["total_quantity"] = 4
	members := draft["members"].([]letterBody)
	members[0]["quantities"] = []int{4, 0}
	a.call("POST", "letters", body, 422, nil)
	members[0]["quantities"] = []int{2, 0}
	members[1]["email"] = "A@example.test"
	a.call("POST", "letters", body, 422, nil)
	members[1]["email"] = "b@example.test"
	body["sent_date"] = letterToday()
	a.call("POST", "letters", body, 422, nil)
	delete(body, "sent_date")
	response := make(chan *httptest.ResponseRecorder, 3)
	for range 3 {
		go func() { response <- a.request("POST", "letters", body) }()
	}
	var created, duplicates int
	var result struct {
		Data letterRecord `json:"data"`
	}
	for range 3 {
		w := <-response
		switch w.Code {
		case 201:
			created++
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		case 409:
			duplicates++
		default:
			t.Fatalf("并发重试失败 %d %s", w.Code, w.Body)
		}
	}
	if created != 1 || duplicates != 2 {
		t.Fatalf("建单 %d 次，重复拦截 %d 次", created, duplicates)
	}
	r := result.Data
	if r.Status != "pending" || r.Revision != 2 || r.UnitCount != 4 || !strings.HasPrefix(r.LetterNo, "PM-20260101-") {
		t.Fatalf("待寄草稿不完整 %#v", r)
	}
	var page letterPage
	for _, q := range []string{"模拟甲", "模拟乙", "合成路百号", "%_甲", r.LetterNo} {
		a.call("GET", "letters?view=list&page=99&q="+url.QueryEscape(q), nil, 200, &page)
		if page.Page != 1 || page.Total != 1 || page.Rows[0].ID != r.ID {
			t.Fatalf("检索 %s 结果不符", q)
		}
	}
	for _, bad := range []string{"page_size=101", "page=0", "q[]=x", "status=unknown", "kind=other"} {
		a.call("GET", "letters?view=list&"+bad, nil, 422, nil)
	}
	path := fmt.Sprintf("letters?id=%d", r.ID)
	poolPath := fmt.Sprintf("letter-pool?letter_id=%d", r.ID)
	var p letterPool
	a.call("GET", poolPath, nil, 200, &p)
	if p.Plan.ContactEnabled || p.Plan.ContactPhone != "" || p.Locked || p.DirectCount != 1 || p.ManagedCount != 3 || p.Items[0].Retained != 1 || p.Items[1].Allocated != 1 {
		t.Fatal("分配、自留或公开开关不正确")
	}
	var share string
	if err := db.QueryRow("SELECT payload FROM postmark_pool_shares WHERE participant_id=?", p.Members[0].ParticipantID).Scan(&share); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{r.PublicToken, "内部备注甲", "模拟乙", "模拟回邮乙", "b@example.test", "public_token"} {
		if strings.Contains(share, secret) {
			t.Fatal("参与人分享含越权字段")
		}
	}
	token := p.Units[0].PublicToken
	edit := letterPoolEdit{Revision: r.Revision, Items: p.Items, Members: p.Members, Plan: p.Plan}
	a.call("PUT", poolPath, edit, 200, &p)
	if p.Units[0].PublicToken != token {
		t.Fatal("编辑时单件二维码发生变化")
	}
	a.call("PUT", poolPath, edit, 409, nil)
	send := letterBody{"revision": p.Letter.Revision, "action": "send", "sent_date": letterToday(), "address": "不能修改", "outbound_carrier": "sf"}
	a.call("PUT", path, send, 422, nil)
	send["tracking_number"] = "TEST-001"
	a.call("PUT", path, send, 200, &r)
	if r.Status != "sent" || r.Address != "合成路百号" {
		t.Fatal("快捷寄出不应覆盖地址")
	}
	a.call("PUT", path, send, 409, nil)
	edit.Revision = r.Revision
	a.call("PUT", poolPath, edit, 409, nil)
	receipt := letterBody{"token": r.PublicToken, "package": true, "revision": r.Revision, "unit_ids": []int64{p.Units[0].ID}}
	a.call("POST", "unit-receive", receipt, 422, nil)
	receipt["confirmed"] = true
	receipt["unit_ids"] = []int64{p.Units[0].ID, p.Units[3].ID}
	a.call("POST", "unit-receive", receipt, 422, nil)
	receipt["unit_ids"] = []int64{p.Units[0].ID, 999999}
	a.call("POST", "unit-receive", receipt, 422, nil)
	receipt["unit_ids"] = []int64{p.Units[0].ID, p.Units[0].ID}
	a.call("POST", "unit-receive", receipt, 200, &p)
	if p.Letter.Status != "returned" || p.WaitingCount != 2 || p.MissingCount != 0 {
		t.Fatal("部分核收数量错误")
	}
	a.call("POST", "unit-receive", receipt, 409, nil)
	a.call("POST", "unit-receive", letterBody{"confirmed": true, "token": token}, 200, &p)
	var events int
	if err := db.QueryRow("SELECT COUNT(*) FROM postmark_unit_events WHERE unit_id=?", p.Units[0].ID).Scan(&events); err != nil || events != 1 {
		t.Fatal("重复核收生成多条事件")
	}
	closePath := "letter-receive?token=" + r.PublicToken
	a.call("POST", closePath, letterBody{"revision": r.Revision}, 409, nil)
	a.call("POST", closePath, letterBody{"revision": p.Letter.Revision}, 200, &r)
	a.call("GET", "letters?view=list&status=missing&q="+r.LetterNo, nil, 200, &page)
	if page.Total != 1 || page.Rows[0].MissingCount != 2 {
		t.Fatal("结束核收时应标记两件缺失，排除实寄件")
	}
	a.call("PUT", path, letterBody{"revision": r.Revision, "returned_date": nil}, 409, nil)
	a.call("DELETE", path, letterBody{"revision": 1}, 409, nil)
	a.call("DELETE", path, letterBody{"revision": r.Revision}, 200, nil)
	a.call("GET", path, nil, 422, nil)
	if err := db.QueryRow("SELECT COUNT(*) FROM postmark_pool_shares WHERE letter_id=?", r.ID).Scan(&events); err != nil || events != 0 {
		t.Fatal("删除信件后未撤销分享")
	}
}
