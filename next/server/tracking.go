package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/letter-tracking", letterTracking)
		s.Handle("POST /api/letter-tracking", letterTracking)
	})
}

var trackingNumberRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)
var plainNumberRE = regexp.MustCompile(`^[0-9]{13}$`)
var trackingLegs = map[string]struct{ table, cache, key, carrier, number, finished string }{
	"outbound": {"letters", "tracking_cache", "letter_id", "outbound_carrier", "tracking_number", "returned_date"},
	"return":   {"letters", "return_tracking", "letter_id", "return_carrier", "return_tracking_number", "returned_date"},
	"batch":    {"dispatch_batches", "batch_tracking", "batch_id", "carrier", "tracking_number", "delivered_date"},
}

type trackingQuery struct {
	owner, participant, leg, batch      string
	id                                  int64
	admin, allow, scheduled, configured bool
	options                             trackingOptions
}
type trackingRecord struct {
	id                                                      int64
	carrier, number, sent, finished, fingerprint, lastError string
	attempted, updated                                      int64
	delivered                                               bool
	result                                                  *trackingResult
}

func (tq trackingQuery) load(t *letterStore) (*letterStore, trackingRecord, error) {
	var r trackingRecord
	leg := trackingLegs[tq.leg]
	if tq.participant != "" {
		query := "SELECT 1 FROM " + t.shared("pool_shares") + " WHERE participant_id=? AND owner=?"
		args := []any{tq.participant, tq.owner}
		if tq.leg != "batch" {
			query += " AND letter_id=?"
			args = append(args, tq.id)
		}
		var found int
		err := t.one(query+" LIMIT 1", args...).Scan(&found)
		if err == sql.ErrNoRows {
			return nil, r, apiError(403, "没有此信件的参与权限。")
		}
		if err != nil {
			return nil, r, err
		}
	}
	store, err := t.ownerStore(tq.owner)
	if err != nil {
		return nil, r, err
	}
	query := "SELECT id," + leg.carrier + "," + leg.number + ",COALESCE(sent_date,''),COALESCE(" + leg.finished + ",'') FROM " + store.table(leg.table)
	var args []any
	if tq.leg == "batch" {
		query += " WHERE batch_no=?"
		args = append(args, tq.batch)
		if tq.participant != "" {
			query += " AND participant_id=?"
			args = append(args, tq.participant)
		}
	} else {
		query += " WHERE id=? AND record_kind='postmark'"
		args = append(args, tq.id)
	}
	err = store.one(query+store.lock(), args...).Scan(&r.id, &r.carrier, &r.number, &r.sent, &r.finished)
	if err == sql.ErrNoRows {
		return nil, r, apiError(403, "无法查看此物流记录。")
	}
	if err != nil {
		return nil, r, err
	}
	if _, ok := trackingCarriers[r.carrier]; !ok {
		return nil, r, apiError(422, "物流公司无效。")
	}
	// 三段表分别存放。变更服务商、承运方或运单后，不再沿用原轨迹。
	r.fingerprint = authDigest(tq.options.Provider + "|" + r.carrier + "|" + r.number)
	var raw []byte
	err = store.one("SELECT updated,attempted,result,delivered,last_error FROM "+store.table(leg.cache)+" WHERE "+leg.key+"=? AND fingerprint=?"+store.lock(), r.id, r.fingerprint).
		Scan(&r.updated, &r.attempted, &raw, &r.delivered, &r.lastError)
	if err != nil && err != sql.ErrNoRows {
		return nil, r, err
	}
	if len(raw) > 0 {
		var result trackingResult
		if err = json.Unmarshal(raw, &result); err != nil {
			return nil, r, err
		}
		r.result = &result
	}
	return store, r, nil
}

func (tq trackingQuery) reason(r trackingRecord) (string, string) {
	service := "快递"
	if r.carrier == "china-post" {
		service = "挂号件"
		if r.number == "" {
			service = "平信"
		}
		if plainNumberRE.MatchString(r.number) {
			for _, p := range strings.Split(tq.options.Prefixes, ",") {
				if p != "" && strings.HasPrefix(r.number, p) {
					service = "平信"
					break
				}
			}
		}
	}
	switch {
	case r.sent == "":
		return service, "尚未登记寄出"
	case service == "平信":
		return service, "平信不提供物流轨迹"
	case r.number == "":
		return service, "尚未填写物流单号"
	case !trackingNumberRE.MatchString(r.number):
		return service, "请核对物流单号格式"
	case tq.options.Provider == "":
		return service, "管理员尚未启用查询接口"
	case !tq.configured:
		return service, "当前物流接口未配置"
	}
	return service, ""
}

func (tq trackingQuery) cooldown() int64 {
	if tq.scheduled {
		return int64(tq.options.Interval) * 60
	}
	if tq.options.Provider == "kuaidi100" {
		return 1800
	}
	return 60
}

func (tq trackingQuery) snapshot(r trackingRecord, demo bool) map[string]any {
	service, reason := tq.reason(r)
	canRefresh := tq.allow && reason == ""
	data := map[string]any{"carrier": trackingCarriers[r.carrier].label, "number": r.number, "service": service,
		"reason": reason, "can_refresh": canRefresh, "last_error": "", "refresh_after": nil, "auto_due": nil,
		"updated_at": nil, "result": nil, "simulated": demo}
	if r.sent == "" || service == "平信" || r.number == "" {
		return data
	}
	stamp := func(unix int64) string { return time.Unix(unix, 0).UTC().Format(time.RFC3339) }
	if tq.admin {
		data["last_error"] = r.lastError
		if tq.options.AutoEnabled && r.finished == "" && !r.delivered && r.attempted > 0 {
			data["auto_due"] = stamp(r.attempted + int64(tq.options.Interval)*60)
		}
	}
	if canRefresh && r.attempted > 0 {
		data["refresh_after"] = stamp(r.attempted + tq.cooldown())
	}
	if r.updated > 0 {
		data["updated_at"] = stamp(r.updated)
		data["result"] = r.result
	}
	return data
}

func (tq trackingQuery) refresh(c *RequestContext, secret trackingCredential) error {
	if !tq.allow {
		return apiError(403, "当前账号仅可查看物流缓存。")
	}
	if tq.scheduled && (!tq.admin || !tq.options.AutoEnabled) {
		return apiError(403, "未授权定时刷新。")
	}
	leg := trackingLegs[tq.leg]
	now := time.Now().Unix()
	// 先占用刷新时隙，再调用外部接口。不能让外部网络请求长时间锁住信件。
	r, err := withLetters(c, true, func(t *letterStore) (trackingRecord, error) {
		store, r, err := tq.load(t)
		if err != nil {
			return r, err
		}
		if _, reason := tq.reason(r); reason != "" {
			return r, apiError(422, reason)
		}
		if tq.scheduled && (r.finished != "" || r.delivered) {
			return r, apiError(409, "此物流行程已结束。")
		}
		if wait := r.attempted + tq.cooldown() - now; wait > 0 {
			c.W.Header().Set("Retry-After", strconv.FormatInt(wait, 10))
			return r, apiError(429, "刚刚查询过，请稍后再刷新。")
		}
		table := store.table(leg.cache)
		if err = store.exec("DELETE FROM "+table+" WHERE "+leg.key+"=? AND fingerprint<>?", r.id, r.fingerprint); err != nil {
			return r, err
		}
		err = c.upsert(store.tx, table, leg.key, "fingerprint,attempted", r.id, r.fingerprint, now)
		return r, err
	})
	if err != nil {
		return err
	}
	var result trackingResult
	if c.Server.Demo {
		result = trackingResult{Status: "运输中", Events: []trackingEvent{{dbTime(time.Now()), "演示件已到达处理中心", "模拟分拨中心"}}}
	} else {
		result, err = trackingLookup(c.Context(), trackingClient(nil), tq.options.Provider, secret, r.carrier, r.number)
	}
	// 回写必须仍然对应本次单号、刷新时刻及参与关系，防止覆盖更新后的记录。
	failure := ""
	if err != nil {
		failure = err.Error()
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Context()), 5*time.Second)
	defer cancel()
	final := *c
	final.R = c.R.WithContext(ctx)
	_, err = withLetters(&final, true, func(t *letterStore) (bool, error) {
		store, latest, err := tq.load(t)
		if err != nil {
			return false, err
		}
		if latest.fingerprint != r.fingerprint || latest.attempted != now || latest.id != r.id {
			return false, apiError(409, "运单已变更，请重新查看。")
		}
		table := store.table(leg.cache)
		where := " WHERE " + leg.key + "=? AND fingerprint=? AND attempted=?"
		if failure != "" {
			return false, store.exec("UPDATE "+table+" SET last_error=?"+where, failure, r.id, r.fingerprint, now)
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return false, err
		}
		return true, store.exec("UPDATE "+table+" SET last_error='',updated=?,delivered=?,result=?"+where, time.Now().Unix(), result.Delivered, string(raw), r.id, r.fingerprint, now)
	})
	if err != nil {
		return err
	}
	if failure != "" {
		return apiError(503, "物流查询失败，请检查凭据、额度及单号后重试。")
	}
	return nil
}

func letterTracking(c *RequestContext) error {
	q := c.R.URL.Query()
	tq := trackingQuery{owner: q.Get("owner"), leg: q.Get("leg"), batch: q.Get("batch_no"), scheduled: q.Get("scheduled") == "1"}
	if tq.leg == "" {
		tq.leg = "outbound"
	}
	if tq.owner == "" {
		tq.owner = c.User.ID
	}
	if _, ok := trackingLegs[tq.leg]; !ok || tq.owner != "root" && !userIDPattern.MatchString(tq.owner) {
		return apiError(422, "物流行程或所属账号无效。")
	}
	if tq.leg == "batch" {
		if tq.batch == "" || len(tq.batch) > 32 {
			return apiError(422, "请选择寄回批次。")
		}
	} else {
		id, err := letterID(c, "id")
		if err != nil {
			return err
		}
		tq.id = id
	}
	opt := &tq.options
	if err := c.Server.accounts.QueryRowContext(c.Context(), "SELECT provider,auto_enabled,participant_refresh,interval_minutes,plain_prefixes FROM postmark_tracking_settings WHERE id=1").Scan(&opt.Provider, &opt.AutoEnabled, &opt.ParticipantRefresh, &opt.Interval, &opt.Prefixes); err != nil {
		return err
	}
	if err := opt.validate(); err != nil {
		return err
	}
	tq.admin = c.User.Root && !q.Has("participant")
	tq.allow = tq.admin
	if q.Has("participant") || (!tq.admin && (tq.owner != c.User.ID || !c.Allow("cards"))) {
		identity, err := claimParticipant(c)
		if err != nil {
			return err
		}
		if identity == "" {
			return apiError(403, "请先验证参与邮箱。")
		}
		tq.participant = identity
		tq.allow = opt.ParticipantRefresh
	}
	var secret trackingCredential
	if c.Server.Demo {
		tq.configured = opt.Provider != ""
	} else {
		secret, tq.configured = trackingCredentials(opt.Provider)
	}
	if c.R.Method == "POST" {
		if err := tq.refresh(c, secret); err != nil {
			return err
		}
	}
	data, err := withLetters(c, false, func(t *letterStore) (map[string]any, error) {
		_, r, err := tq.load(t)
		if err != nil {
			return nil, err
		}
		return tq.snapshot(r, c.Server.Demo), nil
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return apiError(404, "未找到物流记录。")
		}
		return err
	}
	return c.JSON(200, data)
}
