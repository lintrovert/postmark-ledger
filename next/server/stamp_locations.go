package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// 只收录可追溯的公开地点。不能据此假定仍有戳或可以受理函寄。
//
//go:embed visit_places.json
var publicPlaceData []byte

var publicPlaceRefs = func() []guideReference {
	var refs []guideReference
	if json.Unmarshal(publicPlaceData, &refs) != nil {
		return nil
	}
	return refs
}()

func placeReferences(c *RequestContext) []guideReference {
	return append(guideReferenceList(c), publicPlaceRefs...)
}

// 持戳地点只用于定位与查戳。只有独立核实过的函寄邮局才能进入收件资料。
type stampLocation struct {
	LocationType   string `json:"location_type,omitempty"`
	LocationName   string `json:"location_name,omitempty"`
	VenueName      string `json:"venue_name,omitempty"`
	VenueType      string `json:"venue_type,omitempty"`
	LocationDetail string `json:"location_detail,omitempty"`
	Access         string `json:"access_note,omitempty"`
	Holding        string `json:"holding_status,omitempty"`
	MailOffice     string `json:"mail_office_name,omitempty"`
}

type locationHit struct {
	stampLocation
	Region      string       `json:"region"`
	Mark        stampOption  `json:"stamp"`
	Destination *stampOffice `json:"mail_office,omitempty"`
}

var (
	themeOfficeRE      = regexp.MustCompile(`(?:主题邮局|主题邮政所|主题邮政支局|主题邮局服务点)$`)
	locationSuffixRE   = regexp.MustCompile(`(?:风景名胜区|景区|景点|观光厅|观景台|观光层|游客服务中心|游客中心|旅游服务中心|游客服务站|服务台|咨询台|展览馆|博物馆|美术馆|纪念馆|陈列馆|文化馆|展馆|场馆|市民中心|文创店|服务点|驿站|书店|服务中心|公园|高空邮局|主题邮局|集邮中心)$`)
	locationNameRE     = regexp.MustCompile(`^[\p{Han}A-Za-z0-9 ·•・（）()《》‘’“”&—\-]{2,80}$`)
	locationNoise      = regexp.MustCompile(`(?i)(?:[0-9]{7,}|(?:\d[ -]*){9,}|微信|私信|手机|电话|指令|身份证|收件人|发件人|联系人|密码|账号|[<>@]|https?://|[A-Za-z]+_[A-Za-z0-9_-]{22,}|api[_ -]?key|家属院|小区|住宅|单元|[0-9]+室|住址|我家|私宅|[[:cntrl:]])`)
	locationQuestionRE = regexp.MustCompile(`(?:这里|那里|现在|目前|里|里面|内|的|能|可以|有|可|都|能否|可否|什么|哪些|哪几种|可以函寄|支持函寄|能不能函寄|需要门票|在几楼|哪几枚|多少|几种|加盖|盖|求|风景|景|普通|文化|日|邮政|邮|戳|章|列表|清单|吗|呢|呀|啊|在哪|在哪里|怎么走|怎么去|哪里盖|在哪盖|在哪里盖|能函寄|[ ，,：:])+$`)
	digitsOnly         = regexp.MustCompile(`^[0-9]+$`)
	placeNumberQuery   = regexp.MustCompile(`^[\p{Han}·]{0,25}[0-9]{3,6}$`)
)

func locationTypeOK(v string) bool {
	return slices.Contains([]string{"theme_post_office", "scenic_area", "museum", "visitor_center", "non_postal"}, v)
}
func publicLocationName(v string) bool {
	return locationNameRE.MatchString(v) && !locationNoise.MatchString(v) && !agentPrivateRE.MatchString(v) && !digitsOnly.MatchString(compactOffice(v))
}
func (p stampLocation) valid() bool {
	if p.VenueType != "" && (p.VenueName == "" || !locationTypeOK(p.VenueType) || p.VenueType == "theme_post_office") {
		return false
	}
	if !locationTypeOK(p.LocationType) || !publicLocationName(p.LocationName) || p.VenueName != "" && !publicLocationName(p.VenueName) {
		return false
	}
	if !agentText(p.LocationDetail, 160) || !agentText(p.Access, 120) || locationNoise.MatchString(p.LocationDetail+" "+p.Access) {
		return false
	}
	if p.MailOffice != "" && (!publicLocationName(p.MailOffice) || !officeSuffix.MatchString(p.MailOffice) || guideSensitiveRE.MatchString(p.MailOffice)) {
		return false
	}
	return slices.Contains([]string{"active", "unconfirmed", "suspended", "moved"}, p.Holding)
}

func locationIdentity(region string, p stampLocation) string {
	return authDigest(strings.Join([]string{"place", compactOffice(region), p.LocationType, compactOffice(p.VenueName), compactOffice(p.LocationName)}, "\x00"))
}

func (v locationHit) active() bool {
	return v.Holding == "active" && !v.Mark.Review && !v.Mark.Expired && !v.Mark.Upcoming && (v.Mark.Until == "" || v.Mark.Until >= letterToday()) && (v.Mark.From == "" || v.Mark.From <= letterToday())
}

// 每次准备函寄都重新从名录取地址。地点名称、门票信息、现场柜台和楼层从不作为寄件地址。
func (v locationHit) receiver(c *RequestContext) *stampOffice {
	m := v.Mark.Mail
	if !v.active() || v.MailOffice == "" || m == nil || m.Status != "accepted" || v.Mark.Link == nil || m.AddressConflict || m.Arrive != "" && m.Arrive < letterToday() || m.Send != "" && m.Send < letterToday() {
		return nil
	}
	if _, grade := canonicalSource(v.Mark.Link.URL); grade < 5 {
		return nil
	}
	o, ok := stampCatalogMatch(c, v.Region, v.MailOffice)
	if !ok || o.Edited || !areaAgrees(o.Region, v.Region) || !sameBranch(o, v.MailOffice) || o.Address == "" {
		return nil
	}
	o.Source = "公告指定函寄邮局 · 站内名录"
	o.ValidFrom, o.ValidUntil, o.Mail = v.Mark.From, v.Mark.Until, m
	return &o
}

func locationSignal(s stampSignal) locationHit {
	return locationHit{stampLocation: *s.Place, Region: s.Region, Mark: s.Mark}
}

func mergeLocation(rows []locationHit, v locationHit) []locationHit {
	for i, prior := range rows {
		if !areaAgrees(v.Region, prior.Region) && !areaAgrees(prior.Region, v.Region) {
			continue
		}
		if compactOffice(v.LocationName) != compactOffice(prior.LocationName) || compactOffice(prior.VenueName) != compactOffice(v.VenueName) {
			continue
		}
		if v.Mark.Name == "" {
			return rows
		}
		if prior.Mark.Name == "" {
			rows[i] = v
			return rows
		}
		if prior.Mark.Kind == v.Mark.Kind && cleanTarget(prior.Mark.Name) == cleanTarget(v.Mark.Name) && prior.Mark.Number == v.Mark.Number {
			return rows
		}
	}
	return append(rows, v)
}

func (r *guideResult) addPlace(c *RequestContext, v locationHit) {
	if len(r.Locations) >= 16 || v.Mark.Link == nil || v.Mark.Kind != "" && v.Mark.Kind != r.StampKind || !areaAgrees(v.Region, r.Region) || !v.valid() {
		return
	}
	if !locationTarget(v, r.Keyword) {
		return
	}
	if r.OfficeArea != "" && !areaAgrees(v.Region, r.OfficeArea) && !strings.Contains(compactOffice(v.LocationDetail), compactOffice(r.OfficeArea)) {
		return
	}
	if r.OfficeName != "" && compactOffice(r.OfficeName) != compactOffice(v.LocationName) && compactOffice(r.OfficeName) != compactOffice(v.MailOffice) {
		return
	}
	if r.Landmark != "" && !locationTarget(v, r.Landmark) {
		return
	}
	v.Destination = v.receiver(c)
	r.Locations = mergeLocation(r.Locations, v)
}
func locationTarget(v locationHit, term string) bool {
	name := cleanTarget(term)
	return name != "" && (cleanTarget(v.Mark.Name) == name || locationMatches(v, term))
}

// 地点可按内设点名称、外层场馆或二者组合检索，数字简称只匹配完整的一段数字。
func locationMatches(v locationHit, term string) bool {
	want := compactOffice(term)
	if len([]rune(want)) < 2 {
		return false
	}
	for _, prefix := range areaNames(v.Region) {
		p := compactOffice(prefix)
		if strings.HasPrefix(want, p) && len([]rune(strings.TrimPrefix(want, p))) >= 2 {
			want = strings.TrimPrefix(strings.TrimPrefix(want, p), "的")
			break
		}
	}
	for _, suffix := range []string{"景区", "景点"} {
		if n := strings.TrimSuffix(want, suffix); n != want && len(n) >= 3 && digitsOnly.MatchString(n) {
			want = n
		}
	}
	if slices.Contains([]string{"景区", "主题邮局", "游客中心", "服务台", "邮局", "邮政", "邮戳", "邮政所", "邮政支局", "风景戳", "博物馆", "纪念馆", "观光厅"}, want) {
		return false
	}
	for _, form := range []string{v.LocationName, v.VenueName, v.VenueName + v.LocationName} {
		name := compactOffice(form)
		if name == "" {
			continue
		}
		if digitsOnly.MatchString(want) {
			if len(want) < 3 {
				continue
			}
			for _, num := range strings.FieldsFunc(name, func(r rune) bool { return r < '0' || r > '9' }) {
				if num == want {
					return true
				}
			}
		} else if strings.Contains(name, want) {
			i := strings.Index(name, want)
			isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
			if i > 0 && isDigit(want[0]) && isDigit(name[i-1]) || i+len(want) < len(name) && isDigit(want[len(want)-1]) && isDigit(name[i+len(want)]) {
				continue
			}
			return true
		}
	}
	return false
}

// 名录之外的公开资料可以提供参观线索，不能借此建立或修改名录。
func referenceLocation(ref guideReference) (locationHit, bool) {
	p := ref.stampLocation
	if p.LocationType == "" || !p.valid() || p.MailOffice != "" || !officeArea.MatchString(ref.Region) {
		return locationHit{}, false
	}
	mark := ""
	if len(ref.Keywords) > 0 {
		mark = ref.Keywords[0]
	}
	if mark == "" {
		if p.Holding != "unconfirmed" || ref.Kind != "" {
			return locationHit{}, false
		}
	} else if !locationNameRE.MatchString(mark) || locationNoise.MatchString(mark) || !slices.Contains([]string{"风景日戳", "文化日戳", "普通日戳"}, ref.Kind) {
		return locationHit{}, false
	}
	src, ok := guideValidateSource(guideSource{1, ref.Title, ref.URL})
	if !ok {
		return locationHit{}, false
	}
	item := stampOption{Name: mark, Kind: ref.Kind, Source: "公开地点资料", Link: &src}
	return locationHit{stampLocation: p, Region: ref.Region, Mark: item}, true
}

func matchingLocations(c *RequestContext, q officeStampQuery) []locationHit {
	if q.ID != "" || !agentText(q.Office, 80) || q.Office == "" && !placeFilter(q.LocationType) || q.Office != "" && (!locationNameRE.MatchString(q.Office) || locationNoise.MatchString(q.Office)) || q.Region != "" && (!officeArea.MatchString(q.Region) || guideSensitiveRE.MatchString(q.Region)) {
		return nil
	}
	out := []locationHit{}
	add := func(v locationHit) {
		if len(out) >= 60 || !v.valid() || !areaAgrees(v.Region, q.Region) || !placeMatchesFilter(v, q.LocationType) || q.Office != "" && !locationMatches(v, q.Office) {
			return
		}
		v.Destination = v.receiver(c)
		out = mergeLocation(out, v)
	}
	for _, s := range findSignals(c) {
		if s.Place != nil {
			add(locationSignal(s))
		}
	}
	for _, ref := range placeReferences(c) {
		if v, ok := referenceLocation(ref); ok {
			add(v)
		}
	}
	return out
}

func locationQuestion(c *RequestContext, in agentInput) (officeStampQuery, []locationHit, bool) {
	if q, ok := groupQuery(in); ok {
		return q, nil, true
	}
	if q, ok := officeQuestion(in); ok {
		return q, nil, true
	}
	text := strings.Trim(agentNormalize(in.Message), " ，,。.?!？！")
	if in.LetterNo != "" || in.Previous != nil && len(in.Previous.Items) > 0 && in.Previous.Items[0].Name != "" || !agentText(text, 110) || agentPrivateRE.MatchString(text) || agentHas(text, "明信片", "寄出", "我要寄", "建单", "回收", "查网页", "小红书", "联网查", "取消", "更改", "改成", "换成", "再加", "口令") {
		return officeStampQuery{}, nil, false
	}
	raw := officeListPrefix.ReplaceAllString(text, "")
	name := strings.TrimSpace(locationQuestionRE.ReplaceAllString(raw, ""))
	if name == "" || name == raw && !locationSuffixRE.MatchString(name) && !placeNumberQuery.MatchString(name) {
		return officeStampQuery{}, nil, false
	}
	q := officeStampQuery{Office: name, LocalOnly: true}
	hits := matchingLocations(c, q)
	return q, hits, len(hits) > 0
}

// 模型只负责指出可能的出处和地点。地区、戳名、戳种和实际地点必须在同一条可读来源中对应。
// 网页线索不会自动获准函寄，也不从地址列表或普通纪念章生成邮政日戳。
func attachLocationSources(c *RequestContext, r *guideResult, body string, data guideNative, srcs map[int]guideSource) {
	if len(body) > 24576 {
		return
	}
	text := strings.TrimSpace(body)
	if strings.HasPrefix(text, "\x60\x60\x60") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(text, "\x60\x60\x60"), "json"), "\x60\x60\x60"))
	}
	var doc struct {
		Locations []map[string]any `json:"locations"`
		Matches   []map[string]any `json:"matches"`
	}
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if !json.Valid([]byte(text)) || d.Decode(&doc) != nil {
		return
	}
	rows := append(doc.Locations, doc.Matches...)
	for _, row := range rows[:min(16, len(rows))] {
		name, _ := row["location_name"].(string)
		typ, _ := row["location_type"].(string)
		venue, _ := row["venue_name"].(string)
		if name == "" {
			name, _ = row["office_name"].(string)
			if typ == "" && themeOfficeRE.MatchString(name) {
				typ = "theme_post_office"
			}
		}
		name, venue = strings.TrimSpace(name), strings.TrimSpace(venue)
		p := stampLocation{LocationType: typ, LocationName: name, VenueName: venue, Holding: "unconfirmed"}
		if !p.valid() || guideSensitiveRE.MatchString(name+venue) || agentHas(name, "附近", "周边", "哪家", "哪个", "例子", "示例", "未确认") {
			continue
		}
		for _, id := range claimIndices(row) {
			src, ok := srcs[id]
			if !ok || invalidAssociation.MatchString(holdingText(src.Title)) {
				continue
			}
			lines := strings.FieldsFunc(src.Title+"\n"+data.articles[id], func(v rune) bool { return strings.ContainsRune("。！？\n；;", v) })
			for _, line := range lines {
				if len([]rune(line)) > 220 || !strings.Contains(compactOffice(line), compactOffice(name)) || !hasMarkKind(line, r.StampKind) || !strings.Contains(cleanTarget(line), cleanTarget(r.Keyword)) {
					continue
				}
				if invalidAssociation.MatchString(holdingText(line)) || agentHas(line, "纪念章", "打卡章", "旅游章", "据说", "待核实", "附近", "或可", "暂时移放", "不在此", "已转移", "尝试", "没有", "无法确认", "已移至", "邮资机戳") || !agentHas(line, "启用", "加盖", "保管", "盖到", "可盖", "盖有", "使用") {
					continue
				}
				if !strings.Contains(compactOffice(src.Title+" "+line), strings.TrimSuffix(compactOffice(r.Region), "市")) {
					continue
				}
				if venue != "" && !strings.Contains(compactOffice(line), compactOffice(venue)) {
					continue
				}
				period, ok := stampValidity(line, "")
				mark := stampOption{Name: r.Keyword, Kind: r.StampKind, Source: "网页地点线索", Link: &src, From: period.From, Until: period.Until, Review: !ok, Upcoming: period.future(), Expired: period.ended()}
				r.addPlace(c, locationHit{stampLocation: p, Region: r.Region, Mark: mark})
				break
			}
		}
	}
}

// 仅在本次会话中沿用上一轮的地点检索词。每次追问都重查当前账号资料，
// 不复用历史里可能已撤回的代收局地址，也不把整条上报证据转给模型。
var siteFollowRE = regexp.MustCompile(`^(?:那|请问|这里|那里|这个地方|这个|这家|这枚戳|这枚|该处|该地点|它|所以|现在|再问一下|到底|[ ，,])*(?:能不能函寄|可以函寄|能函寄|可否函寄|支持函寄|接受函寄|受理函寄|函寄|收信吗|有没有门票|要门票|需要门票|门票|需要预约|要预约|要不要门票|需要买票|怎么预约|(?:在|位于)?第?几(?:楼|层)|(?:在|位于)?哪(?:一)?层|在哪里|在哪|具体在哪|具体在哪里|怎么去|具体位置|位置|开放时间|营业时间|几点开门|有哪些戳|还有哪些戳|能盖什么戳|能盖戳|可以盖戳|有风景戳|有文化戳)(?:吗|呢|嘛|呀|啊|[ ？?。！!])*$`)

func locationFollow(c *RequestContext, in agentInput, h *conversationContext) *officeStampResult {
	if h.place == nil || in.LetterNo != "" || !siteFollowRE.MatchString(strings.TrimSpace(in.Message)) {
		return nil
	}
	q := *h.place
	q.LocalOnly = true
	places := matchingLocations(c, q)
	r := &officeStampResult{Query: q, Locations: places, Stamps: []stampOption{}, Status: "local", Reusable: len(places) > 0}
	if len(places) == 0 {
		r.Note = "上次的地点线索已失效或已撤回，请重新核实。"
		return r
	}
	switch {
	case agentHas(in.Message, "函寄", "收信"):
		if slices.ContainsFunc(places, func(v locationHit) bool { return v.Destination != nil }) {
			r.Note = "仅有明确标注的指定函寄邮局可用于准备草稿。"
		} else {
			r.Note = "没有核实到可代收的邮局，请勿直接寄往现场。"
		}
	case agentHas(in.Message, "门票", "预约"):
		if !slices.ContainsFunc(places, func(v locationHit) bool { return v.Access != "" }) {
			r.Note = "入场条件尚未核实，请查看场馆的最新公告。"
		}
	case agentHas(in.Message, "开门", "时间"):
		if !slices.ContainsFunc(places, func(v locationHit) bool { return v.Mark.Mail != nil && v.Mark.Mail.Hours != "" }) {
			r.Note = "尚未核实服务时间，请以场馆当日安排为准。"
		}
	}
	return r
}
func placeFilter(t string) bool { return t == "places" || t == "all_non_postal" || locationTypeOK(t) }

func placeMatchesFilter(v locationHit, filter string) bool {
	switch filter {
	case "", "places":
		return true
	case "all_non_postal":
		return v.LocationType != "theme_post_office"
	default:
		return v.LocationType == filter || v.VenueType == filter
	}
}
func locationSummary(rows []locationHit) string {
	if len(rows) == 0 {
		return "尚未查到对应的现场资料。"
	}
	v := rows[0]
	name := strings.Join(agentUnique([]string{v.VenueName, v.LocationName}), " · ")
	if len(rows) > 1 {
		return fmt.Sprintf("找到 %d 条地点资料，包含%s。", len(rows), name)
	}
	switch {
	case v.Mark.Name == "":
		return name + "，具体邮政日戳尚未证实。"
	case v.Holding == "moved":
		return name + " · " + v.Mark.Name + "已移放。"
	case v.Holding == "suspended":
		return name + " · " + v.Mark.Name + "暂停盖戳。"
	case v.Holding == "unconfirmed":
		return name + " · " + v.Mark.Name + "持戳情况待核实。"
	case v.Destination != nil:
		return name + " · " + v.Mark.Name + "，指定函寄邮局为" + v.Destination.Name + "。"
	default:
		return name + " · " + v.Mark.Name + "，尚未核实可代收的邮局。"
	}
}

var locationGroupRE = regexp.MustCompile(`^([\p{Han}·]{0,30}?)(?:有哪些|有什么|的|全部|所有|都有哪些|有哪些可以盖戳的)(主题邮局|非邮政(?:盖戳点|网点|地点|点)|景区盖戳点|场馆盖戳点|游客中心盖戳点|现场盖戳点)(?:清单|列表|呢|啊)?$`)

func groupQuery(in agentInput) (officeStampQuery, bool) {
	if in.LetterNo != "" || agentPrivateRE.MatchString(in.Message) {
		return officeStampQuery{}, false
	}
	text := officeListPrefix.ReplaceAllString(strings.Trim(agentNormalize(in.Message), " ，,。.?!？！"), "")
	p := locationGroupRE.FindStringSubmatch(text)
	if len(p) != 3 || p[1] != "" && (!officeArea.MatchString(p[1]) || guideSensitiveRE.MatchString(p[1])) || agentHas(p[1], "我要寄", "明信片", "寄出", "回收", "建单", "重查", "改成") {
		return officeStampQuery{}, false
	}
	filter := "places"
	switch p[2] {
	case "主题邮局":
		filter = "theme_post_office"
	case "景区盖戳点":
		filter = "scenic_area"
	case "场馆盖戳点":
		filter = "museum"
	case "游客中心盖戳点":
		filter = "visitor_center"
	default:
		if strings.HasPrefix(p[2], "非邮政") {
			filter = "all_non_postal"
		}
	}
	return officeStampQuery{LocationType: filter, Region: p[1], LocalOnly: true}, true
}
