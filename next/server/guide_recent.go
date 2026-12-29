package main

import (
	"slices"
	"strings"
	"time"
)

// 只保存已与名录交叉核对的公开线索，不存整段留言或参与人。
type recentStamp struct {
	owner, install, id, office, region string
	mark                               stampOption
	at                                 time.Time
}

func guideCache(c *RequestContext) *guideMemo {
	value, _ := c.Server.State.LoadOrStore("guide.cache", &guideMemo{})
	return value.(*guideMemo)
}

func rememberStamp(c *RequestContext, o stampOffice, it stampOption) {
	if o.Edited || o.Address == "" || it.Link == nil || it.Link.URL == "" || it.Name == "" || it.Name == it.Kind {
		return
	}
	memo := guideCache(c)
	memo.Lock()
	defer memo.Unlock()
	id := directoryID(o.Region, o.Name, o.Address)
	if it.Upcoming || it.Review || it.Expired {
		memo.stamps = slices.DeleteFunc(memo.stamps, func(v recentStamp) bool {
			return v.id == id && v.owner == c.User.ID && v.install == c.User.install && v.mark.Name == it.Name && v.mark.Kind == it.Kind
		})
		return
	}
	for i, prev := range memo.stamps {
		if prev.owner == c.User.ID && prev.install == c.User.install && prev.id == id && prev.mark.Name == it.Name && prev.mark.Kind == it.Kind && prev.mark.Link.URL == it.Link.URL && time.Since(prev.at) < 20*time.Minute {
			memo.stamps[i].mark.Mail = mergeMail(prev.mark.Mail, it.Mail)
			if (prev.mark.Until == "" && it.Until != "") || (prev.mark.From == "" && it.From != "") {
				p, valid := mergePeriod(stampPeriod{prev.mark.From, prev.mark.Until}, stampPeriod{it.From, it.Until})
				if valid {
					memo.stamps[i].mark.From = p.From
					memo.stamps[i].mark.Until = p.Until
				}
			}
			return
		}
	}
	it.Source = "近期网页线索"
	memo.stamps = append(memo.stamps, recentStamp{c.User.ID, c.User.install, id, o.Name, o.Region, it, time.Now()})
	if len(memo.stamps) > 80 {
		memo.stamps = slices.Delete(memo.stamps, 0, len(memo.stamps)-80)
	}
}
func recentStamps(c *RequestContext) []recentStamp {
	memo := guideCache(c)
	memo.Lock()
	defer memo.Unlock()
	var current []recentStamp
	for _, v := range memo.stamps {
		if v.owner == c.User.ID && v.install == c.User.install && time.Since(v.at) < 20*time.Minute && (v.mark.Until == "" || v.mark.Until >= letterToday()) && (v.mark.From == "" || v.mark.From <= letterToday()) {
			current = append(current, v)
		}
	}
	return current
}

func rememberGuide(c *RequestContext, r *guideResult, row stampOffice, claim guideClaim, src guideSource) {
	// 需要一条完整的戳名、戳种、局名关联，不能用同一城市的相关文章代替。
	if claim.Evidence == "" || !hasSubject(src.Title, r.guidePlan) || !hasSubject(claim.Evidence, r.guidePlan) || !agentHas(src.Title+claim.Evidence, r.StampKind, strings.ReplaceAll(r.StampKind, "日", "")) {
		return
	}
	if !agentHas(cleanTarget(claim.Evidence), officeBase(row.Name), officeBase(claim.Name)) || !agentHas(claim.Evidence, "加盖", "盖戳", "使用", "保管", "启用", "投放", "可盖") {
		return
	}
	until := row.ValidUntil
	if until != "" && until < letterToday() {
		return
	}
	rememberStamp(c, row, stampOption{Mail: row.Mail, Name: r.Keyword, Kind: r.StampKind, Link: &src, From: row.ValidFrom, Until: until})
}

func recallOffices(c *RequestContext, r *guideResult) {
	if len(r.Candidates) > 0 {
		return
	}
	for _, v := range recentStamps(c) {
		if r.excluded[v.id] || v.mark.Kind != r.StampKind || cleanTarget(v.mark.Name) != cleanTarget(r.Keyword) {
			continue
		}
		o, unique := stampCatalogMatch(c, r.Region, v.office)
		if !unique || o.Edited || v.id != directoryID(o.Region, o.Name, o.Address) {
			continue
		}
		src := *v.mark.Link
		src.Index = 20001 + len(r.Sources)
		for _, other := range r.Sources {
			if other.URL == src.URL {
				src.Index = other.Index
				break
			}
		}
		if src.Index >= 20001 {
			r.Sources = append(r.Sources, src)
		}
		o.Source = "近期网页线索 · 站内名录"
		o.Detail = "近期查询曾找到这枚邮戳，请先核实当前办理情况。"
		o.Citation = src.Index
		o.Mail = v.mark.Mail
		o.ValidFrom = v.mark.From
		o.ValidUntil = v.mark.Until
		r.Candidates = append(r.Candidates, o)
		r.Warnings = slices.DeleteFunc(r.Warnings, func(s string) bool {
			return agentHas(s, "没有可与网点名录", "未返回可核实", "未能完整解析")
		})
		break
	}
}
func (r *guideResult) eligible(rows []stampOffice) []stampOffice {
	if r == nil || len(r.excluded) == 0 {
		return rows
	}
	return slices.DeleteFunc(rows, func(o stampOffice) bool { return r.excluded[directoryID(o.Region, o.Name, o.Address)] })
}
func guideNegative(data guideNative) bool {
	if text, e := agentAnswer(data.Output.Choices); e == nil && invalidAssociation.MatchString(text) {
		return true
	}
	for _, src := range data.Output.SearchInfo.Results {
		if invalidAssociation.MatchString(src.Title) {
			return true
		}
	}
	return false
}
