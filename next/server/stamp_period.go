package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// 戳的使用期只从明确的日期表述提取。年、月可从同一范围的起始日继承，不能从网页发布日期或当前年份补齐。
type stampPeriod struct{ From, Until string }

const (
	fullStampDay = `((?:19|20)[0-9]{2})[年./-]([0-9]{1,2})[月./-]([0-9]{1,2})(?:日|号)?`
	periodJoin   = `(?:起)?(?:至|到|[-—–~～]+)`
)

var (
	stampISODate  = regexp.MustCompile(`\b(?:19|20)[0-9]{2}[-./][01]?[0-9][-./][0-3]?[0-9]\b`)
	validRange    = regexp.MustCompile(fullStampDay + periodJoin + `(?:((?:19|20)[0-9]{2})[年./-])?(?:([0-9]{1,2})[月./-])?([0-9]{1,2})(?:日|号)?`)
	explicitEnd   = regexp.MustCompile(`(?:截至|截止(?:日期|时间|日)?(?:到|至)?|有效期至|有效至|使用(?:期限|日期|时间)?至|延长至|延期至|限用至|盖至|从即日起至|即日起至|至|到)(?:使用日期)?(?:均为|为)?[：:]?` + fullStampDay)
	endAfter      = regexp.MustCompile(fullStampDay + `(?:当天)?(?:为止|截止|止|到期)`)
	explicitBegin = regexp.MustCompile(`(?:启用日期|启用时间|开始日期|使用起始日期)(?:为)?[：:]?` + fullStampDay)
	beginAfter    = regexp.MustCompile(`(?:自|从)?` + fullStampDay + `(?:起启用|起使用|开始使用|起加盖|正式启用|起生效|起提供|起至今)`)
	oneDay        = regexp.MustCompile(`(?:仅限|只限|仅于|仅在|限于|只在|限用|仅使用|只使用)[：:]?` + fullStampDay + `(?:当日|当天|一天|限时|使用|加盖|启用|$|[，,。；;])`)
	vagueEnd      = regexp.MustCompile(`(?:截至|截止(?:日期|日|时间)?|有效至|有效期至|使用至|延期至|至)(?:为|到|至)?[：:]?(?:今年|本年|当年|次年|年底|年末|[0-9]{1,2}月[0-9]{1,2}日)`)
)

func compactPeriodText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r == '－':
			return '-'
		case r == ' ' || r == '\t' || r == '\u00a0' || r == '\u3000':
			return -1
		}
		return r
	}, s)
}
func periodDay(year, month, day string) string {
	m, _ := strconv.Atoi(month)
	d, _ := strconv.Atoi(day)
	date := fmt.Sprintf("%s-%02d-%02d", year, m, d)
	if !letterValidDate(date) {
		return ""
	}
	return date
}
func mergePeriod(a, b stampPeriod) (stampPeriod, bool) {
	if a.From != "" && b.From != "" && a.From != b.From || a.Until != "" && b.Until != "" && a.Until != b.Until {
		return stampPeriod{}, false
	}
	if a.From == "" {
		a.From = b.From
	}
	if a.Until == "" {
		a.Until = b.Until
	}
	return a, a.From == "" || a.Until == "" || a.From <= a.Until
}
func stampValidity(text, declared string) (stampPeriod, bool) {
	var p stampPeriod
	text = withoutMailDates(compactPeriodText(text))
	valid := true
	apply := func(d stampPeriod) { var ok bool; p, ok = mergePeriod(p, d); valid = valid && ok }
	// 先移除完整范围，避免把范围中的“至”重复当作另一项截止说明。
	rest := validRange.ReplaceAllStringFunc(text, func(chunk string) string {
		m := validRange.FindStringSubmatch(chunk)
		if m[4] == "" {
			m[4] = m[1]
		}
		if m[5] == "" {
			m[5] = m[2]
		}
		start := periodDay(m[1], m[2], m[3])
		end := periodDay(m[4], m[5], m[6])
		if start == "" || end == "" {
			valid = false
		} else {
			apply(stampPeriod{start, end})
		}
		return "。"
	})
	for _, rx := range []*regexp.Regexp{explicitEnd, endAfter, explicitBegin, beginAfter, oneDay} {
		for _, m := range rx.FindAllStringSubmatch(rest, 5) {
			date := periodDay(m[1], m[2], m[3])
			if date == "" {
				valid = false
				continue
			}
			switch rx {
			case oneDay:
				apply(stampPeriod{date, date})
			case explicitBegin, beginAfter:
				apply(stampPeriod{From: date})
			default:
				apply(stampPeriod{Until: date})
			}
		}
	}
	if p.Until == "" && vagueEnd.MatchString(rest) {
		valid = false
	}
	declared = strings.TrimSpace(declared)
	switch declared {
	case "", "无", "长期", "未知", "无明确期限", "未标明", "未提及", "未指定", "无明确截止日期", "未注明", "未说明", "不详", "长期有效", "null", "无期限", "未明确":
	default:
		if declared != p.Until {
			valid = false
		}
	}
	return p, valid
}
func stampCutoff(text, declared string) (string, bool) {
	p, ok := stampValidity(text, declared)
	return p.Until, ok
}
func (p stampPeriod) ended() bool  { return p.Until != "" && p.Until < letterToday() }
func (p stampPeriod) future() bool { return p.From != "" && p.From > letterToday() }
func (p stampPeriod) label() string {
	if p.From != "" && p.From == p.Until {
		return "仅限 " + p.From
	}
	if p.From != "" && p.Until != "" {
		return p.From + " 至 " + p.Until
	}
	if p.Until != "" {
		return "有效至 " + p.Until
	}
	if p.From != "" {
		return p.From + " 起，未见截止日"
	}
	return "未查到明确期限"
}
