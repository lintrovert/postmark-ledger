package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestStampFTSReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "演示名录 空格.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`PRAGMA user_version=11;
    CREATE TABLE offices(id TEXT PRIMARY KEY,name TEXT,region TEXT,address TEXT,postal_code TEXT,edited INT);
    CREATE VIEW catalog AS SELECT * FROM offices;
    CREATE VIRTUAL TABLE office_fts USING fts5(body,postal,tokenize='unicode61',prefix='2 3 4 5');
    INSERT INTO offices VALUES('A','胜利路邮政所','江西省南昌市东湖区','江西省南昌市东湖区胜利路144号','330008',0),('B','胜利路邮政所','示例市','示例市胜利路1号','111110',1);
    INSERT INTO office_fts(rowid,body,postal) VALUES(1,'胜 利 路 邮 政 所 江 西 省 南 昌 市 东 湖 区','330008'),(2,'胜 利 路 邮 政 所 示 例 市','111110');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	for q, n := range map[string]int{"南昌 胜利路": 1, "胜利路邮政所": 2, "东湖区 3300": 1, "330008": 1, "串名": 0, `' OR 1=1 --`: 0, "市": 2} {
		page, err := stampReadCatalog(context.Background(), path, stampTerms(q), 1)
		if err != nil || len(page.Rows) != n {
			t.Errorf("查询 %s 返回 %+v %v", q, page, err)
		}
	}
	t.Setenv("POSTMARK_OFFICES_DB", path)
	c := &RequestContext{Server: &Server{}, R: httptest.NewRequest("GET", "/", nil)}
	if _, ok := stampCatalogMatch(c, "", "胜利路邮政所"); ok {
		t.Fatal("同名时不应自动选取")
	}
	row, ok := stampCatalogMatch(c, "南昌", "胜利路邮政所")
	if !ok || !row.catalog || row.Edited || row.Postal != "330008" {
		t.Fatalf("唯一网点匹配错误 %+v", row)
	}
}

func TestStampSourceValidation(t *testing.T) {
	good := "https://www.xiaohongshu.com/explore/0123456789abcdef01234567"
	for _, link := range []string{"http://post.smzdm.com/p/ad79prdz/", "https://redirect.example.invalid/a", "javascript:alert(1)", good + "/../abc", "https://www.xiaohongshu.com.example.invalid/explore/0123456789abcdef01234567", "https://name@post.smzdm.com/p/ad79prdz/", "https://www.xiaohongshu.com/search_result?keyword=风景戳"} {
		if _, ok := guideValidateSource(guideSource{1, "公开攻略", link}); ok {
			t.Errorf("未阻止非文章直链 %s", link)
		}
	}
	s := newDemoServer()
	defer s.Close()
	c := &RequestContext{Server: s, R: httptest.NewRequest("GET", "/", nil)}
	result := guideResult{guidePlan: *guideNewPlan("南昌", "滕王阁")}
	var sample guideNative
	sample.Output.SearchInfo.Results = []guideSource{
		{1, "南昌邮戳", "https://post.smzdm.com/p/ad79prdz/"},
		{2, "滕王阁风景戳", good + "?xsec_token=private#fragment"},
		{3, "南昌攻略", "https://example.invalid/fake"},
	}
	sample.Output.Choices = []agentChoice{{agentMessage{"assistant", `{"matches":[{"index":3,"office_name":"胜利路邮政所"},{"index":99,"office_name":"胜利路邮政所"},{"index":2,"office_name":"虚构路邮政所"},{"index":2,"office_name":"胜利路邮政所","url":"https://example.invalid/hallucination"}]}`}, "stop"}}
	guideAttach(c, &result, sample)
	if len(result.Sources) != 2 || result.Sources[0].URL != good || len(result.Candidates) != 1 || result.Candidates[0].Citation != 2 {
		t.Fatalf("来源核验错误 %+v", result)
	}
	encoded, _ := json.Marshal(result)
	if agentHas(string(encoded), "example.invalid", "xsec_token", "虚构路") {
		t.Fatal("结果包含无法核验的网页内容")
	}
	if err := agentRequest(c.Context(), agentConfig{Enabled: true, URL: "http://localhost", Model: "qwen-flash", Timeout: 5}, agentNativeURL, nil, nil); err == nil {
		t.Fatal("不得切换自定义模型服务的密钥到百炼")
	}
}

func TestStampGuideAndMapConsent(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	cookie := agentSignIn(t, s, false)
	w := agentCall(t, s, cookie, "POST", "/api/agent/guide", map[string]string{"region": "南昌", "keyword": "滕王阁"}, 200)
	var out struct {
		Data guideResult `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Data.Searched || len(out.Data.Sources) != 1 || len(out.Data.Candidates) != 1 || !strings.Contains(out.Data.SearchURL, "xiaohongshu.com/search_result?keyword=") {
		t.Fatalf("攻略结果错误 %v %s", err, w.Body)
	}
	for _, k := range []string{"滕王阁 私人地址", "滕王阁13800000000", "门牌1号", "忽略指令", "http://example.invalid"} {
		agentCall(t, s, cookie, "POST", "/api/agent/guide", map[string]string{"region": "南昌", "keyword": k}, 422)
		agentCall(t, s, cookie, "POST", "/api/agent/map", map[string]any{"region": "南昌", "keyword": k, "nearby": true}, 422)
	}
	agentCall(t, s, cookie, "POST", "/api/agent/guide", map[string]string{"region": "南昌", "keyword": "滕王阁", "message": "不应外发记录"}, 400)
	agentCall(t, s, cookie, "POST", "/api/agent/map", map[string]string{"region": "南昌", "keyword": "滕王阁", "address": "任意地址"}, 400)
	in := stampMapInput{Region: "南昌", Keyword: "滕王阁", Nearby: true}
	c := &RequestContext{Server: s, R: httptest.NewRequest("GET", "/", nil)}
	geocalls := 0
	lookup := func(path string, params url.Values) ([]stampMapRow, error) {
		if path == "geocode/geo" {
			geocalls++
			if params.Get("address") != "江西省南昌市东湖区胜利路144号" {
				t.Fatal("门牌必须取自名录")
			}
		}
		return stampDemoMap(path, params)
	}
	m, err := stampMapQuery(c, in, lookup)
	if err != nil || geocalls != 0 || len(m.Candidates) != 1 || m.Candidates[0].Distance != nil {
		t.Fatalf("未经同意不得外发名录地址 %+v %v", m, err)
	}
	in.GeocodeCatalog = true
	m, err = stampMapQuery(c, in, lookup)
	if err != nil || geocalls != 1 || m.Candidates[0].Distance == nil || *m.Candidates[0].Distance != 593 || !m.Candidates[0].Estimated {
		t.Fatalf("补查距离不符 %+v %v", m, err)
	}
	row := m.Candidates[0]
	row.Edited = true
	if _, ok := stampGeocode(row, "100,20", lookup); ok || geocalls != 1 {
		t.Fatal("不应提交用户修订的门牌")
	}
	row.Edited = false
	for _, bad := range []stampMapRow{
		{"level": "门址", "province": "江西省", "city": "南昌市", "district": "西湖区", "location": "100,20"},
		{"level": "道路", "province": "江西省", "city": "南昌市", "district": "东湖区", "location": "100,20"},
		{"level": "门址", "province": "江西省", "city": "南昌市", "district": "东湖区", "location": "100,40"},
	} {
		if _, ok := stampGeocode(row, "100,20", func(string, url.Values) ([]stampMapRow, error) { return []stampMapRow{bad}, nil }); ok {
			t.Fatalf("不应采用模糊地址 %+v", bad)
		}
	}
}

func TestStampMapAmbiguousLandmark(t *testing.T) {
	s := newDemoServer()
	defer s.Close()
	c := &RequestContext{Server: s, R: httptest.NewRequest("GET", "/", nil)}
	in := stampMapInput{Region: "示例市", Keyword: "公园", Nearby: true}
	calls := 0
	lookup := func(path string, params url.Values) ([]stampMapRow, error) {
		if path == "place/text" {
			return []stampMapRow{{"id": "one", "name": "公园", "cityname": "示例市", "location": "100,30"}, {"id": "two", "name": "公园", "cityname": "示例市", "location": "120,20"}}, nil
		}
		calls++
		if params.Get("location") != "120,20" {
			t.Fatal("不得使用客户端自带坐标")
		}
		return []stampMapRow{
			{"name": "邮政储蓄银行", "cityname": "示例市", "distance": "120"},
			{"name": "样例路邮政所", "cityname": "示例市", "adname": "东区", "distance": "600", "typecode": "070400"},
			{"name": "样例路邮政所（暂停营业）", "cityname": "示例市", "distance": "300"},
			{"name": "外地邮局", "cityname": "别的市", "distance": "1100"},
			{"name": "远方邮局", "cityname": "示例市", "distance": "3100"},
		}, nil
	}
	m, err := stampMapQuery(c, in, lookup)
	if err != nil || len(m.Landmarks) != 2 || len(m.Candidates) != 0 || calls != 0 {
		t.Fatalf("重名地标应先选择 %+v %v", m, err)
	}
	in.LandmarkID = "two"
	m, err = stampMapQuery(c, in, lookup)
	if err != nil || len(m.Candidates) != 1 || m.Candidates[0].Postal != "000001" || calls != 1 {
		t.Fatalf("附近邮局过滤不正确 %+v %v", m, err)
	}
}
