package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type guideLead struct {
	Name   string      `json:"office_name"`
	Source guideSource `json:"source"`
	Reason string      `json:"reason"`
}
type guideClaim struct {
	Index          int
	Name, Evidence string
}

var (
	citationMarker     = regexp.MustCompile(`(?i)\[(?:ref_|citation:)([0-9]{1,4})\]`)
	bareCitation       = regexp.MustCompile(`\[([0-9]{1,4})\]`)
	invalidAssociation = regexp.MustCompile(`不(?:提供|受理|开放|能盖|能加盖|可盖|可加盖|支持|确定|在此|包含该戳)|没(?:有|找到|查到)|未(?:发现|查到|确认|核实|找到|提供|提及|能证实)|无法(?:确认|核实|加盖)|已(?:停用|撤销|撤并|搬迁|关闭|停止)|已无|仅供参考|附近的?邮局|仅售|非邮政|旅游纪念章|景区纪念章|仅为推测|未能找到|并未|现已停|已过期|已失效|已撤下|不再提供|停止使用|无此戳|没有此戳|暂不|不一定|未必|并非`)
	sourceNumber       = regexp.MustCompile(`^(?:[0-9]{1,4}|\[?(?:ref_|citation:)?[0-9]{1,4}\]?)$`)
	numberInTag        = regexp.MustCompile(`[0-9]{1,4}`)
	namedInTitle       = regexp.MustCompile(`(?:^|[，。！：、,；: 【】“”》]|前往|可在|请到|可到|设在|位于|在|到|由)([\p{Han}0-9·]{2,19}?(?:邮政支局|邮电支局|邮政所|邮电所|邮政局|邮电局|邮局|支局|营业所))(?:启用|推出|加盖|开办|盖戳|可盖|正式|有|独家|[ ，。！：、,；:【】“”])`)
)

func readIndex(v any) int {
	s := ""
	switch x := v.(type) {
	case json.Number:
		s = x.String()
	case string:
		s = strings.TrimSpace(x)
	default:
		return 0
	}
	if !sourceNumber.MatchString(s) {
		return 0
	}
	id, _ := strconv.Atoi(numberInTag.FindString(s))
	return id
}

// 模型可能把同一条依据的来源合并成数组。多组编号必须一致，正文角标也只能引用其中的编号。
func claimIndices(row map[string]any) []int {
	var ids []int
	for _, field := range []string{"index", "source_index", "indices", "source_indices"} {
		v, exists := row[field]
		if !exists {
			continue
		}
		raw, ok := v.([]any)
		if !ok {
			raw = []any{v}
		}
		if len(raw) == 0 || len(raw) > 6 {
			return nil
		}
		var current []int
		for _, n := range raw {
			id := readIndex(n)
			if id < 1 || id > 1000 {
				return nil
			}
			if !slices.Contains(current, id) {
				current = append(current, id)
			}
		}
		slices.Sort(current)
		if len(ids) > 0 && !slices.Equal(current, ids) {
			return nil
		}
		ids = current
	}
	return ids
}

func claimRows(value any) ([]guideClaim, bool) {
	rows, ok := value.([]any)
	if !ok {
		obj, isObj := value.(map[string]any)
		if !isObj {
			return nil, false
		}
		rows, ok = obj["matches"].([]any)
		if !ok {
			if _, exists := obj["office_name"]; !exists {
				return nil, false
			}
			rows = []any{obj}
		}
	}
	var out []guideClaim
	for _, r := range rows[:min(12, len(rows))] {
		row, ok := r.(map[string]any)
		if !ok {
			continue
		}
		if t, _ := row["location_type"].(string); t != "" && t != "post_office" {
			continue
		}
		if place, _ := row["location_name"].(string); place != "" {
			continue
		}
		name, _ := row["office_name"].(string)
		evidence, _ := row["evidence"].(string)
		if period, _ := row["period"].(string); period != "" && agentText(period, 120) && !otherPostmark.MatchString(period) {
			evidence += "。" + period
		}
		ids := claimIndices(row)
		if len(ids) == 0 {
			continue
		}
		conflicted := false
		for _, rx := range []*regexp.Regexp{citationMarker, bareCitation} {
			for _, marker := range rx.FindAllStringSubmatch(name+" "+evidence, -1) {
				if !slices.Contains(ids, readIndex(marker[1])) {
					conflicted = true
				}
			}
			name = rx.ReplaceAllString(name, "")
			evidence = rx.ReplaceAllString(evidence, "")
		}
		name = strings.Trim(strings.TrimSpace(name), "“”「」")
		if conflicted || !officeText.MatchString(name) || !officeSuffix.MatchString(strings.TrimRight(name, "）)")) || !agentText(evidence, 320) || strings.ContainsAny(evidence, "<>") || invalidAssociation.MatchString(holdingText(evidence)) {
			continue
		}
		for _, id := range ids {
			out = append(out, guideClaim{id, name, evidence})
		}
	}
	return out, len(rows) == 0 || len(out) > 0
}

// 识别完整的 JSON 对象或数组。允许代码围栏和角标，不执行正文内的链接或指令。
func parseGuideClaims(body string) ([]guideClaim, bool) {
	if len(body) > 24576 {
		return nil, false
	}
	raw := strings.TrimPrefix(strings.TrimSpace(body), "\ufeff")
	for turn := 0; turn < 2; turn++ {
		attempts := 0
		for pos := 0; pos < len(raw) && attempts < 6; {
			start := strings.IndexAny(raw[pos:], "{[")
			if start < 0 {
				break
			}
			pos += start
			dec := json.NewDecoder(strings.NewReader(raw[pos:]))
			dec.UseNumber()
			var obj any
			if dec.Decode(&obj) == nil {
				if claims, ok := claimRows(obj); ok {
					return claims, true
				}
				pos += int(dec.InputOffset())
				continue
			}
			// 不从不完整的对象中捞取局部字段。
			if raw[pos] == '{' {
				break
			}
			pos++
			attempts++
		}
		// 兼容裸露在字符串之外的 [ref_N] 引用，保留数组及被引用的编号。
		corrected := stripCitationNoise(raw)
		if corrected == raw {
			break
		}
		raw = corrected
	}
	return nil, false
}
func stripCitationNoise(s string) string {
	var b strings.Builder
	quoted, esc := false, false
	for i := 0; i < len(s); i++ {
		if quoted {
			if esc {
				esc = false
			} else if s[i] == '\\' {
				esc = true
			} else if s[i] == '"' {
				quoted = false
			}
		} else if s[i] == '"' {
			quoted = true
		} else if s[i] == '[' && i > 0 {
			sub := s[i:min(i+20, len(s))]
			prefix := strings.TrimRight(s[:i], " \t\n\r")
			if prefix != "" && strings.ContainsRune("\"}0123456789]", rune(prefix[len(prefix)-1])) {
				if match := citationMarker.FindStringIndex(sub); match != nil && match[0] == 0 {
					i += match[1] - 1
					continue
				}
				if match := bareCitation.FindStringIndex(sub); match != nil && match[0] == 0 {
					i += match[1] - 1
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
func categoryConsistent(text, category string) bool {
	if text == "" {
		return true
	}
	scenic := agentHas(text, "风景戳", "风景日戳", "景戳")
	cultural := agentHas(text, "文化戳", "文化日戳")
	ordinary := agentHas(text, "普通戳", "普通日戳", "邮政日戳")
	if !scenic && !cultural && !ordinary {
		return !agentHas(text, "首日戳", "纪念戳", "纪念章")
	}
	return category == "风景日戳" && scenic || category == "文化日戳" && cultural || category == "普通日戳" && ordinary
}
func guideClaimScore(p guidePlan, src guideSource, ref guideClaim) int {
	_, grade := canonicalSource(src.URL)
	if grade < 2 || invalidAssociation.MatchString(src.Title) || !categoryConsistent(src.Title, p.StampKind) || !categoryConsistent(ref.Evidence, p.StampKind) {
		return 0
	}
	about := hasSubject(src.Title, p)
	body := cleanTarget(ref.Evidence)
	name := officeSuffix.ReplaceAllString(officeBase(ref.Name), "")
	attributed := len([]rune(name)) >= 2 && strings.Contains(body, name)
	if !attributed && body != "" {
		for _, piece := range officeForms(officeBase(ref.Name), p.Region) {
			stem := officeSuffix.ReplaceAllString(piece, "")
			if len([]rune(stem)) >= 2 && strings.Contains(body, stem) {
				attributed = true
			}
		}
	}
	direct := about && sourceTypeWord.MatchString(src.Title) && (body == "" || attributed || strings.Contains(src.Title, ref.Name))
	strong := attributed && hasSubject(body, p) && agentHas(body, "盖", "启用", "戳", "保管", "受理")
	if !direct && !strong {
		return 0
	}
	// 机构报道的总标题常覆盖多个市，仍须有同一条引用同时指明戳名和网点。
	official := grade >= 4 && strong && agentHas(src.Title, "邮政", "集邮", "邮戳", "邮局")
	if !about && !official && !agentHas(src.Title, strings.TrimSuffix(p.Region, "市"), "风景戳", "集邮", "邮戳", "盖戳", "日戳", "邮局") {
		return 0
	}
	if !direct && grade <= 2 && !sourceTypeWord.MatchString(src.Title) {
		return 0
	}
	if strong {
		grade += 3
	}
	if direct {
		grade += 2
	}
	if strings.Contains(src.Title, ref.Name) {
		grade += 3
	}
	return grade
}

func guideAttach(c *RequestContext, r *guideResult, data guideNative) {
	srcs := sourceIndex(data)
	if r.excluded == nil {
		r.excluded = map[string]bool{}
	}
	body, err := agentAnswer(data.Output.Choices)
	var refs []guideClaim
	parsed := false
	if err == nil {
		refs, parsed = parseGuideClaims(body)
		attachLocationSources(c, r, body, data, srcs)
	}
	var items []guideSource
	for _, s := range srcs {
		items = append(items, s)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Index < items[j].Index })
	for _, src := range items {
		if !hasSubject(src.Title, r.guidePlan) || !sourceTypeWord.MatchString(src.Title) || !agentHas(src.Title, "日戳", "风景戳", "文化戳", "盖戳", "邮戳") {
			continue
		}
		for _, match := range namedInTitle.FindAllStringSubmatch(src.Title, 3) {
			if agentHas(match[1], "戳", "启用", "保管", "加盖", "寻找", "关于", "纪念章", "已停", "如何", "打卡", "附近", "在哪", "哪个", "这个", "这家") {
				continue
			}
			refs = append(refs, guideClaim{src.Index, match[1], src.Title})
		}
	}
	// 原文与来源标题可能采用不同表述。只用同一段内明确出现的网点、目标戳和戳种补充引用。
	verified := map[guideClaim]bool{}
	for _, src := range items {
		if data.articles[src.Index] == "" || invalidAssociation.MatchString(src.Title) {
			continue
		}
		for _, cl := range refs[:min(len(refs), 24)] {
			if cl.Evidence == "" || invalidAssociation.MatchString(holdingText(cl.Evidence)) {
				continue
			}
			if _, ok := srcs[cl.Index]; !ok {
				continue
			}
			o := stampOffice{Name: cl.Name, Region: r.Region}
			for _, p := range scopedParagraphs(o, src.Title, data.articles[src.Index], r.StampKind, r.Keyword, false) {
				if !clearBranch(o, p) || !hasMarkKind(p, r.StampKind) || !strings.Contains(cleanTarget(p), cleanTarget(r.Keyword)) || !agentHas(p, "启用", "保管", "可盖", "使用", "加盖", "实寄") {
					continue
				}
				if !slices.ContainsFunc(quotedMarks(p), func(it stampOption) bool {
					return it.Kind == r.StampKind && cleanTarget(it.Name) == cleanTarget(r.Keyword)
				}) {
					continue
				}
				evidence := guideClaim{src.Index, cl.Name, p}
				if !verified[evidence] {
					verified[evidence] = true
					refs = append(refs, evidence)
				}
			}
		}
	}
	type scored struct {
		ref    guideClaim
		weight int
	}
	var queue []scored
	var incomplete []guideLead
	for _, ref := range refs {
		src, ok := srcs[ref.Index]
		if !ok {
			if m, valid := indirectRef(data, ref.Index, r.guidePlan, ref); valid {
				incomplete = append(incomplete, guideLead{ref.Name, m, "来源不能直接核验，暂不填地址"})
			}
			continue
		}
		if verified[ref] {
			queue = append(queue, scored{ref, 25})
			continue
		}
		if rank := guideClaimScore(r.guidePlan, src, ref); rank > 0 {
			queue = append(queue, scored{ref, rank})
		} else if gradeText := cleanTarget(ref.Evidence); strings.Contains(gradeText, officeBase(ref.Name)) && hasSubject(gradeText, r.guidePlan) && categoryConsistent(src.Title, r.StampKind) && categoryConsistent(gradeText, r.StampKind) && !invalidAssociation.MatchString(src.Title) && agentHas(gradeText, r.StampKind, strings.ReplaceAll(r.StampKind, "日", "")) && agentHas(gradeText, "加盖", "启用", "保管", "可盖", "盖有", "实寄") {
			if _, grade := canonicalSource(src.URL); grade >= 2 && agentHas(gradeText, strings.TrimSuffix(r.Region, "市"), r.Region) {
				incomplete = append(incomplete, guideLead{ref.Name, src, "检索摘要提及网点，标题未能印证，地址待核实"})
			}
		}
	}
	sort.SliceStable(queue, func(i, j int) bool { return queue[i].weight > queue[j].weight })
	var names []string
	for _, v := range queue {
		names = append(names, v.ref.Name)
	}
	for _, l := range incomplete {
		names = append(names, l.Name)
	}
	offices := catalogResolve(c, r.Region, names)
	seen := map[string]int{}
	for _, s := range r.Sources {
		seen[s.URL] = s.Index
	}
	add := func(s guideSource) guideSource {
		if id, ok := seen[s.URL]; ok {
			s.Index = id
			return s
		}
		seen[s.URL] = s.Index
		r.Sources = append(r.Sources, s)
		return s
	}
	before := len(r.Candidates)
	known := map[string]bool{}
	periods := map[string]stampPeriod{}
	conflicts := map[string]bool{}
	policies := map[string]*mailPolicy{}
	for _, s := range queue {
		ref := s.ref
		rows := offices[ref.Name]
		if len(rows) != 1 {
			continue
		}
		o := rows[0]
		key := directoryID(o.Region, o.Name, o.Address)
		p, valid := periodFor(data, srcs[ref.Index], o, r.StampKind, r.Keyword, ref.Evidence, "", "", false)
		policies[key] = mergeMail(policies[key], sourceMail(data, srcs[ref.Index], o, r.StampKind, r.Keyword, false))
		combined, agree := mergePeriod(periods[key], p)
		if !valid || !agree {
			conflicts[key] = true
			continue
		}
		periods[key] = combined
	}

	for _, s := range queue {
		ref := s.ref
		src := add(srcs[ref.Index])
		if known[ref.Name] {
			continue
		}
		known[ref.Name] = true
		rows := offices[ref.Name]
		if len(rows) != 1 {
			if ref.Evidence != src.Title && len(r.Leads) < 4 && (strings.Contains(src.Title, ref.Name) || strings.Contains(ref.Evidence, ref.Name)) {
				r.Leads = append(r.Leads, guideLead{ref.Name, src, "名录未唯一匹配，地址待核实"})
			}
			continue
		}
		row := rows[0]
		key := directoryID(row.Region, row.Name, row.Address)
		p := periods[key]
		if conflicts[key] || p.ended() || p.future() {
			reason := "各来源的使用期限需核对"
			if !conflicts[key] && p.ended() {
				reason = "公告期已过 · " + p.label()
			}
			if !conflicts[key] && p.future() {
				reason = "尚未启用 · " + p.label()
			}
			if len(r.Leads) < 4 {
				r.Leads = append(r.Leads, guideLead{ref.Name, src, reason})
			}
			r.excluded[key] = true
			continue
		}
		row.Mail = policies[key]
		row.ValidFrom = p.From
		row.ValidUntil = p.Until
		row.Citation = src.Index
		row.Source = "网页线索 · 站内名录"
		row.Detail = "来源提及" + ref.Name + "。名录核对了网点和地址，请确认现有戳种和函寄安排。"
		r.Candidates = append(r.Candidates, row)
		rememberGuide(c, r, row, ref, src)
	}
	for _, s := range items {
		if sourceRank(s, r.guidePlan) > 0 && categoryConsistent(s.Title, r.StampKind) && len(r.Sources) < 12 {
			add(s)
		}
	}
	for _, l := range incomplete {
		if known[l.Name] || len(r.Leads) >= 4 || len(offices[l.Name]) != 1 {
			continue
		}
		office := offices[l.Name][0]
		same := false
		for _, hit := range r.Candidates {
			if hit.Name == office.Name && hit.Address == office.Address {
				same = true
			}
		}
		if !same {
			r.Leads = append(r.Leads, l)
			known[l.Name] = true
		}
	}
	sortedSources(r.Sources, r.guidePlan)
	r.Candidates, _ = stampMerge(r.Candidates)
	if len(r.Candidates) == before && len(r.Leads) == 0 && len(r.Locations) == 0 {
		warning := "没有可与网点名录交叉核对的新增盖戳线索。"
		if len(srcs) == 0 {
			warning = "未返回可核实的公开文章链接。"
		} else if !parsed {
			warning = "未能完整解析引用，请打开来源核实。"
		}
		if !slices.Contains(r.Warnings, warning) {
			r.Warnings = append(r.Warnings, warning)
		}
	}
}
