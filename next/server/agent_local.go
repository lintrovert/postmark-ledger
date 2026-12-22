package main

import (
	"regexp"
	"strings"
)

var (
	agentCarrierRE     = regexp.MustCompile(`明信片|信封|戳卡|邮票|卡片|邮简|实寄封`)
	agentKindRE        = regexp.MustCompile(`风景日戳|风景戳|景戳|普通日戳|普通戳|文化日戳|文化戳|纪念日戳|纪念戳|首日戳|临时戳|日戳`)
	agentComboRE       = regexp.MustCompile(`(?:普通|文化|风景)(?:日?戳)?(?:\s*[＋+]\s*(?:普通|文化|风景)(?:日?戳)?)+`)
	agentQuantityRE    = regexp.MustCompile(agentCount)
	agentSepRE         = regexp.MustCompile(`[,，、。；;!\n]+`)
	agentWhoRE         = regexp.MustCompile(`^(?:给|帮|替)?([\p{Han}A-Za-z]{1,8}?)(?:\s*[:：]|\s*(?:要|需|各要|各|寄|带)?\s*[0-9一二两三四五六七八九十百千])`)
	agentPlaceRE       = regexp.MustCompile(`(?:去|寄往|寄到|送到|发到|目的地是|在|找找|查戳|找戳|查一下|查一查|查查|搜一下|查询|想找|帮我找|搜搜|找|查|搜)?\s*([\p{Han}]{2,12}?[市县区])\s*([\p{Han}]{2,18}?)(?:附近|旁边|周边|的风景|文化日戳|文化戳|风景|哪里|哪个|邮政所|邮政支局|邮局)`)
	agentPlaceSuffixRE = regexp.MustCompile(`附近|周围|周边|旁边|哪里|在哪|哪个|哪儿|哪家|哪里能|盖|有没有|可以|能不能|怎么|有没|有风景|求戳|查戳|找戳|的|风景|景戳|文化日戳|文化戳|普通日戳|纪念戳|日戳|邮戳|攻略|[，。？!?,、；;\n]`)
	agentPlacePrefixRE = regexp.MustCompile(`^(?:请问|请|帮我|帮忙|麻烦|查一下|查查|查找|查询|查戳|查|找戳|找一下|找找|找|想找|想盖|我想|想要|去|在|有没有|哪里可以盖|哪里能盖|哪里盖|盖|搜一下|搜索|搜|[:：\s])+`)
)

// 演示和未配置模型时只整理可直接从原句中找到的片段，不猜地标对应的邮局。
func agentLocalPlace(text string) (region, keyword string) {
	text = strings.TrimSpace(text)
	for _, sep := range []string{"目的地是", "寄往", "寄到", "发到", "送到", "去", "查戳", "找戳"} {
		if _, after, ok := strings.Cut(text, sep); ok && !(sep == "去" && (strings.HasPrefix(after, "哪") || strings.HasPrefix(after, "什么"))) {
			text = strings.TrimSpace(after)
			break
		}
	}
	text = agentPlacePrefixRE.ReplaceAllString(text, "")
	for _, city := range []string{"南昌", "北京", "上海", "广州", "深圳", "成都", "武汉", "西安", "杭州", "南京", "天津", "重庆", "长沙", "苏州", "厦门", "青岛", "福州", "济南", "昆明", "合肥", "九江", "景德镇", "赣州", "郑州", "哈尔滨", "沈阳", "大连", "太原", "南宁", "海口", "贵阳", "拉萨", "兰州", "西宁", "银川", "乌鲁木齐", "长春", "石家庄", "呼和浩特"} {
		if _, rest, ok := strings.Cut(text, city); ok && !strings.HasPrefix(rest, "路") {
			region = city
			text = strings.TrimPrefix(strings.TrimSpace(rest), "市")
			break
		}
	}
	if region == "" {
		if match := agentPlaceRE.FindStringSubmatch(subjectPrefix.ReplaceAllString(text, "")); match != nil {
			return match[1], strings.TrimSuffix(match[2], "的")
		}
	}
	keyword = strings.TrimSpace(agentPlaceSuffixRE.Split(text, 2)[0])
	if keyword == "邮局" || keyword == "邮政所" || !agentText(keyword, 32) || agentCarrierRE.MatchString(keyword) || agentQuantityRE.MatchString(keyword) {
		keyword = ""
	}
	return region, keyword
}
func agentLocalDraft(text string, previous *agentDraft, intent string) *agentDraft {
	if intent == "stamp" {
		previous = nil
	}
	d := agentClone(previous)
	text = agentNormalize(text)
	if previous == nil || agentHas(text, "改寄", "改到", "寄往", "寄到", "发到", "去") {
		d.Region, d.Keyword = agentLocalPlace(text)
		d.Nearby = agentHas(text, "附近", "旁边", "周边", "周围")
	}
	if intent == "stamp" {
		return d
	}
	clauses := agentSepRE.Split(text, -1)
	carrier := agentCarrierRE.FindString(text)
	participant := ""
	var single *int
	for i, s := range clauses {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if agentReturnRE.MatchString(s) {
			d.ReturnRequest = strings.Join(clauses[i:], "，")
			d.ReturnRequest = strings.Trim(d.ReturnRequest, "， ")
			if !agentKindRE.MatchString(s) {
				break
			}
		}
		if name := agentCarrierRE.FindString(s); name != "" {
			carrier = name
		}
		if m := agentWhoRE.FindStringSubmatch(s); m != nil && !agentHas(m[1], "帮", "我", "要", "寄", "一共", "共", "合计", "总", "张", "片", "戳", "信封", "请", "麻烦", "这次", "另", "再", "加", "其中") {
			participant = m[1]
		}
		if agentHas(s, "内含", "内附", "内装", "随附", "生成", "共计", "合计", "一共") && agentHas(participant, "内含", "内附", "内装", "随附", "生成", "共计", "合计", "一共") {
			participant = ""
		}
		count := agentQuantityRE.FindStringSubmatch(s)
		var n *int
		if count != nil {
			n = agentNumber(count[1])
			if n != nil && single == nil {
				single = n
			}
		}
		// 明确用加号连接表示同一件加盖，不把一份物品重复计数。
		combo := agentComboRE.MatchString(s)
		if combo {
			s = agentComboRE.ReplaceAllStringFunc(s, func(group string) string {
				parts := strings.Split(strings.ReplaceAll(group, "+", "＋"), "＋")
				for j, part := range parts {
					part = strings.TrimSpace(part)
					if !strings.HasSuffix(part, "戳") {
						part += "日戳"
					}
					parts[j] = part
				}
				return strings.Join(parts, "＋")
			})
		}
		kinds := agentKindRE.FindAllString(s, -1)
		if len(kinds) == 0 {
			if len(d.Items) > 0 && agentHas(s, "生成", "制作", "准备") && agentCarrierRE.MatchString(s) {
				continue
			}
			if participant != "" && n != nil && !agentTotalRE.MatchString(s) {
				d.Items = append(d.Items, agentItem{participant, carrier, "", n})
			}
			continue
		}
		if len(kinds) > 1 && !combo {
			d.Warnings = append(d.Warnings, "一项中出现多种戳，请核对是一件多戳还是多件分盖。")
		}
		d.Items = append(d.Items, agentItem{participant, carrier, strings.Join(kinds, "＋"), n})
	}
	if len(d.Items) == 0 && carrier != "" {
		d.Items = append(d.Items, agentItem{"", carrier, "", single})
	}
	if len(d.Items) == 1 && d.Items[0].Quantity == nil && previous == nil {
		d.Items[0].Quantity = single
	}
	for i := range d.Items {
		if d.Items[i].Participant == "" {
			d.Items[i].Participant = "本人"
		}
	}
	if previous != nil && len(d.Items) > len(previous.Items) && !agentHas(text, "另加", "增加", "追加", "再加") {
		items := d.Items[:len(previous.Items)]
		for _, added := range d.Items[len(previous.Items):] {
			repeated := false
			for _, old := range previous.Items {
				if old.Participant == added.Participant && old.Name == added.Name && agentStampKey(old.StampName) == agentStampKey(added.StampName) && agentAmount(old.Quantity) == agentAmount(added.Quantity) {
					repeated = true
					break
				}
			}
			if repeated {
				d.Warnings = append(d.Warnings, "本次留言与原草稿有重复需求，未自动累加，请核对。")
			} else {
				items = append(items, added)
			}
		}
		d.Items = items
	}
	return d
}
