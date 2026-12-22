package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type trackingCarrier struct {
	label           string
	id17            int
	code51, code100 string
}

var trackingCarriers = map[string]trackingCarrier{
	"china-post": {"中国邮政", 3011, "china-post", "youzhengguonei"},
	"sf":         {"顺丰速运", 100012, "sf-express", "shunfeng"},
	"yto":        {"圆通速递", 190157, "yto", "yuantong"},
	"zto":        {"中通快递", 190455, "zto", "zhongtong"},
	"ups":        {"UPS", 100002, "ups", "ups"},
	"fedex":      {"FedEx", 100003, "fedex", "fedex"},
}

type trackingEvent struct {
	Time        string `json:"time"`
	Description string `json:"description"`
	Location    string `json:"location"`
}
type trackingResult struct {
	Status    string          `json:"status"`
	Delivered bool            `json:"delivered"`
	Events    []trackingEvent `json:"events"`
}

type trackingCredential struct{ key, customer string }

var trackingSecretPattern = regexp.MustCompile(`^[!-~]{1,256}$`)

func trackingCredentials(provider string) (trackingCredential, bool) {
	var secret trackingCredential
	switch provider {
	case "17track":
		secret.key = os.Getenv("POSTMARK_17TRACK_KEY")
	case "51tracking":
		secret.key = os.Getenv("POSTMARK_51TRACKING_KEY")
	case "kuaidi100":
		secret.key = os.Getenv("POSTMARK_KUAIDI100_KEY")
		secret.customer = os.Getenv("POSTMARK_KUAIDI100_CUSTOMER")
		if !trackingSecretPattern.MatchString(secret.customer) {
			return trackingCredential{}, false
		}
	default:
		return secret, false
	}
	return secret, trackingSecretPattern.MatchString(secret.key)
}

// 对外只允许固定服务地址，禁止自动重定向、原始响应和错误消息进入缓存。
func trackingClient(transport http.RoundTripper) *http.Client {
	return &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

type trackingReply map[string]any

func object(v any) trackingReply                     { m, _ := v.(map[string]any); return m }
func (v trackingReply) obj(key string) trackingReply { return object(v[key]) }
func (v trackingReply) list(key string) []any        { list, _ := v[key].([]any); return list }
func (v trackingReply) first(key string) trackingReply {
	items := v.list(key)
	if len(items) == 0 {
		return nil
	}
	return object(items[0])
}
func (v trackingReply) str(keys ...string) string {
	for _, key := range keys {
		switch x := v[key].(type) {
		case string:
			if x != "" {
				return x
			}
		case json.Number:
			return x.String()
		}
	}
	return ""
}
func (v trackingReply) rejection() error {
	code := v.obj("meta").str("code")
	if code == "" {
		code = v.str("returnCode", "status", "code")
	}
	message := strings.ToLower(v.obj("meta").str("message") + v.str("message") + v.obj("data").first("rejected").obj("error").str("message"))
	switch {
	case code == "4021" || strings.Contains(message, "quota") || strings.Contains(message, "余额") || strings.Contains(message, "额度"):
		return errors.New("quota")
	case code == "429" || strings.Contains(message, "frequency") || strings.Contains(message, "频率"):
		return errors.New("rate")
	case code == "401" || code == "403" || code == "503" || code == "600" || code == "601" || strings.Contains(message, "token") || strings.Contains(message, "unauthori") || strings.Contains(message, "签名"):
		return errors.New("credentials")
	case code == "4014" || code == "4015" || code == "4032" || code == "408":
		return errors.New("number")
	case code == "500":
		return errors.New("no_trace")
	}
	return errors.New("provider")
}

func trackingRequest(ctx context.Context, client *http.Client, target, header, key string, body []byte) (trackingReply, error) {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("number")
	}
	req.Header.Set("Content-Type", "application/json")
	if header != "" {
		req.Header.Set(header, key)
	} else {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("network")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return nil, errors.New("credentials")
	case 429:
		return nil, errors.New("rate")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 && res.StatusCode < 400 || res.StatusCode >= 500 {
		return nil, errors.New("provider")
	}
	const max = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(raw) > max || !json.Valid(raw) {
		return nil, errors.New("provider")
	}
	var reply trackingReply
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&reply) != nil || reply == nil {
		return nil, errors.New("provider")
	}
	if res.StatusCode >= 400 {
		return nil, reply.rejection()
	}
	return reply, nil
}

func trackingLookup(ctx context.Context, client *http.Client, provider string, secret trackingCredential, carrier, number string) (trackingResult, error) {
	result := trackingResult{Status: "等待物流商回传", Events: []trackingEvent{}}
	service, ok := trackingCarriers[carrier]
	if !ok {
		return result, errors.New("number")
	}
	seen := map[trackingEvent]bool{}
	trim := func(value string, n int) string {
		for _, secret := range []string{secret.key, secret.customer} {
			if secret != "" && strings.Contains(value, secret) {
				return ""
			}
		}
		runes := []rune(strings.TrimSpace(value))
		return string(runes[:min(len(runes), n)])
	}
	add := func(date, description, location string) {
		e := trackingEvent{trim(date, 64), trim(description, 800), trim(location, 160)}
		if e.Description != "" && !seen[e] {
			result.Events = append(result.Events, e)
			seen[e] = true
		}
	}
	status := "pending"
	switch provider {
	case "17track":
		const base = "https://api.17track.net/track/v2.4/"
		body, _ := json.Marshal([]map[string]any{{"carrier": service.id17, "number": number}})
		reply, err := trackingRequest(ctx, client, base+"gettrackinfo", "17token", secret.key, body)
		if err != nil {
			return result, err
		}
		data := reply.obj("data")
		if data.first("rejected").obj("error").str("code") == "-18019902" {
			reg, err := trackingRequest(ctx, client, base+"register", "17token", secret.key, body)
			if err != nil {
				return result, err
			}
			d := reg.obj("data")
			if len(d.list("accepted")) > 0 || d.first("rejected").obj("error").str("code") == "-18019901" {
				return result, nil
			}
			return result, reg.rejection()
		}
		item := data.first("accepted")
		if reply.str("code") != "0" || item.str("number") != number {
			return result, reply.rejection()
		}
		info := item.obj("track_info")
		status = info.obj("latest_status").str("status")
		appendEvent := func(e trackingReply) { add(e.str("time_utc", "time_iso"), e.str("description"), e.str("location")) }
		for _, p := range info.obj("tracking").list("providers") {
			for _, e := range object(p).list("events") {
				appendEvent(object(e))
			}
		}
		if len(result.Events) == 0 {
			appendEvent(info.obj("latest_event"))
		}
	case "51tracking":
		const base = "https://api.51tracking.com/v2/trackings/"
		reply, err := trackingRequest(ctx, client, base+service.code51+"/"+url.PathEscape(number), "Tracking-Api-Key", secret.key, nil)
		if err != nil {
			return result, err
		}
		code := reply.obj("meta").str("code")
		if code == "4017" || code == "4031" {
			body, _ := json.Marshal(map[string]string{"tracking_number": number, "carrier_code": service.code51})
			reg, err := trackingRequest(ctx, client, base+"post", "Tracking-Api-Key", secret.key, body)
			if err != nil {
				return result, err
			}
			switch reg.obj("meta").str("code") {
			case "200", "201", "4016":
				return result, nil
			}
			return result, reg.rejection()
		}
		item := reply.obj("data")
		if row := item.first("items"); row != nil {
			item = row
		} else if row := reply.first("data"); row != nil {
			item = row
		}
		if code != "200" || item.str("tracking_number") != number {
			return result, reply.rejection()
		}
		status = item.str("status")
		for _, side := range []string{"origin_info", "destination_info"} {
			for _, v := range item.obj(side).list("trackinfo") {
				e := object(v)
				add(e.str("Date"), e.str("StatusDescription"), e.str("Details"))
			}
		}
	case "kuaidi100":
		params, _ := json.Marshal(map[string]string{"com": service.code100, "num": number})
		// 快递 100 标准查询接口的签名格式。
		sign := md5.Sum([]byte(string(params) + secret.key + secret.customer))
		form := url.Values{"customer": {secret.customer}, "param": {string(params)}, "sign": {strings.ToUpper(hex.EncodeToString(sign[:]))}}
		reply, err := trackingRequest(ctx, client, "https://poll.kuaidi100.com/poll/query.do", "", "", []byte(form.Encode()))
		if err != nil {
			return result, err
		}
		if reply.str("status") != "200" || reply.list("data") == nil || reply.str("nu") != "" && reply.str("nu") != number {
			return result, reply.rejection()
		}
		states := []string{"在途", "揽收", "疑难", "已签收", "退签", "派件", "退回", "转投", "清关"}
		i, err := strconv.Atoi(reply.str("state"))
		status = "运输中"
		if err == nil && i >= 0 && i < len(states) {
			status = states[i]
		}
		for _, v := range reply.list("data") {
			e := object(v)
			add(e.str("ftime", "time"), e.str("context"), e.str("areaName"))
		}
	default:
		return result, errors.New("provider")
	}
	labels := map[string]string{"pending": "等待物流商回传", "notfound": "暂无轨迹", "intransit": "运输中", "transit": "运输中", "delivered": "已签收", "outfordelivery": "派送中", "pickup": "待取件", "availableforpickup": "待取件", "exception": "运输异常", "expired": "跟踪已过期"}
	if label := labels[strings.ToLower(status)]; label != "" {
		result.Status = label
	} else if safe := trim(status, 64); safe != "" {
		result.Status = safe
	}
	result.Delivered = result.Status == "已签收"
	sort.SliceStable(result.Events, func(i, j int) bool { return result.Events[i].Time > result.Events[j].Time })
	result.Events = result.Events[:min(100, len(result.Events))]
	return result, nil
}
