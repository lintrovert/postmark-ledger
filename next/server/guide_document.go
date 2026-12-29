package main

import (
	"regexp"
	"slices"
	"strings"
)

var (
	mixedMotifs     = regexp.MustCompile(`以([\p{Han}·、]{5,92})等(?:元素|图案|景点)为题材.{0,18}(?:日戳|风景戳).{0,12}纪念戳`)
	kindFirst       = regexp.MustCompile(`(风景日?戳|文化日?戳|普通日?戳|常设日戳|营业日戳)[：:]?“([^”]{1,28})”`)
	documentKind    = regexp.MustCompile(`(?:风景|文化|普通)(?:邮政)?日?戳`)
	otherPostmark   = regexp.MustCompile(`(?:纪念邮?|邮资机(?:宣传)?|首日|宣传|销票|临时|特种|机宣)戳|纪念章`)
	officeInArticle = regexp.MustCompile(`邮政支局|邮政所|邮政营业所|邮电支局|邮政局|邮电局|邮局|支局`)
	namedSet        = regexp.MustCompile(`(?:“[^”]{1,32}”[、，,和与及\s]*){1,24}(?:等|共计|共|这|的|以|为|[一二两三四五六七八九十百0-9]+|枚|个|款|图案|元素|题材|设计|制作|系列|彩色|套色|套印|分别|使用|启用|组成|主题){0,18}((?:风景|普通|文化)(?:邮政)?日?戳)`)
	quotedMark      = regexp.MustCompile(`“([^”]{1,32})”`)
)

func markKind(s string) string {
	return atlasKind(strings.ReplaceAll(strings.TrimSpace(s), "邮政日戳", "日戳"))
}
func hasMarkKind(s, kind string) bool {
	for _, k := range documentKind.FindAllString(s, -1) {
		if markKind(k) == kind {
			return true
		}
	}
	return kind == "普通日戳" && agentHas(s, "邮政日戳", "营业日戳", "地名日戳") && !documentKind.MatchString(s)
}
func plainName(s string) string {
	return strings.NewReplacer("‘", "“", "’", "”", "「", "“", "」", "”", "《", "“", "》", "”").Replace(s)
}
func hasAreaText(o stampOffice, text string, districtRequired bool) bool {
	city, district := officeAreaNames(o)
	if districtRequired && (district == "" || !strings.Contains(text, district)) {
		return false
	}
	if city != "" && strings.Contains(text, strings.TrimSuffix(city, "市")) {
		return true
	}
	if strings.HasSuffix(district, "市") || strings.HasSuffix(district, "县") {
		return strings.Contains(text, district) || len([]rune(district)) > 2 && strings.Contains(text, strings.TrimSuffix(district, "市"))
	}
	return false
}
func markAlias(o stampOffice) string {
	return officeSuffix.ReplaceAllString(officeBase(o.Name), "") + "邮局"
}

// 一段内提到多个不同网点时不做整段归属。引用中的原始名称仍须与名录匹配。
func clearBranch(o stampOffice, paragraph string) bool {
	if !branchMentioned(o, o.Name, paragraph) {
		return false
	}
	for _, suffix := range []string{o.Name, markAlias(o), strings.TrimSuffix(o.Name, "邮政支局") + "支局"} {
		paragraph = strings.ReplaceAll(paragraph, suffix, "")
	}
	paragraph = strings.NewReplacer("该支局", "", "该邮局", "", "本邮局", "", "本支局", "", "邮局工作人员", "").Replace(paragraph)
	return !officeInArticle.MatchString(paragraph)
}

func containsOtherKind(line, kind string) bool {
	if otherPostmark.MatchString(line) {
		return true
	}
	for _, m := range documentKind.FindAllString(line, -1) {
		if markKind(m) != kind {
			return true
		}
	}
	return false
}

var sharedExpiry = regexp.MustCompile(`(?:截[止至](?:使用)?(?:日期|时间)?|使用期(?:限)?|有效期)(?:均|都|统一)(?:为|至|到)|(?:均|都)(?:使用|有效|延长)至`)

// 仅在原文明示多个网点共用同一截止日时，才能跨网点读取期限。不能据此新增戳名。
func commonDeadline(o stampOffice, title, paragraph, kind, name string, district bool) (stampPeriod, bool) {
	if !sharedExpiry.MatchString(paragraph) || !branchMentioned(o, o.Name, paragraph) || !hasMarkKind(paragraph, kind) || containsOtherKind(paragraph, kind) || agentHas(paragraph, "分别截至", "分别截止", "分别为") || invalidAssociation.MatchString(paragraph) {
		return stampPeriod{}, false
	}
	_, area := officeAreaNames(o)
	if district && !strings.Contains(paragraph, area) {
		return stampPeriod{}, false
	}
	topic := cleanTarget(name)
	matched := topic != "" && name != kind && strings.Contains(cleanTarget(title+paragraph), topic)
	if !matched && hasMarkKind(title, kind) {
		if m := officeTitleTopic.FindStringSubmatch(title); m != nil {
			shared := cleanTarget(strings.Trim(m[1], "“”‘’《》"))
			for _, word := range areaNames(o.Region) {
				shared = strings.TrimPrefix(shared, word)
			}
			matched = len([]rune(shared)) >= 4 && strings.HasSuffix(topic, shared)
		}
	}
	if !matched {
		return stampPeriod{}, false
	}
	p, ok := stampValidity(paragraph, "")
	return stampPeriod{Until: p.Until}, ok && p.Until != ""
}
func scopedParagraphs(o stampOffice, title, article, kind, name string, district bool) []string {
	if article == "" || !hasAreaText(o, title+article, district) {
		return nil
	}
	var matches []string
	paras := strings.Split(article, "\n")
	for i, p := range paras {
		if common, ok := commonDeadline(o, title, p, kind, name, district); ok {
			matches = append(matches, "有效至"+common.Until)
			continue
		}
		titleOffice := clearBranch(o, title) && !officeInArticle.MatchString(p) && hasMarkKind(p, kind) && name != "" && strings.Contains(p, name)
		if !clearBranch(o, p) && !titleOffice || invalidAssociation.MatchString(holdingText(p)) {
			continue
		}
		header := title
		if i > 0 && len([]rune(paras[i-1])) <= 180 && !officeInArticle.MatchString(paras[i-1]) && strings.Contains(cleanTarget(paras[i-1]), cleanTarget(name)) {
			header += " " + paras[i-1]
		}
		if !hasMarkKind(header+p, kind) || name != kind && !strings.Contains(cleanTarget(header+p), cleanTarget(name)) {
			continue
		}
		_, area := officeAreaNames(o)
		if district && !strings.Contains(p+title, area) {
			continue
		}
		if i+1 < len(paras) && !officeInArticle.MatchString(paras[i+1]) && (mailSignal.MatchString(paras[i+1]) && !documentKind.MatchString(paras[i+1]) && len(quotedMark.FindAllString(paras[i+1], 1)) == 0 || strings.HasPrefix(paras[i+1], "该戳") || strings.HasPrefix(paras[i+1], "使用期限") || strings.HasPrefix(paras[i+1], "有效期至") || strings.HasPrefix(paras[i+1], "截止使用日期")) {
			p += "。" + paras[i+1]
		}
		for next := i + 1; next < len(paras) && next <= i+2; next++ {
			part := strings.TrimSpace(paras[next])
			if !mailAddressLabel.MatchString(part) || documentKind.MatchString(part) || otherPostmark.MatchString(part) || strings.Contains(p, part) {
				continue
			}
			if officeInArticle.MatchString(part) && !branchMentioned(o, o.Name, part) {
				break
			}
			if len(quotedMarks(p)) < 2 {
				p += "。" + part
			}
		}
		matches = append(matches, p)
		if len(matches) >= 5 {
			break
		}
	}
	return matches
}

func scopedPeriod(text, kind, name string) (stampPeriod, bool) {
	var p stampPeriod
	// 展期、促销时段、邮票发行和营业时间不能直接当作日戳的使用期。
	if agentHas(text, "邮展", "展期", "活动时间", "活动日期", "活动期间", "营业时间", "发行时间", "展览时间", "优惠期") {
		keep := []string{}
		for _, part := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；;！!，,\n", r) }) {
			if !agentHas(part, "邮展", "展期", "活动时间", "活动日期", "活动期间", "营业时间", "发行时间", "展览时间", "优惠期") || agentHas(part, "使用期", "有效期", "截止", "加盖期限") {
				keep = append(keep, part)
			}
		}
		text = strings.Join(keep, "。")
	}
	if !containsOtherKind(text, kind) && !strings.Contains(text, "分别") && len(quotedMarks(text)) < 2 {
		return stampValidity(text, "")
	}
	if !containsOtherKind(text, kind) && !strings.Contains(text, "分别") && len(documentKind.FindAllString(text, 3)) == 1 {
		return stampValidity(text, "")
	}
	for _, s := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；;！!\n", r) }) {
		if containsOtherKind(s, kind) || !hasMarkKind(s, kind) || name != "" && name != kind && !strings.Contains(cleanTarget(s), cleanTarget(name)) {
			continue
		}
		next, ok := stampValidity(s, "")
		if !ok {
			return p, false
		}
		p, ok = mergePeriod(p, next)
		if !ok {
			return p, false
		}
	}
	return p, true
}
func periodFor(data guideNative, src guideSource, o stampOffice, kind, name, evidence, period, until string, district bool) (stampPeriod, bool) {
	var doc stampPeriod
	paragraphs := scopedParagraphs(o, src.Title, data.articles[src.Index], kind, name, district)
	for _, s := range paragraphs {
		next, ok := scopedPeriod(s, kind, name)
		if !ok {
			return doc, false
		}
		if next != (stampPeriod{}) {
			doc, ok = mergePeriod(doc, next)
			if !ok {
				return doc, false
			}
		}
	}
	// 同一原文可记录多次换戳。不得从下一次启用倒推出上一枚的失效日。
	if len(paragraphs) > 0 {
		return doc, true
	}
	supplied, ok := scopedPeriod(src.Title+"。"+evidence, kind, name)
	if !ok {
		return supplied, false
	}
	if period != "" && !containsOtherKind(period, kind) && !containsOtherKind(evidence, kind) && !agentHas(period, "活动时间", "发行时间", "营业时间", "推测", "推算", "推断") {
		more, valid := stampValidity(period, "")
		if !valid {
			return supplied, false
		}
		if more.Until != "" && supplied.Until == "" && agentHas(evidence, "先后", "再次", "分别", "多次", "重新启用") {
			return supplied, true
		}
		supplied, valid = mergePeriod(supplied, more)
		if !valid {
			return supplied, false
		}
	}
	if until != "" && until != supplied.Until {
		if _, ok := stampValidity("", until); !ok {
			return supplied, false
		}
	}
	return supplied, true
}
func validMarkName(city, name string) bool {
	if name == "" || agentHas(name, "纪念戳", "邮资机", "首日戳", "不详", "未知", "待查", "未披露", "图案不明", "暂无", "其他", "日戳", "合计", "示例", "枚风景") {
		return false
	}
	return guidePublicPlace(city, name)
}

// 原文列举的同一组戳即使模型只返回其中一枚，也分别保留。短语前后不能含其他戳种或第二家网点。
func quotedMarks(line string) []stampOption {
	var out []stampOption
	line = plainName(line)
	for _, m := range kindFirst.FindAllStringSubmatch(line, 12) {
		kind := markKind(m[1])
		if m[1] == "常设日戳" || m[1] == "营业日戳" {
			kind = "普通日戳"
		}
		out = append(out, stampOption{Name: cleanStampName(m[2]), Kind: kind})
	}
	// 先消费“类别在前”的名称，防止紧随其后的另一个类别将前一枚重复归类。
	line = kindFirst.ReplaceAllString(line, "。")
	for _, m := range namedSet.FindAllStringSubmatch(line, 12) {
		kind := markKind(m[1])
		for _, word := range quotedMark.FindAllStringSubmatch(m[0], 24) {
			name := cleanStampName(word[1])
			if name == "" {
				continue
			}
			if !slices.ContainsFunc(out, func(s stampOption) bool { return s.Name == name && s.Kind == kind }) {
				out = append(out, stampOption{Name: name, Kind: kind})
			}
		}
	}
	return out
}

// 报道标题中的戳名和正文中列出的网点必须同时匹配。只接受明确列出的共同期限，不能凭标题推断。
func (r *officeStampResult) attachCommonNotice(src guideSource, article string) {
	tmp := officeStampResult{Office: r.Office}
	tmp.considerTitle(src)
	p := tmp.followUp
	if p == nil || !strings.Contains(cleanTarget(article), cleanTarget(p.Keyword)) {
		return
	}
	for _, line := range strings.Split(article, "\n") {
		end, ok := commonDeadline(*r.Office, src.Title, line, p.StampKind, p.Keyword, r.RequireDistrict)
		if !ok || !hasAreaText(*r.Office, src.Title+line, r.RequireDistrict) || !agentHas(line, "加盖", "使用", "盖戳", "提供") {
			continue
		}
		r.add(stampOption{Name: p.Keyword, Kind: p.StampKind, Source: "网页原文", Link: &src, Until: end.Until})
	}
}

func attachArticleMarks(r *officeStampResult, src guideSource, data guideNative) {
	o := *r.Office
	article := data.articles[src.Index]
	if article == "" || invalidAssociation.MatchString(src.Title) || !hasAreaText(o, src.Title+article, r.RequireDistrict) {
		return
	}
	city, district := officeAreaNames(o)
	r.attachCommonNotice(src, article)
	for _, p := range strings.Split(article, "\n") {
		if (clearBranch(o, p) || clearBranch(o, src.Title) && !officeInArticle.MatchString(strings.ReplaceAll(p, "该邮局", ""))) && !invalidAssociation.MatchString(holdingText(p)) && (!r.RequireDistrict || strings.Contains(src.Title+p, district)) {
			if m := mixedMotifs.FindStringSubmatch(p); m != nil && strings.Contains(m[1], "、") && !agentPrivateRE.MatchString(m[1]) && len(r.Motifs) < 2 {
				if !slices.ContainsFunc(r.Motifs, func(v designHint) bool { return v.Names == m[1] }) {
					r.Motifs = append(r.Motifs, designHint{m[1], src})
				}
			}
		}
		_, grade := canonicalSource(src.URL)
		profile := grade >= 4 && clearBranch(o, src.Title) && !officeInArticle.MatchString(p) && strings.Contains(p, "枚")
		if !clearBranch(o, p) && !profile || invalidAssociation.MatchString(holdingText(p)) || r.RequireDistrict && !strings.Contains(src.Title+p, district) {
			continue
		}
		if agentHas(p, "邮资机", "纪念戳", "首日戳", "纪念章") {
			for _, section := range strings.Split(p, "。") {
				if clearBranch(o, section) && !otherPostmark.MatchString(section) {
					p = section
					break
				}
			}
		}
		if !profile && !agentHas(p, "加盖", "盖销", "启用", "保管", "使用", "可盖", "提供", "投放", "实寄", "设有") || agentHas(holdingText(p), "邮资机", "纪念戳", "首日戳", "纪念章", "临时邮局", "不接受", "不提供") {
			continue
		}
		for _, it := range quotedMarks(p) {
			if !validMarkName(city, it.Name) || otherPostmark.MatchString(it.Name) || len(r.Stamps) >= 40 {
				continue
			}
			window, ok := periodFor(data, src, o, it.Kind, it.Name, p, "", "", r.RequireDistrict)
			it.Mail = sourceMail(data, src, o, it.Kind, it.Name, r.RequireDistrict)
			it.Source = "网页原文"
			it.Link = &src
			it.From = window.From
			it.Until = window.Until
			it.Review = !ok
			r.add(it)
		}
	}
}
