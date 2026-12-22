package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestStampDirectoryImport(t *testing.T) {
	expected := sha256.Sum256([]byte(`["\u4e2d\u56fd","A\/B","\u90ae\u5c40"]`))
	if directoryID("中国", "A/B", "邮局") != "xls-"+hex.EncodeToString(expected[:]) {
		t.Fatal("网点编号与原格式不一致")
	}
	fixture := `["示例市","示例市","东区","样例路邮政所","示例市东区样例路1号","000001"]
["示例市","示例市","西区","样例路邮政所","样例路2号","000002"]`
	zip := new(bytes.Buffer)
	wr := gzip.NewWriter(zip)
	if _, err := wr.Write([]byte(fixture)); err != nil {
		t.Fatal(err)
	}
	if err := wr.Close(); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "名录文件.sqlite")
	ctx := context.Background()
	if directoryInstall(ctx, target, bytes.NewReader(zip.Bytes()), 3) == nil {
		t.Fatal("不能发布不完整的名录")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("不完整导入不能留下目标文件")
	}
	if err := directoryInstall(ctx, target, bytes.NewReader(zip.Bytes()), 2); err != nil {
		t.Fatal(err)
	}
	if directoryInstall(ctx, target, bytes.NewReader(zip.Bytes()), 2) == nil {
		t.Fatal("不应覆盖已存在的文件")
	}
	result, err := stampReadCatalog(ctx, target, []string{"东区", "样例路"}, 1)
	if err != nil || len(result.Rows) != 1 || result.Rows[0].Postal != "000001" || result.Rows[0].Address != "示例市东区样例路1号" {
		t.Fatalf("生成的名录不可用 %+v %v", result, err)
	}
	t.Setenv("POSTMARK_OFFICES_DB", target)
	t.Setenv("POSTMARK_OFFICES_READONLY", "1")
	c := &RequestContext{Server: &Server{}, User: User{Root: true}, R: httptest.NewRequest("GET", "/api/office-directory?areas=1", nil), W: httptest.NewRecorder()}
	if err = directoryGet(c); err != nil {
		t.Fatalf("只读名录不可用 %v", err)
	}
	if err = directoryChange(c); err == nil {
		t.Fatal("只读名录禁止修改")
	}
	office, ok := stampCatalogMatch(c, "示例市东区", "样例路邮政所")
	if !ok || office.catalog {
		t.Fatalf("只读副本只允许本机匹配 %+v", office)
	}
}
func TestStampDirectoryAdminAndFTS(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	user := agentSignIn(t, s, false)
	admin := agentSignIn(t, s, true)
	type answer struct {
		Rows    []stampOffice   `json:"rows"`
		Areas   []directoryArea `json:"areas"`
		Manage  bool            `json:"can_manage"`
		Count   int             `json:"count"`
		Matched int             `json:"matched"`
	}
	ask := func(cookie *http.Cookie, query, region string) answer {
		t.Helper()
		w := agentCall(t, s, cookie, "GET", "/api/office-directory?areas=1&query="+url.QueryEscape(query)+"&region="+url.QueryEscape(region), nil, 200)
		var res struct {
			Data answer `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res.Data
	}
	before := ask(admin, "南昌胜利路", "")
	if before.Count != 4 || before.Matched != 1 || len(before.Areas) != 2 || len(before.Rows) != 1 || !before.Manage || before.Rows[0].Name != "胜利路邮政所" {
		t.Fatalf("行政区和连写搜索错误 %+v", before)
	}
	if r := ask(user, "样例路", "示例市西区"); r.Manage || r.Matched != 1 || r.Rows[0].Postal != "000002" {
		t.Fatalf("地区筛选错误 %+v", r)
	}
	mod := directoryEdit{Action: "edit", ID: before.Rows[0].ID, Name: "模拟修订邮政所", Address: "江西省南昌市临时路9号", Postal: "000003"}
	change := func(cookie *http.Cookie, want int) {
		t.Helper()
		agentCall(t, s, cookie, "POST", "/api/office-directory", mod, want)
	}
	change(user, 403)
	change(admin, 200)
	change(admin, 409)
	if ask(user, "胜利路", "").Matched != 0 {
		t.Fatal("修订后仍命中旧名")
	}
	r := ask(user, "模拟修订 000003", "")
	if r.Matched != 1 || !r.Rows[0].Edited || r.Rows[0].Revision != 1 {
		t.Fatalf("FTS 修订索引错误 %+v", r)
	}
	mod.Action = "restore"
	mod.Revision = 1
	change(admin, 200)
	r = ask(user, "胜利路", "")
	if r.Matched != 1 || r.Rows[0].Edited || r.Rows[0].Revision != 2 || r.Rows[0].Postal != "330008" {
		t.Fatalf("修订恢复错误 %+v", r)
	}
	agentCall(t, s, admin, "POST", "/api/office-directory", map[string]string{"action": "import", "path": "无效"}, 400)
	agentCall(t, s, user, "POST", "/api/office-directory", map[string]string{"action": "import"}, 403)
	agentCall(t, s, admin, "POST", "/api/office-directory", map[string]string{"action": "import"}, 409)
}
