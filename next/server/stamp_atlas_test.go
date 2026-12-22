package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type atlasTestResponse struct {
	ID         string           `json:"id"`
	Revision   int              `json:"revision"`
	Visibility string           `json:"visibility"`
	Rows       []map[string]any `json:"rows"`
	Offices    []atlasOffice    `json:"offices"`
	History    []map[string]any `json:"history"`
	HasMore    bool             `json:"has_more"`
	GuestOpen  bool             `json:"guest_open"`
}

func atlasTestAPI(t *testing.T, s *Server, cookie *http.Cookie, query string, data any, want int) atlasTestResponse {
	t.Helper()
	method := "GET"
	if data != nil {
		method = "POST"
	}
	w := agentCall(t, s, cookie, method, "/api/stamp-atlas"+query, data, want)
	var result struct {
		Data atlasTestResponse `json:"data"`
	}
	if want == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatalf("响应无效 %s %v", w.Body, err)
		}
	}
	return result.Data
}
func atlasTestPicture(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 400, 100))
	img.Set(1, 1, color.Black)
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw.Bytes())
}

func TestStampAtlasModerationPrivacy(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	user := agentSignIn(t, s, false)
	admin := agentSignIn(t, s, true)
	call := func(cookie *http.Cookie, query string, data any, want int) atlasTestResponse {
		t.Helper()
		return atlasTestAPI(t, s, cookie, query, data, want)
	}
	call(nil, "", nil, 401)
	call(nil, "?public=1", nil, 403)
	call(user, "?view=review", nil, 403)
	call(user, "?history=1", nil, 403)
	call(user, "", map[string]any{"action": "policy", "guest_open": true}, 403)
	call(admin, "", map[string]any{"action": "policy", "guest_open": true}, 200)
	call(nil, "?public=1&view=mine", nil, 403)
	call(nil, "?public=1&view=review", nil, 403)
	call(nil, "?public=1&history=1", nil, 403)
	call(nil, "?public=1", nil, 200)
	office := "合成东路邮政所"
	slogan := "测试花园"
	payload := map[string]any{"action": "submit", "stamp_name": slogan, "stamp_kind": "风景戳", "office_name": office, "device": "回魔/钢戳", "address": "示例市合成东路2号", "postal_code": "123456", "longitude": 120.1, "latitude": 30.2, "photo": atlasTestPicture(t)}
	created := call(user, "", payload, 200)
	if len(created.ID) != 32 || created.Visibility != "pending" || created.Revision != 1 {
		t.Fatalf("新建状态错误 %+v", created)
	}
	q := "&query=" + url.QueryEscape(slogan)
	mine := call(user, "?view=mine", nil, 200)
	if len(mine.Rows) != 1 || len(mine.Rows[0]) != 4 || mine.Rows[0]["id"] != created.ID || mine.Rows[0]["visibility"] != "pending" {
		t.Fatalf("待审投稿泄露正文或坐标 %+v", mine)
	}
	for _, v := range []string{"?view=mine", "?view=shared", "?public=1", "?view=mine&offices=1", "?view=shared&offices=1", "?public=1&offices=1"} {
		r := call(user, v+q, nil, 200)
		if len(r.Rows) > 0 || len(r.Offices) > 0 {
			t.Fatalf("筛选泄露待审信息 %s %+v", v, r)
		}
	}
	imageURL := "&image=thumb&id=" + created.ID
	for _, v := range []string{"?view=mine", "?view=shared", "?public=1"} {
		call(user, v+imageURL, nil, 404)
	}
	c := &RequestContext{Server: s, R: httptest.NewRequest("GET", "/", nil)}
	if rows, err := stampApproved(c, "示例市", slogan); err != nil || len(rows) != 0 {
		t.Fatalf("查戳读到了待审投稿 %+v %v", rows, err)
	}
	pending := call(admin, "?view=review"+q, nil, 200)
	if len(pending.Rows) != 1 || pending.Rows[0]["stamp_name"] != slogan || pending.Rows[0]["stamp_kind"] != "风景日戳" || pending.Rows[0]["device"] != "回墨、钢戳" {
		t.Fatalf("审核列表错误 %+v", pending)
	}
	moderate := map[string]any{"action": "approve", "id": created.ID, "revision": 1}
	call(user, "", moderate, 403)
	call(admin, "", map[string]any{"id": created.ID, "revision": 1, "action": "delete"}, 409)
	call(admin, "", moderate, 200)
	call(admin, "", moderate, 409)
	for _, v := range []string{"?view=mine", "?view=shared", "?public=1"} {
		r := call(user, v+q, nil, 200)
		if len(r.Rows) != 1 || r.Rows[0]["office_name"] != office || r.Rows[0]["has_photo"] != true {
			t.Fatalf("图鉴已审核内容不可见 %+v", r)
		}
	}
	if rows, err := stampApproved(c, "示例市", slogan); err != nil || len(rows) != 1 || rows[0].Name != office {
		t.Fatalf("助手未使用已审核结果 %+v %v", rows, err)
	}
	w := agentCall(t, s, nil, "GET", "/api/stamp-atlas?public=1"+imageURL, nil, 200)
	pic, err := jpeg.Decode(w.Body)
	if err != nil || pic.Bounds().Dx() != 320 || pic.Bounds().Dy() != 80 {
		t.Fatalf("缩略图错误 %v", err)
	}
	history := call(admin, "?history=1&id="+created.ID, nil, 200)
	if len(history.History) != 2 || history.History[0]["decision"] != "approve" {
		t.Fatalf("审核记录错误 %+v", history)
	}
	moderate["action"] = "revoke"
	moderate["reason_code"] = "office"
	call(admin, "", moderate, 200)
	rejected := call(user, "?view=mine", nil, 200)
	if len(rejected.Rows) != 1 || len(rejected.Rows[0]) != 5 || rejected.Rows[0]["reason_code"] != "office" || rejected.Rows[0]["office_name"] != nil {
		t.Fatalf("退回信息错误 %+v", rejected)
	}
	call(nil, "?public=1"+imageURL, nil, 404)
	payload["id"] = created.ID
	payload["revision"] = 1
	payload["action"] = "resubmit"
	delete(payload, "photo")
	current := call(user, "", payload, 200)
	if current.Revision != 2 || current.Visibility != "pending" {
		t.Fatalf("重新投稿错误 %+v", current)
	}
	call(user, "", payload, 409)
	call(admin, "?view=review"+imageURL, nil, 404)
	moderate["action"] = "approve"
	call(admin, "", moderate, 409)
	moderate["revision"] = 2
	moderate["action"] = "withdraw"
	call(user, "", moderate, 200)
	call(user, "", moderate, 409)
	moderate["action"] = "delete"
	call(user, "", moderate, 200)
	if r := call(user, "?view=mine", nil, 200); len(r.Rows) > 0 {
		t.Fatal("删除后不应显示")
	}
	call(admin, "", map[string]any{"action": "policy", "guest_open": false}, 200)
	call(nil, "?public=1", nil, 403)
}

func TestStampAtlasOfficeAggregation(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	user := agentSignIn(t, s, false)
	admin := agentSignIn(t, s, true)
	query := func(path string) atlasTestResponse { return atlasTestAPI(t, s, user, path, nil, 200) }
	var last atlasTestResponse
	for i := 0; i < 3; i++ {
		item := map[string]any{"action": "save", "office_name": "合成西路邮政所", "address": "示例市合成西路2号", "stamp_name": "春天", "stamp_kind": "日戳"}
		if i == 0 {
			item["longitude"] = 100.234
			item["latitude"] = 31.789
			item["stamp_name"] = "秋天"
		}
		if i == 2 {
			item["address"] = "示例市合成西路6号"
		}
		last = atlasTestAPI(t, s, user, "", item, 200)
		atlasTestAPI(t, s, admin, "", map[string]any{"id": last.ID, "revision": 1, "action": "approve"}, 200)
	}
	found := query("?view=mine&offices=1&query=" + url.QueryEscape("春天"))
	if len(found.Offices) != 2 {
		t.Fatalf("重名不同地址不应合并 %+v", found)
	}
	group := found.Offices[0]
	if group.Total != 2 || group.Matched != 1 || group.Position == nil || *group.Position != "100.234000,31.789000" {
		t.Fatalf("未正确借用同网点其他戳的坐标 %+v", group)
	}
	if cards := query("?office=" + group.OfficeKey); len(cards.Rows) != 2 {
		t.Fatalf("网点详情错误 %+v", cards)
	}
	edited := atlasTestAPI(t, s, user, "", map[string]any{"id": last.ID, "revision": 1, "action": "save", "stamp_name": "修改后重新核对"}, 200)
	if edited.Revision != 2 || edited.Visibility != "pending" || len(query("?id="+last.ID).Rows) != 0 {
		t.Fatal("编辑后需要重新审核")
	}
	atlasTestAPI(t, s, admin, "", map[string]any{"id": last.ID, "revision": 2, "action": "reject", "reason_code": "不能返回自定义内容"}, 422)
	atlasTestAPI(t, s, admin, "", map[string]any{"id": last.ID, "revision": 2, "action": "reject", "reason_code": "imprint"}, 200)
	if got := query("?view=mine&query=" + url.QueryEscape("重新核对")); len(got.Rows) != 0 {
		t.Fatal("退回记录不可检索")
	}
	for _, invalid := range []map[string]any{
		{"stamp_name": "空坐标", "latitude": 20},
		{"stamp_name": "无效坐标", "latitude": 20, "longitude": -181},
		{"stamp_name": "省市不符", "province": "110000", "city": "360100"},
		{"stamp_name": "错图", "photo": "data:image/png;base64,invalid"},
		{"stamp_name": strings.Repeat("甲", 161)},
	} {
		atlasTestAPI(t, s, user, "", invalid, 422)
	}
}

func TestStampAtlasPermissions(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	user := agentSignIn(t, s, false)
	if _, err := s.accounts.Exec("UPDATE qsl_platform_users SET permissions=? WHERE username='demo'", `{"gallery":false,"remove_records":false}`); err != nil {
		t.Fatal(err)
	}
	atlasTestAPI(t, s, user, "", map[string]any{"stamp_name": "测试图", "photo": atlasTestPicture(t)}, 403)
	r := atlasTestAPI(t, s, user, "", map[string]any{"stamp_name": "文字投稿"}, 200)
	atlasTestAPI(t, s, user, "?view=mine&image=full&id="+r.ID, nil, 403)
	atlasTestAPI(t, s, user, "", map[string]any{"action": "delete", "id": r.ID, "revision": 1}, 403)
	if _, err := s.accounts.Exec("UPDATE qsl_platform_users SET permissions=? WHERE username='demo'", `{"cards":false}`); err != nil {
		t.Fatal(err)
	}
	atlasTestAPI(t, s, user, "", nil, 403)
	atlasTestAPI(t, s, user, "", map[string]any{"stamp_name": "权限测试"}, 403)
}
