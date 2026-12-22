package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type trackTransport func(*http.Request) (*http.Response, error)

func (f trackTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func trackReply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}

func TestTrackingProviders(t *testing.T) {
	ctx := context.Background()
	for _, test := range []struct{ provider, host, header, body string }{
		{"17track", "api.17track.net", "17token", `{"code":0,"data":{"accepted":[{"number":"TEST001","track_info":{"latest_status":{"status":"Delivered"},"latest_event":{"time_utc":"2020","description":"已签收"}}}]}}`},
		{"51tracking", "api.51tracking.com", "Tracking-Api-Key", `{"meta":{"code":200},"data":{"items":[{"tracking_number":"TEST001","status":"delivered","origin_info":{"trackinfo":[{"Date":"2020","StatusDescription":"已签收"}]},"destination_info":{"trackinfo":[{"Date":"2020","StatusDescription":"已签收"}]}}]}}`},
		{"kuaidi100", "poll.kuaidi100.com", "", `{"nu":"TEST001","status":"200","state":"3","data":[{"ftime":"2020","context":"已签收"}]}`},
	} {
		t.Run(test.provider, func(t *testing.T) {
			key := "test-key-" + test.provider
			call := trackingClient(trackTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Scheme != "https" || r.URL.Host != test.host {
					t.Fatal("发往错误的服务商")
				}
				if test.header != "" && r.Header.Get(test.header) != key {
					t.Fatal("接口密钥未按服务商传递")
				}
				if test.header == "" {
					raw, err := io.ReadAll(r.Body)
					if err != nil {
						t.Fatal(err)
					}
					form, err := url.ParseQuery(string(raw))
					if err != nil || form.Get("customer") != "customer-test" || len(form.Get("sign")) != 32 || !strings.Contains(form.Get("param"), "TEST001") {
						t.Fatal("查询请求签名字段缺失")
					}
				}
				return trackReply(test.body), nil
			}))
			result, err := trackingLookup(ctx, call, test.provider, trackingCredential{key, "customer-test"}, "china-post", "TEST001")
			if err != nil || !result.Delivered || len(result.Events) != 1 || result.Events[0].Description != "已签收" {
				t.Fatalf("轨迹解析失败 %v %+v", err, result)
			}
		})
	}
}

func TestTrackingRegistration(t *testing.T) {
	for _, provider := range []string{"17track", "51tracking"} {
		calls := 0
		client := trackingClient(trackTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if provider == "17track" {
				if calls == 1 {
					return trackReply(`{"data":{"rejected":[{"error":{"code":-18019902}}]}}`), nil
				}
				return trackReply(`{"data":{"accepted":[{"number":"TEST001"}]}}`), nil
			}
			if calls == 1 {
				return trackReply(`{"meta":{"code":4017}}`), nil
			}
			return trackReply(`{"meta":{"code":201}}`), nil
		}))
		result, err := trackingLookup(context.Background(), client, provider, trackingCredential{"test-key", ""}, "china-post", "TEST001")
		if err != nil || calls != 2 || result.Status != "等待物流商回传" {
			t.Fatal("未登记单号自动创建失败")
		}
	}
	client := trackingClient(trackTransport(func(r *http.Request) (*http.Response, error) {
		return trackReply(`{"meta":{"code":4021,"message":"quota test-private"}}`), nil
	}))
	if _, err := trackingLookup(context.Background(), client, "51tracking", trackingCredential{"test-private", ""}, "china-post", "TEST001"); err == nil || err.Error() != "quota" {
		t.Fatal("服务商原始错误未脱敏")
	}
}

func TestTrackingSegments(t *testing.T) {
	s := coreDemo(t)
	admin := coreLogin(t, s, "admin", "Local1234!")
	member := coreLogin(t, s, "demo", "Demo1234!")
	call := "/api/letter-tracking?id=2&leg="
	coreRequest(t, s, nil, "GET", call+"outbound", "", 401)
	coreRequest(t, s, member, "POST", call+"outbound", "{}", 403)
	coreRequest(t, s, member, "GET", call+"return&owner=root", "", 403)
	coreRequest(t, s, admin, "POST", "/api/letter-tracking?id=3", "{}", 422)
	first, _ := coreRequest(t, s, admin, "POST", call+"outbound", "{}", 200)
	if first["simulated"] != true || first["number"] != "DEMOOUTBOUND02" || first["result"] == nil {
		t.Fatal("演示寄出轨迹未生成")
	}
	coreRequest(t, s, admin, "POST", call+"outbound", "{}", 429)
	before, _ := coreRequest(t, s, admin, "GET", call+"return", "", 200)
	if before["result"] != nil {
		t.Fatal("回邮与寄出缓存串用")
	}
	other, _ := coreRequest(t, s, member, "GET", call+"outbound", "", 200)
	if other["result"] != nil {
		t.Fatal("成员可读取管理员物流缓存")
	}
	coreRequest(t, s, admin, "POST", call+"return", "{}", 200)
	db, err := demoLetters(&RequestContext{Server: s, User: User{ID: "root"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO postmark_dispatch_batches(batch_no,tracking_number,sent_date,carrier,status) VALUES('BATCH001','DEMO-BATCH','2021-01-01','sf','sent')`); err != nil {
		t.Fatal(err)
	}
	batch, _ := coreRequest(t, s, admin, "POST", "/api/letter-tracking?leg=batch&batch_no=BATCH001", "{}", 200)
	if batch["carrier"] != "顺丰速运" || batch["number"] != "DEMO-BATCH" {
		t.Fatal("回寄批次错误")
	}
	if _, err = db.Exec("UPDATE postmark_letters SET tracking_number='7000123456789' WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	plain, _ := coreRequest(t, s, admin, "GET", call+"outbound", "", 200)
	if plain["service"] != "平信" || plain["can_refresh"] != false || plain["result"] != nil {
		t.Fatal("平信不应显示缓存或发起查询")
	}
	coreRequest(t, s, admin, "PUT", "/api/tracking-settings", `{"provider":"51tracking","interval_minutes":45,"auto_enabled":true,"participant_refresh":true,"plain_prefixes":"7000"}`, 200)
	clean, _ := coreRequest(t, s, admin, "GET", call+"return", "", 200)
	if clean["result"] != nil {
		t.Fatal("切换服务商后使用了旧提供商轨迹")
	}
	updated, _ := coreRequest(t, s, admin, "POST", call+"return&scheduled=1", "{}", 200)
	if updated["auto_due"] == nil {
		t.Fatal("缺少下次自动刷新时间")
	}
	coreRequest(t, s, admin, "POST", call+"return&scheduled=1", "{}", 429)
	coreRequest(t, s, member, "POST", call+"return&participant=1", "{}", 403)
	memberDB, err := demoLetters(&RequestContext{Server: s, User: User{ID: demoUserID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = memberDB.Exec("UPDATE postmark_letters SET tracking_number='DEMO-MEMBER-001' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	coreRequest(t, s, member, "POST", "/api/letter-tracking?id=1&participant=1", "{}", 200)
}
