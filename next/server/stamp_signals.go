package main

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// 只在当前账号内复用核对过的来源。网点名称、邮编和寄达地址每次仍从名录读取。
type stampSignal struct {
	Place     *stampLocation `json:"location,omitempty"`
	Reference string         `json:"reference,omitempty"`
	Region    string         `json:"region"`
	Office    string         `json:"office"`
	Identity  string         `json:"office_id"`
	Mark      stampOption    `json:"stamp"`
	Verified  int64          `json:"checked"`
}

func (s stampSignal) valid() bool {
	if s.Mark.Link == nil || s.Mark.Review || s.Identity == "" || s.Verified <= 0 || s.Verified > time.Now().Unix()+300 {
		return false
	}
	if s.Mark.Until != "" && s.Mark.Until < letterToday() {
		return false
	}
	return s.Verified >= time.Now().AddDate(0, 0, -30).Unix()
}
func signalID(o stampOffice) string { return directoryID(o.Region, o.Name, o.Address) }
func signalKey(s stampSignal) string {
	return authDigest(strings.Join([]string{s.Identity, s.Mark.Kind, cleanStampName(s.Mark.Name), s.Mark.Number}, "\x00"))
}
func saveSignal(c *RequestContext, tx *sql.Tx, signal stampSignal) error {
	key := signalKey(signal)
	var old stampSignal
	rev, err := c.journalGet(tx, "signal", key, &old)
	if err != nil {
		return err
	}
	return c.journalPut(tx, "signal", key, rev, signal)
}
func findSignals(c *RequestContext) []stampSignal {
	if c.User.ID == "" || c.User.Demo || !c.Allow("cards") {
		return nil
	}
	rows, err := c.journalList("signal")
	if err != nil {
		return nil
	}
	var out []stampSignal
	for _, row := range rows {
		var s stampSignal
		if json.Unmarshal(row.Body, &s) == nil && s.valid() {
			out = append(out, s)
		}
	}
	return out
}
func signalGuides(c *RequestContext, r *guideResult) {
	for _, s := range findSignals(c) {
		if s.Place != nil {
			r.addPlace(c, locationSignal(s))
			continue
		}
		if s.Mark.Kind != r.StampKind || !areaAgrees(s.Region, r.Region) || cleanTarget(s.Mark.Name) != cleanTarget(r.Keyword) {
			continue
		}
		o, ok := stampCatalogMatch(c, s.Region, s.Office)
		if !ok || o.Edited || s.Identity != signalID(o) {
			continue
		}
		src := *s.Mark.Link
		src.Index = 31001 + len(r.Sources)
		r.Sources = append(r.Sources, src)
		o.Source = s.Mark.Source + " · 站内名录"
		o.Detail = "已核对来源，请于寄出前再确认受理条件。"
		o.Citation = src.Index
		o.ValidFrom = s.Mark.From
		o.ValidUntil = s.Mark.Until
		o.Mail = s.Mark.Mail
		if s.Mark.From != "" && s.Mark.From > letterToday() {
			r.Leads = append(r.Leads, guideLead{s.Office, src, "尚未启用 · " + s.Mark.From})
			continue
		}
		r.Candidates = append(r.Candidates, o)
		if len(r.Candidates) >= 8 {
			break
		}
	}
}
func signalCity(c *RequestContext, name string) string {
	var city string
	for _, s := range findSignals(c) {
		if cleanTarget(s.Mark.Name) != cleanTarget(name) {
			continue
		}
		if city != "" && city != s.Region {
			return ""
		}
		city = s.Region
	}
	return city
}
func signalOffice(c *RequestContext, r *officeStampResult) bool {
	if r.Office == nil || r.Office.Edited {
		return false
	}
	id := signalID(*r.Office)
	found := false
	for _, s := range findSignals(c) {
		if s.Place != nil || s.Identity != id {
			continue
		}
		r.add(s.Mark)
		found = true
	}
	return found
}
func hasSignalHit(r *guideResult) bool {
	return slices.ContainsFunc(r.Locations, func(v locationHit) bool { return v.active() }) || slices.ContainsFunc(r.Candidates, func(o stampOffice) bool { return o.Citation >= 31001 })
}

// 明确指定城市、戳名和类别的单一查戳问题可在站内直接命中。
// 额外地标、数量、纠正或主动联网仍需走原有上下文和搜索流程。
func localSignalDraft(c *RequestContext, text string) *agentDraft {
	kind := guideCategory(text)
	if kind == "" || agentHas(text, "联网", "重新", "小红书", "百度", "搜索网页", "明信片", "加一", "几张", "附近", "都要", "回收", "寄出", "这个", "那个", "改为", "不要", "不是", "别用") || agentQuantityRE.MatchString(text) {
		return nil
	}
	pure := strings.NewReplacer("帮我", "", "请问", "", "请查", "", "想求", "", "我要求", "", "查一下", "", "查找", "", "哪里盖", "", "哪里可以盖", "", "在哪里盖", "", "在哪盖", "", "哪个邮局能盖", "", "能在哪盖", "", "有吗", "", "有什么", "", "查戳", "", "求戳", "", "求一个", "", "查", "", "找", "", "的", "", "？", "", "?", "", "，", "", ",", "", "。", "", " ", "").Replace(text)
	pure = strings.ReplaceAll(strings.ReplaceAll(pure, kind, ""), strings.ReplaceAll(kind, "日", ""), "")
	var found *agentDraft
	for _, r := range findSignals(c) {
		if r.Mark.Kind != kind || len([]rune(r.Mark.Name)) < 2 {
			continue
		}
		office := stampOffice{Region: r.Region, Name: r.Office}
		city, _ := officeAreaNames(office)
		simpleName := strings.ReplaceAll(r.Mark.Name, "的", "")
		if city == "" || pure != city+simpleName && pure != strings.TrimSuffix(city, "市")+simpleName && pure != r.Region+simpleName {
			continue
		}
		if found != nil && (found.Region != city || found.StampName != r.Mark.Name) {
			return nil
		}
		if r.Place == nil {
			if o, ok := stampCatalogMatch(c, r.Region, r.Office); !ok || signalID(o) != r.Identity {
				continue
			}
		}
		found = &agentDraft{Region: city, Keyword: r.Mark.Name, StampName: r.Mark.Name, StampKind: kind, Items: []agentItem{{Participant: "本人", StampName: r.Mark.Name + "（" + kind + "）"}}}
	}
	return found
}
