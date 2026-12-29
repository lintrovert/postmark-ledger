package main

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

func normalizeOffice(name string) string {
	name = strings.TrimSpace(name)
	if strings.HasSuffix(name, "支局") && !strings.HasSuffix(name, "邮政支局") {
		return strings.TrimSuffix(name, "支局") + "邮政支局"
	}
	return name
}

// 以实物为计数单位，区分要求的戳数和随信装入的物品数。
var enclosedCount = regexp.MustCompile(`(?:内含|装了|装入|随信附上|随附|内附|附上|内装|放了|放入|有|准备|生成|制作|寄|带|用)\s*` + agentCount + `\s*(明信片|戳卡|信封|邮票|卡片|邮简)`)
var wantedCount = regexp.MustCompile(`(?:要|求|盖|加盖|想要|想求)\s*(?:求)?\s*([一二两三四五六七八九十百千0-9]+)\s*(?:枚|个)[^，,。；;\n]{0,32}?(?:风景日?戳|文化日?戳|普通日?戳|邮戳)`)
var subjectSuffix = regexp.MustCompile(`(?:的)?(?:风景日?戳|文化日?戳|普通日?戳|景戳|邮戳)`)
var subjectPrefix = regexp.MustCompile(`^(?:我想要|我想求|我要求|我想|我要|想要|我|帮我|帮忙|请问|请|查一下|查找|查查|给我|寄往|找找|找|求|去|盖|想盖|求盖|寄到|求戳|在哪|明信片|戳卡|[一二两三四五六七八九十百千0-9]+[个枚张份封件]|[，, ：:])+`)
var areaBoundary = regexp.MustCompile(`^([\p{Han}]{2,8}?(?:自治县|旗|市|县))([\p{Han}0-9]{2,25})$`)

func inferFromDirectory(c *RequestContext, d *agentDraft, message string) {
	if d.Region != "" && d.Keyword != "" && !agentQuantityRE.MatchString(d.Region) {
		return
	}
	at := subjectSuffix.FindStringIndex(message)
	if at == nil {
		return
	}
	lead := subjectPrefix.ReplaceAllString(strings.TrimSpace(message[:at[0]]), "")
	lead = agentPlacePrefixRE.ReplaceAllString(lead, "")
	// 模型拼接地标和网点时，改从原句提取地区后、戳种前的片段。
	if d.Keyword == "" && d.Region != "" {
		if _, tail, ok := strings.Cut(lead, d.Region); ok {
			candidate := guideLandmark(strings.TrimSpace(strings.TrimPrefix(tail, "市")))
			if guidePublicPlace(d.Region, candidate) && !agentHas(candidate, "帮我", "给我", "谁", "哪", "能盖", "盖章", "几个", "查询", "想求", "我想") && !agentQuantityRE.MatchString(candidate) {
				d.Keyword = candidate
				return
			}
		}
	}
	if !agentText(lead, 40) || len([]rune(lead)) < 4 {
		return
	}
	if d.Region != "" && strings.HasPrefix(lead, d.Region) {
		candidate := guideLandmark(strings.TrimPrefix(strings.TrimPrefix(lead, d.Region), "市"))
		if guidePublicPlace(d.Region, candidate) && !agentHas(candidate, "哪", "谁", "帮我", "给我") && !agentQuantityRE.MatchString(candidate) {
			d.Keyword = candidate
		}
		return
	}
	if m := areaBoundary.FindStringSubmatch(lead); m != nil && !directoryRoadRE.MatchString(m[2]) {
		d.Region, d.Keyword = m[1], m[2]
		return
	}
	// 没有行政后缀的城市和县，从本站名录匹配最长前缀。只用地名，不读取历史内容。
	db, done, err := directoryAvailable(c, false)
	if err != nil {
		return
	}
	defer done()
	areas, err := directoryAreas(c.Context(), db)
	if err != nil {
		return
	}
	parts := directorySplit([]string{lead}, areas)
	if len(parts) == 2 && guidePublicPlace(parts[0], parts[1]) {
		d.Region, d.Keyword = parts[0], parts[1]
	}
}

func enrichRequest(c *RequestContext, out *agentResponse, in agentInput) {
	d := out.Draft
	if in.Previous == nil && d.Keyword != "" && d.Region == "" {
		d.Region = inferReferenceCity(c, d.Keyword)
	}
	if in.Previous == nil {
		inferFromDirectory(c, d, in.Message)
		if d.Region != "" && strings.HasPrefix(d.Keyword, d.Region) && len([]rune(d.Keyword)) > len([]rune(d.Region))+1 {
			cut := strings.TrimPrefix(d.Keyword, d.Region)
			if !directoryRoadRE.MatchString(cut) {
				d.Keyword = strings.TrimPrefix(cut, "市")
			}
		}
	}
	if out.Intent != "create" {
		return
	}
	for i := range d.Items {
		row := &d.Items[i]
		if row.Participant == "" || row.Participant == "我" || row.Participant == "待分配" || row.Participant == "自己" {
			row.Participant = "本人"
		}
	}
	if in.Previous == nil && len(d.Items) == 1 {
		row := &d.Items[0]
		msg := agentNormalize(in.Message)
		marks := wantedCount.FindAllStringSubmatch(msg, -1)
		goods := enclosedCount.FindAllStringSubmatch(msg, -1)
		if len(goods) == 1 {
			qty := agentNumber(goods[0][1])
			if qty != nil && (row.Name == goods[0][2] || row.Name == "") {
				row.Name = goods[0][2]
				if row.Quantity == nil || len(marks) == 1 {
					row.Quantity = qty
				}
				if d.Total == nil || len(marks) == 1 && agentExplicit(msg) == nil {
					d.Total = qty
				}
				if len(marks) == 1 {
					if n := agentNumber(marks[0][1]); n != nil && *n != *qty && !agentHas(msg, "每张", "各盖", "都盖", "同一款") {
						d.StampCount = n
					}
				}
			}
		}
		if d.Keyword != "" && strings.Contains(msg, d.Keyword) && !agentHas(msg, "不要", "不盖", "取消") {
			for _, kind := range []string{"风景", "文化"} {
				if agentHas(msg, d.Keyword+"的"+kind, d.Keyword+kind) && (row.StampName == kind+"戳" || row.StampName == kind+"日戳") {
					row.StampName = d.Keyword + "（" + kind + "日戳）"
				}
			}
		}
	}
	d.Warnings = slices.DeleteFunc(d.Warnings, func(s string) bool {
		if agentHas(s, "重复", "重名", "冲突", "歧义", "暂缓", "不同", "不一致", "多位", "多个", "分开", "合寄", "多个地址") {
			return false
		}
		return agentHas(s, "未明确", "待补充", "未提供", "未说明", "未指定", "未提及", "缺少", "未给出") && agentHas(s, "参与人", "寄回", "回邮", "代称", "本人")
	})
}

func resolveStampSplit(message string, prior *agentDraft) *agentDraft {
	if prior == nil || prior.StampCount == nil || len(prior.Items) != 1 || prior.Items[0].Quantity == nil {
		return nil
	}
	text := strings.Trim(message, " 。！!")
	d := agentClone(prior)
	switch text {
	case "每张都盖", "都盖", "全部盖", "都要盖", "两张都盖", "各盖一枚", "每张一枚":
	case "只盖一张", "另一张备用", "其余备用", "剩下的备用", "按戳数盖，其余备用":
		n := *d.StampCount
		spare := *d.Items[0].Quantity - n
		if spare <= 0 || text == "只盖一张" && n != 1 {
			return nil
		}
		d.Items[0].Quantity = &n
		extra := d.Items[0]
		extra.Quantity = &spare
		extra.StampName = "备用（不盖戳）"
		d.Items = append(d.Items, extra)
	default:
		return nil
	}
	d.StampCount = nil
	return d
}

// 仅复用同一账号的公开检索响应。为不同网点分别保留结果，限制总容量。
type guideMemoEntry struct {
	tag  string
	at   time.Time
	data guideNative
}
type guideMemo struct {
	sync.Mutex
	entries []guideMemoEntry
	stamps  []recentStamp
}

func searchGuideMemo(c *RequestContext, cfg agentConfig, mode, query string, refresh, skip bool, fetch func() (guideNative, error)) (guideNative, string) {
	memo := guideCache(c)
	tag := strings.Join([]string{c.User.ID, c.User.install, cfg.Model, mode, query}, "\x00")
	memo.Lock()
	memo.entries = slices.DeleteFunc(memo.entries, func(entry guideMemoEntry) bool { return time.Since(entry.at) > 12*time.Hour })
	var prev guideMemoEntry
	for _, item := range memo.entries {
		if item.tag == tag {
			prev = item
			break
		}
	}
	memo.Unlock()
	if !refresh && prev.tag != "" && (time.Since(prev.at) < 20*time.Minute || skip) {
		return prev.data, "cached"
	}
	if skip {
		return guideNative{}, "local"
	}
	if err := agentLimit(c, "guide", 8); err != nil {
		if prev.tag != "" {
			return prev.data, "earlier"
		}
		return guideNative{}, "limited"
	}
	data, err := fetch()
	if err != nil {
		if prev.tag != "" {
			return prev.data, "earlier"
		}
		return guideNative{}, "failed"
	}
	if len(data.Output.SearchInfo.Results) == 0 && len(prev.data.Output.SearchInfo.Results) > 0 && !guideNegative(data) {
		return prev.data, "earlier"
	}
	memo.Lock()
	defer memo.Unlock()
	memo.entries = slices.DeleteFunc(memo.entries, func(item guideMemoEntry) bool { return item.tag == tag })
	memo.entries = append(memo.entries, guideMemoEntry{tag, time.Now(), data})
	if len(memo.entries) > 48 {
		memo.entries[0] = guideMemoEntry{}
		memo.entries = memo.entries[1:]
	}
	return data, "web"
}

func researchOffice(c *RequestContext, out *agentResponse, in agentInput, r *guideResult) {
	out.SearchStatus = "local"
	if hasSignalHit(r) && !agentHas(in.Message, "重新查", "联网查", "刷新搜索", "小红书", "查网页", "重新搜索") {
		return
	}
	if in.Review != nil || out.Draft.OfficeHint != "" || in.Message == "" || agentIsDemo(c) || !c.Allow("manage_records") {
		return
	}
	if agentHas(in.Message, "不联网", "别联网", "不用联网", "不要联网", "别查网页", "只查本地", "仅查本地") {
		return
	}
	plan := out.Guide
	if plan == nil || !guidePublicPlace(plan.Region, plan.Keyword) || agentPrivacy(plan.Region+" "+plan.Keyword, nil) != nil {
		return
	}
	if !agentHas(in.Message+plan.Keyword, "戳", "盖章", "邮局", "函寄", "查找", "查一下", "搜索", "小红书") && in.Previous == nil {
		return
	}
	cfg, err := agentReadConfig(c)
	if err != nil {
		return
	}
	provider, ok := guideProvider(cfg)
	if !ok {
		return
	}
	skip := false
	if prev := in.Previous; prev != nil {
		priorKind := prev.StampKind
		if priorKind == "" && len(prev.Items) > 0 {
			priorKind = guideCategory(prev.Items[0].StampName)
		}
		old := guideForTarget(prev, guideLandmark(prev.Keyword), priorKind)
		skip = old != nil && old.Query == plan.Query && !priorSubject.MatchString(in.Message) && !agentHas(in.Message, "查", "搜", "攻略", "网页", "小红书")
	}
	result, status := searchGuideMemo(c, provider, "stamp", plan.Query, agentHas(in.Message, "重新查", "刷新搜索"), skip, func() (guideNative, error) { return guideSearch(c, provider, plan) })
	out.SearchStatus = status
	if status == "web" || status == "cached" || status == "earlier" {
		guideAttach(c, r, result)
		if !agentHas(in.Message, "重新查", "刷新搜索") && !guideNegative(result) {
			recallOffices(c, r)
		}
	}
}

var followItems = regexp.MustCompile(`^(?:给我|我要|就要|要|做|那就|帮我|寄|来|用|内含|生成|加|再来|[ ，,])*` + agentCount + `\s*(明信片|戳卡|信封|邮票|卡片|邮简)[ 。！!]*$`)

func continueLookup(in agentInput) *agentDraft {
	if in.Previous == nil || in.LetterNo != "" || len(in.Previous.Items) != 1 {
		return nil
	}
	item := in.Previous.Items[0]
	if item.Name != "" || item.Quantity != nil || item.StampName == "" {
		return nil
	}
	match := followItems.FindStringSubmatch(agentNormalize(in.Message))
	if match == nil {
		return nil
	}
	count := agentNumber(match[1])
	if count == nil {
		return nil
	}
	draft := agentClone(in.Previous)
	draft.Items[0].Quantity = count
	draft.Items[0].Name = match[2]
	draft.Total = count
	return draft
}
