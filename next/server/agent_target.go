package main

import (
	"regexp"
	"slices"
	"strings"
)

func (d *agentDraft) publicTerms() string {
	return strings.Join([]string{d.Region, d.Keyword, d.StampName, d.Landmark, d.OfficeArea}, " ")
}
func (d *agentDraft) lookupOnly() bool {
	return len(d.Items) == 0 || len(d.Items) == 1 && d.Items[0].Name == "" && d.Items[0].Quantity == nil && d.Total == nil
}
func (d *agentDraft) lookupIntent() string {
	if d.lookupOnly() {
		return "stamp"
	}
	return "create"
}

var (
	areaFollow     = regexp.MustCompile(`^(?:(?:我说的|刚才的|之前的|原来那枚|这|那|它|该)(?:个|款|枚|种)?(?:风景|普通|文化)?(?:邮政|邮)?日?戳(?:的)?|它)?(?:邮局|邮政所|支局|网点|盖戳点|盖戳地点|网点所在地|邮局所在地|地点|位置)?(?:应该在|应该是在|其实在|就在|是在|位于|在|所在地是|地址在|坐落在|改到|换到|改为在|改成在)(.+?)(?:那边|一带|那里|盖的|加盖的|加盖|盖戳|盖)?$`)
	explicitArea   = regexp.MustCompile(`^(?:网点所在地|邮局所在地|网点位置|邮局位置|盖戳地点|所在地|地点|位置|所在区县|网点所在区域)(?:是|为|改成|改为|换成|换到|[: ])+(.+)$`)
	landmarkFollow = regexp.MustCompile(`^(?:地标|景点|地标名称|参照物|定位地标)(?:在|是|为|改成|改为|换成|换到|[: ])+(.+)$`)
	nameFollow     = regexp.MustCompile(`^(?:邮戳名|戳名|戳的名字|图案|所求邮戳|邮戳名称|求的戳)(?:叫做|叫|是|为|改为|改成|换成|[: ])+(.+)$`)
	kindFollow     = regexp.MustCompile(`^(?:(?:这枚|这个|该)?(?:类别|戳种|类型)?(?:要|是|换成|改为|改成|用|:))?(普通日?戳|风景日?戳|文化日?戳)$`)
	markTail       = regexp.MustCompile(`(?:的)?(?:[（(]?(?:风景|文化|普通)日?戳[）)]?|的邮?戳)$`)
)

func subjectName(s string) string {
	return strings.Trim(markTail.ReplaceAllString(strings.TrimSpace(s), ""), " 《》“”「」")
}

type followUp struct {
	field, value string
	next         *followUp
}

func parseFollow(message string) followUp {
	// 一句可补充几个独立字段。涉及新的物品、数量或相互矛盾的要求时，交给完整的意图解析。
	parts := agentSepRE.Split(strings.Trim(agentNormalize(message), " 。?!,"), -1)
	if len(parts) > 6 {
		return followUp{}
	}
	var result followUp
	current := &result
	seen := map[string]bool{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || slices.Contains([]string{"再查", "继续查", "查一下", "帮我查一下", "再查一下", "重新查", "帮我再查一下", "只查本地", "不联网"}, part) {
			continue
		}
		f := parseField(part)
		if f.field == "" || seen[f.field] {
			return followUp{}
		}
		if len(seen) > 0 {
			current.next = &followUp{}
			current = current.next
		}
		*current = f
		seen[f.field] = true
	}
	return result
}
func parseField(message string) followUp {
	s := strings.Trim(agentNormalize(message), " 。?!,")
	for _, prefix := range []string{"只查本地", "不联网", "别联网", "不用联网", "不要联网", "请", "其实", "补充一下", "补充", "我说的", "就是"} {
		s = strings.TrimLeft(strings.TrimPrefix(s, prefix), " ,:")
	}
	if agentHas(s, "不要", "不在", "不是", "哪", "什么", "附近", "还是", "寄回", "回收", "寄出", "有没有", "可以吗", "查一下", "我家", "请帮", "明信片", "信封") || agentQuantityRE.MatchString(s) {
		return followUp{}
	}
	for _, rule := range []struct {
		name string
		rx   *regexp.Regexp
	}{{"landmark", landmarkFollow}, {"name", nameFollow}, {"kind", kindFollow}, {"area", explicitArea}, {"area", areaFollow}} {
		if m := rule.rx.FindStringSubmatch(s); m != nil {
			value := strings.TrimSpace(m[1])
			if !guidePlaceRE.MatchString(value) || agentPrivateRE.MatchString(value) || guideSensitiveRE.MatchString(value) {
				return followUp{}
			}
			if rule.name == "area" && agentHas(value, "查询", "查找", "求戳", "风景戳", "文化戳", "日戳", "帮我", "找一下", "有吗", "想要", "看看", "可盖", "换成", "补充", "求一") {
				return followUp{}
			}
			if rule.name == "area" && officeSuffix.MatchString(value) {
				return followUp{field: "office", value: normalizeOffice(value)}
			}
			if rule.name != "kind" && agentHas(value, "能盖", "在哪", "改寄", "寄到", "的戳", "请问", "怎么", "没找到", "邮局里", "是否", "那里有") {
				return followUp{}
			}
			return followUp{field: rule.name, value: value}
		}
	}
	return followUp{}
}

func (f followUp) apply(prev *agentDraft) *agentDraft {
	d := agentClone(prev)
	if d.StampName == "" && d.Landmark == "" && !officeSuffix.MatchString(d.Keyword) {
		d.StampName = subjectName(d.Keyword)
	}
	old := d.Keyword
	switch f.field {
	case "area":
		d.OfficeArea = f.value
		d.OfficeHint = ""
		d.Nearby = false
	case "office":
		d.OfficeHint = f.value
		d.OfficeArea = ""
		d.Nearby = false
	case "landmark":
		d.Landmark = f.value
		d.OfficeHint = ""
		if d.StampName == "" {
			d.Keyword = f.value
		}
	case "name":
		d.StampName = subjectName(f.value)
		d.Keyword = d.StampName
		d.OfficeHint = ""
	case "kind":
		d.StampKind = guideCategory(f.value)
		d.OfficeHint = ""
	}
	if f.field == "name" && guideCategory(f.value) != "" {
		d.StampKind = guideCategory(f.value)
	}
	if f.field == "name" || f.field == "kind" {
		for i := range d.Items {
			row := &d.Items[i]
			if len(d.Items) > 1 && subjectName(row.StampName) != old {
				continue
			}
			k := guideCategory(row.StampName)
			if f.field == "kind" || guideCategory(f.value) != "" || k == "" {
				k = d.StampKind
			}
			if k == "" {
				k = "风景日戳"
			}
			row.StampName = d.Keyword + "（" + k + "）"
		}
	}
	if f.next != nil {
		return f.next.apply(d)
	}
	return d
}

func (h *conversationContext) prepare(in *agentInput) (followUp, bool) {
	if in.LetterNo != "" || in.Review != nil {
		return followUp{}, false
	}
	f := parseFollow(in.Message)
	if h.legacyKeyword != "" && in.Previous != nil && in.Previous.Keyword == h.legacyKeyword && h.latest != nil {
		in.Previous = agentClone(h.latest)
	}
	recalled := false
	if ref := h.reference(in.Message); ref != nil {
		in.Previous = ref
		recalled = true
		if m := priorSubject.FindStringSubmatch(strings.TrimSpace(agentNormalize(in.Message))); m != nil {
			f = parseFollow(strings.TrimLeft(m[2], " ,:"))
		}
	} else if in.Previous == nil && h.latest != nil && (f.field != "" || agentHas(in.Message, "这个戳", "这枚", "这款", "之前", "刚才", "补充", "再加", "再查", "继续", "上面", "用两", "用一") || followItems.MatchString(in.Message)) {
		in.Previous = agentClone(h.latest)
	}
	if in.Previous == nil || (in.Previous.Keyword == "" && in.Previous.StampName == "" && in.Previous.Landmark == "") {
		f = followUp{}
	}
	return f, recalled
}

// 明确的单字段补充只能改动该字段，模型返回的意图和地点不能覆盖原来的戳名或物品明细。
func applyFollow(out *agentResponse, in agentInput, f followUp, recalled bool) {
	p := in.Previous
	if p == nil || in.LetterNo != "" {
		return
	}
	if f.field != "" {
		out.Draft = f.apply(p)
		out.Intent = p.lookupIntent()
	} else if recalled && !agentCarrierRE.MatchString(in.Message) && !agentHas(in.Message, "改为", "改成", "换成", "改到", "在", "另加", "再加", "多要", "寄回") {
		out.Intent = p.lookupIntent()
		out.Draft = agentClone(p)
	}
}

func normalizeTarget(d *agentDraft, in agentInput) {
	m := agentNormalize(in.Message)
	previous := in.Previous
	if d.Region != "" && strings.HasPrefix(d.StampName, d.Region) && d.StampName != d.Region {
		tail := strings.TrimPrefix(strings.TrimPrefix(d.StampName, d.Region), "市")
		if len([]rune(tail)) >= 2 && !directoryRoadRE.MatchString(tail) && !agentHas(m, "“"+d.StampName+"”", "《"+d.StampName+"》") {
			d.StampName = tail
		}
	}
	d.StampName = subjectName(d.StampName)
	if d.StampKind != "" {
		d.StampKind = guideCategory(d.StampKind)
	}
	if d.StampKind == "" {
		d.StampKind = guideCategory(m)
	}
	if d.StampKind == "" && len(d.Items) > 0 {
		d.StampKind = guideCategory(d.Items[0].StampName)
	}
	if previous != nil {
		if d.Region == "" && agentHas(m, "这枚", "这个", "该戳", "那枚", "继续", "刚才", "再加", "补充") {
			d.Region = previous.Region
		}
		sameCity := strings.TrimSuffix(d.Region, "市") == strings.TrimSuffix(previous.Region, "市")
		newTopic := d.StampName != "" && d.StampName != previous.StampName && d.StampName != previous.Keyword && strings.Contains(m, d.StampName)
		if !sameCity || (newTopic && parseFollow(m).field != "name") {
			if !strings.Contains(m, d.OfficeArea) {
				d.OfficeArea = ""
			}
			if !strings.Contains(m, d.Landmark) {
				d.Landmark = ""
			}
			if !strings.Contains(m, d.OfficeHint) {
				d.OfficeHint = ""
			}
			if !sameCity && d.StampName == previous.StampName && !strings.Contains(m, d.StampName) && d.Keyword != previous.Keyword {
				d.StampName = ""
			}
		} else if sameTopic(previous, d) || agentHas(m, "这个戳", "这枚戳", "这个邮戳", "该戳", "这个网点", "该网点", "上次", "继续", "网点在", "邮局在") {
			if d.StampName == "" {
				d.StampName = previous.StampName
			}
			if d.Landmark == "" {
				d.Landmark = previous.Landmark
			}
			if d.OfficeArea == "" {
				d.OfficeArea = previous.OfficeArea
			}
			if d.StampKind == "" {
				d.StampKind = previous.StampKind
			}
		}
	}
	if d.Region != "" && d.Landmark == d.Region+d.Keyword {
		d.Landmark = d.Keyword
	}
	if d.StampName == "" && d.Keyword != "" && !d.Nearby && agentHas(m, d.Keyword+"的戳", d.Keyword+"的邮戳", d.Keyword+"的风景戳", d.Keyword+"风景日戳", d.Keyword+"文化日戳") {
		d.StampName = subjectName(d.Keyword)
	}
	if d.StampName != "" && (d.Landmark == d.StampName || d.Landmark == d.Region+d.StampName) && !d.Nearby && !agentHas(m, "地标", "景点") {
		d.Landmark = ""
	}
	if d.StampName == "" && d.Keyword != "" && !officeSuffix.MatchString(d.Keyword) && !stampPostalRE.MatchString(d.Keyword) {
		if d.Nearby || d.Landmark == d.Keyword {
			if d.Landmark == "" {
				d.Landmark = d.Keyword
			}
		} else {
			d.StampName = subjectName(d.Keyword)
		}
	}
	if d.StampName != "" {
		d.Keyword = d.StampName
	} else if d.Landmark != "" {
		d.Keyword = d.Landmark
	}
	if d.StampName != "" && d.Landmark == d.Region+d.StampName {
		d.Landmark = ""
	}
	if d.Region != "" && strings.HasPrefix(d.OfficeArea, d.Region) {
		short := strings.TrimPrefix(strings.TrimPrefix(d.OfficeArea, d.Region), "市")
		if len([]rune(short)) >= 2 && !directoryRoadRE.MatchString(short) {
			d.OfficeArea = short
		}
	}
	if d.OfficeArea != "" && strings.TrimSuffix(d.OfficeArea, "市") == strings.TrimSuffix(d.Region, "市") {
		d.OfficeArea = ""
	}
	if d.StampKind == "" && d.Keyword != "" {
		d.StampKind = "风景日戳"
	}
}

func officeAreaMatches(o stampOffice, hint string) bool {
	hint = compactOffice(hint)
	return hint == "" || strings.Contains(compactOffice(o.Region+o.Address), hint) || strings.Contains(compactOffice(o.Name), hint)
}

func limitToOfficeArea(c *RequestContext, p *guidePlan, rows []stampOffice) []stampOffice {
	if p == nil || p.OfficeArea == "" {
		return rows
	}
	var matched []stampOffice
	for _, o := range rows {
		if officeAreaMatches(o, p.OfficeArea) {
			matched = append(matched, o)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	page, err := stampDirectory(c, p.Region, p.OfficeArea, 1)
	if err != nil {
		return nil
	}
	// 所在地仅作名录候选。地址与戳种的证据分开，不能把同名道路或距离当成持戳证明。
	var locations []stampOffice
	for _, o := range page.Rows {
		if !areaAgrees(o.Region, p.Region) || !officeAreaMatches(o, p.OfficeArea) || o.Address == "" {
			continue
		}
		o.Address = catalogAddress(o.Region, o.Address)
		o.Source = "地点线索 · 名录匹配"
		o.Detail = "名录仅核实网点和地址，尚未证实可盖指定邮戳。"
		o.Citation = 0
		if strings.Contains(compactOffice(o.Name), compactOffice(p.OfficeArea)) {
			matched = append(matched, o)
		} else {
			locations = append(locations, o)
		}
	}
	if len(matched) == 0 && len(locations) == 1 && !page.HasMore {
		return locations
	}
	return matched[:min(len(matched), 5)]
}
