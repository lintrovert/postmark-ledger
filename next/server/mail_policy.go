package main

import (
	"regexp"
	"strings"
)

// 戳期、来信收件期和交寄期分开。没有明确文字时保留未知状态。
type mailPolicy struct {
	Status          string `json:"status"`
	Arrive          string `json:"arrive_by,omitempty"`
	Send            string `json:"send_by,omitempty"`
	Hours           string `json:"hours,omitempty"`
	AddressReview   bool   `json:"address_review,omitempty"`
	Address         string `json:"address,omitempty"`
	Postal          string `json:"postal_code,omitempty"`
	AddressConflict bool   `json:"address_conflict,omitempty"`
	Source          string `json:"source_url,omitempty"`
}

var (
	mailSignal   = regexp.MustCompile(`函寄|函盖|函求|来函|邮寄求戳|寄递求戳|来信|寄达|寄到|收到为准|收件截止|寄出邮戳|交寄截止|寄出截止|寄出日期为准|寄信求戳|邮寄代盖|代客加盖|仅限?现场|只限?现场|只接受现场|仅限?到场|现场办理|现场加盖|现场盖戳`)
	mailOnly     = regexp.MustCompile(`(?:仅限?|只限?|只接受|仅接受|须|需本人)(?:到场|现场|到局|到店|到柜台)|(?:不再|不予|不可(?:以)?|不能|不|拒绝)(?:接受|提供|支持|受理|办理|通过)?(?:邮寄代盖|来函|函寄|函盖|函求|寄信求戳|邮寄求戳|邮寄申请)`)
	mailPaused   = regexp.MustCompile(`(?:暂不|暂停|停止|暂缓|中止|不再)(?:接受|提供|支持|受理|办理)?(?:邮寄代盖|来函|函寄|函盖|函求|寄信求戳|邮寄求戳|邮寄申请)|(?:函寄|函盖|函求)(?:业务|服务)?(?:已)?(?:暂停|停止|取消)`)
	mailAccepted = regexp.MustCompile(`(?:欢迎|接受|可(?:以)?|支持|受理|提供|办理|开放|允许)(?:通过|办理|受理|提供|接受)?(?:邮寄代盖|来函|函寄|函盖|函求|寄信求戳|邮寄求戳|邮寄申请)|(?:函寄|函盖|函求)(?:业务|服务)?(?:已)?(?:开通|开放|恢复)|(?:函寄|函盖|函求)(?:地址|收件地址|受理时间)`)
	deliveryDate = regexp.MustCompile(`(?:寄达|收到为准|收件截止|到达为准|截止收件|来信送达|送达本局|到局为准|收到来信)`)
	postingDate  = regexp.MustCompile(`(?:寄出邮戳|寄发邮戳|寄件邮戳|交寄|寄出日期|寄出时间|寄出截止|寄出为准|邮戳日期为准|寄出地邮戳|前寄出|日寄出)`)
	mailDate     = regexp.MustCompile(fullStampDay)
	mailHours    = regexp.MustCompile(`(?:每天|每日|营业时间|现场时间|加盖时间|开放时间|服务时间|办理时间)[为：:]?((?:[01]?\d|2[0-3])[:：][0-5]\d(?:至|到|[-—–~～])(?:[01]?\d|2[0-3])[:：][0-5]\d)`)
)

// 拒绝来函与无戳是两种不同情况。只移除针对函寄的明确限制，再判断持戳证据。
func holdingText(text string) string {
	text = mailPaused.ReplaceAllString(text, "")
	return mailOnly.ReplaceAllString(text, "")
}

// 只保留明确标为函寄收件点的公共机构地址。联系人、电话、居民楼及不完整地址仅提示人工核对。
var mailAddressLabel = regexp.MustCompile(`(?:函寄(?:收件|邮寄)?地址|邮寄求戳地址|来函地址|函盖地址|来信请寄(?:至)?|函寄请寄(?:至)?|函寄收件地址)(?:为|是)?[：: ]*([^。；;！!\n]{4,200})`)
var mailPostal = regexp.MustCompile(`(?:邮政编码|邮编)[：: ]*([0-9]{6})(?:[^0-9]|$)`)
var publicStreet = regexp.MustCompile(`(?:路|街|巷|道|弄|镇|乡|村|里|广场|街区|邮政信箱|号信箱)`)
var houseDetail = regexp.MustCompile(`[0-9]+(?:栋|室|单元|幢|楼[0-9]|层[0-9])|(?:手机|邮箱|电话|联系人|收件人|微信|家属院|小区|公寓|住宅|同上|原址|另行|待定|https?://)`)

func extractMailAddress(text string, p *mailPolicy) {
	matches := mailAddressLabel.FindAllStringSubmatch(text, 4)
	if len(matches) == 0 {
		return
	}
	p.AddressReview = true
	for _, m := range matches {
		addr := strings.Trim(strings.TrimSpace(m[1]), " ，,：:")
		for _, sep := range []string{"，", ",", "邮编", "邮政编码", "联系人", "收件人", "电话", "手机", "（", "("} {
			if j := strings.Index(addr, sep); j >= 0 {
				addr = addr[:j]
			}
		}
		addr = strings.TrimSpace(addr)
		if len([]rune(addr)) < 7 || !agentText(addr, 140) || !publicStreet.MatchString(addr) || houseDetail.MatchString(addr) || agentPrivateRE.MatchString(addr) || strings.ContainsAny(addr, "<>{}@") || !agentHas(addr, "省", "市", "区", "县", "自治区", "邮政信箱") {
			continue
		}
		if p.Address != "" && compactOffice(addr) != compactOffice(p.Address) {
			p.Address = ""
			p.Postal = ""
			p.AddressConflict = true
			return
		}
		p.Address = addr
	}
	if p.Address != "" {
		zips := mailPostal.FindAllStringSubmatch(text, 4)
		for _, z := range zips {
			if p.Postal != "" && p.Postal != z[1] {
				p.Postal = ""
				p.AddressConflict = true
				return
			}
			p.Postal = z[1]
		}
	}
}
func mergeMail(a, b *mailPolicy) *mailPolicy {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	p := *a
	if p.Status == "unknown" {
		p.Status = b.Status
		p.Source = b.Source
	}
	if b.Status != "unknown" && p.Status != b.Status {
		p.Status = "review"
	}
	for _, pair := range [][2]*string{{&p.Arrive, &b.Arrive}, {&p.Send, &b.Send}, {&p.Hours, &b.Hours}} {
		if *pair[0] == "" {
			*pair[0] = *pair[1]
		} else if *pair[1] != "" && *pair[0] != *pair[1] {
			*pair[0] = ""
			p.Status = "review"
		}
	}
	p.AddressReview = p.AddressReview || b.AddressReview
	p.AddressConflict = p.AddressConflict || b.AddressConflict || p.Address != "" && b.Address != "" && compactOffice(p.Address) != compactOffice(b.Address) || p.Postal != "" && b.Postal != "" && p.Postal != b.Postal
	if p.AddressConflict {
		p.Address = ""
		p.Postal = ""
		p.AddressReview = true
	} else if b.Address != "" {
		if p.Address == "" {
			p.Address = b.Address
			if b.Source != "" {
				p.Source = b.Source
			}
		}
		if p.Postal == "" {
			p.Postal = b.Postal
		}
	}
	if p.Status == "review" {
		p.Send = ""
		p.Arrive = ""
	}
	return &p
}

func mailClause(s string) bool {
	return deliveryDate.MatchString(s) || postingDate.MatchString(s) || agentHas(s, "函寄截止", "来函截止", "来信截止", "函盖截止", "函求截止", "收函截止", "来函期限", "函寄期限", "函寄时间")
}

// 防止来函截止日期被误记为停用日。保留同句中明确写出的使用期。
func withoutMailDates(text string) string {
	if !mailClause(text) {
		return text
	}
	var keep []string
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("，,；;。！？!\n", r) }) {
		if !mailClause(part) {
			keep = append(keep, part)
			continue
		}
		if pos := mailSignal.FindStringIndex(part); pos != nil && pos[0] > 0 && agentHas(part[:pos[0]], "使用期", "有效至", "有效期", "启用时间", "戳期") && len(mailDate.FindAllStringIndex(part, -1)) >= 2 {
			keep = append(keep, part[:pos[0]])
		}
	}
	return strings.Join(keep, "。")
}

func parseMail(text string) *mailPolicy {
	text = compactPeriodText(text)
	p := &mailPolicy{Status: "unknown"}
	if m := mailHours.FindStringSubmatch(text); m != nil {
		p.Hours = m[1]
	}
	if !mailSignal.MatchString(text) && !mailOnly.MatchString(text) && p.Hours == "" {
		return nil
	}
	p.AddressReview = agentHas(text, "函寄地址", "来函地址", "函寄收件", "另寄", "函寄请寄", "寄至", "代收点")
	extractMailAddress(text, p)
	switch {
	case agentHas(text, "是否接受", "是否支持", "未经核实", "可能接受", "咨询确认", "尚未确认", "未明确", "未能确认", "未曾确认", "没有明确", "尚待", "无法确认", "能否函寄", "据传", "似乎", "不知道", "不知是否", "未经确认", "可否函寄", "不确定", "据说", "以实际为准", "不保证", "未说明", "不清楚", "尚不清楚", "不一定", "？", "?"):
		p.Status = "review"
	case mailPaused.MatchString(text):
		p.Status = "suspended"
	case mailOnly.MatchString(text):
		p.Status = "onsite"
	case mailAccepted.MatchString(text):
		p.Status = "accepted"
	}
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；;！!\n", r) }) {
		if !mailClause(part) {
			continue
		}
		// “函寄截止 5 月 6 日”缺少年份及判定依据，不能自行补齐。
		datePart := part
		var dates []string
		for _, part := range strings.FieldsFunc(datePart, func(r rune) bool { return r == '，' || r == ',' }) {
			if !mailClause(part) && agentHas(part, "启用", "有效", "戳期", "使用", "活动", "展期") {
				continue
			}
			for _, m := range mailDate.FindAllStringSubmatch(part, 4) {
				dates = append(dates, periodDay(m[1], m[2], m[3]))
			}
		}
		if !agentHas(part, "前", "截至", "截止", "最晚", "不得晚于", "为准", "不晚于", "须在", "需在", "含当日", "最后") {
			continue
		}
		arr, send := deliveryDate.MatchString(part), postingDate.MatchString(part)
		if len(dates) != 1 || dates[0] == "" || arr == send || agentHas(part, "或可", "待定", "预计", "往年", "去年", "建议于") {
			if p.Status != "onsite" && p.Status != "suspended" {
				p.Status = "review"
			}
			continue
		}
		dst := &p.Arrive
		if send {
			dst = &p.Send
		}
		if *dst != "" && *dst != dates[0] {
			p.Status = "review"
		}
		*dst = dates[0]
	}
	if p.Status == "review" {
		p.Arrive = ""
		p.Send = ""
	}
	if p.Status == "unknown" && p.Hours == "" && p.Arrive == "" && p.Send == "" && !p.AddressReview {
		return nil
	}
	return p
}

func sourceMail(data guideNative, src guideSource, o stampOffice, kind, name string, district bool) *mailPolicy {
	// 仅从可定位到该局、该戳的原文提取，不把模型摘要、私人历史或地图地址当作受理承诺。
	url, grade := canonicalSource(src.URL)
	if grade < 4 || url == "" || data.articles[src.Index] == "" {
		return nil
	}
	var policy *mailPolicy
	for _, line := range scopedParagraphs(o, src.Title, data.articles[src.Index], kind, name, district) {
		if containsOtherKind(line, kind) || otherPostmark.MatchString(line) || agentHas(line, "分别", "除外", "另有规定") {
			continue
		}
		marks := quotedMarks(line)
		if len(marks) > 1 && !agentHas(line, "均接受函寄", "均可函寄", "均仅限现场", "全部可函寄", "均不受理函寄") {
			continue
		}
		if name != kind && name != "" && !strings.Contains(cleanTarget(line), cleanTarget(name)) && !strings.Contains(cleanTarget(src.Title), cleanTarget(name)) {
			continue
		}
		p := parseMail(line)
		if p == nil {
			continue
		}
		p.Source = url
		if grade < 5 {
			p.Address = ""
			p.Postal = ""
		}
		if grade < 5 && p.Status == "accepted" {
			p.Status = "review"
		}
		policy = mergeMail(policy, p)
	}
	return policy
}
