package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type agentItem struct {
	Participant string `json:"participant"`
	Name        string `json:"name"`
	StampName   string `json:"stamp_name"`
	Quantity    *int   `json:"quantity"`
}
type agentDraft struct {
	StampName     string      `json:"stamp_name,omitempty"`
	Landmark      string      `json:"landmark,omitempty"`
	OfficeArea    string      `json:"office_area,omitempty"`
	StampKind     string      `json:"stamp_kind,omitempty"`
	StampCount    *int        `json:"stamp_count,omitempty"`
	OfficeHint    string      `json:"office_hint,omitempty"`
	Region        string      `json:"region"`
	Keyword       string      `json:"keyword"`
	Nearby        bool        `json:"nearby"`
	ReturnRequest string      `json:"return_request"`
	Total         *int        `json:"total_quantity"`
	Items         []agentItem `json:"items"`
	Warnings      []string    `json:"warnings"`
}

var agentControl = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`)

func agentText(s string, n int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= n && !agentControl.MatchString(s)
}
func agentHas(s string, parts ...string) bool {
	for _, part := range parts {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}
func agentUnique(items []string) []string {
	out := []string{}
	for _, s := range items {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
func (d *agentDraft) valid() bool {
	if d == nil || d.OfficeHint != "" && (!agentText(d.OfficeHint, 64) || !guideOfficeRE.MatchString(d.OfficeHint)) || !agentText(d.Region, 80) || !agentText(d.Keyword, 100) || !agentText(d.StampName, 100) || !agentText(d.StampKind, 24) || !agentText(d.Landmark, 64) || !agentText(d.OfficeArea, 64) || !agentText(d.ReturnRequest, 1000) || len(d.Items) > 50 || len(d.Warnings) > 20 {
		return false
	}
	count := func(n *int) bool { return n == nil || (*n >= 1 && *n <= 1000) }
	if !count(d.Total) || !count(d.StampCount) {
		return false
	}
	d.Region, d.Keyword, d.ReturnRequest = strings.TrimSpace(d.Region), strings.TrimSpace(d.Keyword), strings.TrimSpace(d.ReturnRequest)
	if d.Items == nil {
		d.Items = []agentItem{}
	}
	for i := range d.Items {
		row := &d.Items[i]
		if !agentText(row.Participant, 128) || !agentText(row.Name, 32) || !agentText(row.StampName, 160) || !count(row.Quantity) {
			return false
		}
		row.Participant, row.Name, row.StampName = strings.TrimSpace(row.Participant), strings.TrimSpace(row.Name), strings.TrimSpace(row.StampName)
	}
	for _, s := range d.Warnings {
		if !agentText(s, 300) {
			return false
		}
	}
	d.Warnings = agentUnique(d.Warnings)
	return true
}

func agentNormalize(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			return r - '！' + '!'
		}
		if r == '　' {
			return ' '
		}
		return r
	}, s)
}

const agentCount = `([0-9零一二两三四五六七八九十百千]+)\s*[张枚件封份个]`

var (
	agentSelfRE       = regexp.MustCompile(`^(?:请|麻烦|你好|您好|[，, ])*(?:我要|我想|我自己|本人|给我|为我|我求)`)
	agentMakeRE       = regexp.MustCompile(`(?:生成|准备|制作|做|要|用|寄出|寄)\s*` + agentCount + `\s*(明信片|信封|戳卡|邮票|卡片|邮简)`)
	agentTotalRE      = regexp.MustCompile(`(?:一共|总共|合计|共计|总计|共|总件?数|总量)\s*(?:是|为|改成|改为|要|寄|:)?\s*` + agentCount)
	agentOpeningRE    = regexp.MustCompile(`^(?:请|麻烦|帮我|帮忙|给我|我想|我要|想|能否|可以|这次|\s)*(?:邮寄|寄出|寄|捎|带上)\s*` + agentCount + `\s*(?:明信片|信封|戳卡|邮票|卡片|邮简)`)
	agentOtherItemsRE = regexp.MustCompile(`(?:还有|另|再|加|外加)\s*(?:外|有|寄|带|加)?\s*[0-9一二两三四五六七八九十百千]|(?:另|再)(?:给|帮)|[0-9一二两三四五六七八九十百千]\s*[张枚件封]\s*(?:明信片|信封|戳卡|邮票|卡片|邮简)`)
	agentChineseRE    = regexp.MustCompile(`^(?:([一二两三四五六七八九])百)?(?:([一二两三四五六七八九]?)十([一二三四五六七八九])?|零([一二三四五六七八九]))?$`)
	agentIncrementRE  = regexp.MustCompile(`^(?:请|帮我|麻烦)?\s*([\p{Han}A-Za-z0-9]{0,30}?)\s*(再加|追加|增加|加上|加|再来|减掉|减少|减|改成|改为)\s*` + agentCount + `[吧了。! ]*$`)
	agentReturnRE     = regexp.MustCompile(`寄回|回寄|退回|寄来|回邮|暂存|先留|合寄|合并|一起寄|分开寄|别寄走`)
	agentNegativeRE   = regexp.MustCompile(`(?:先|暂时|暂且|这次|请|千万|暂|还|就)?(?:别|不要|不必|不用|不许|不想|不宜|不准|不需要|不)(?:再|急着|着急|急|直接|马上|先|现在|给我)*(?:(?:跟|和|同|把|将|与|连同)[\p{Han} ]{1,24}?)?(?:合并|合寄|一起|拼寄|单独|分开|寄回来?|寄来|寄出|寄走|退回|回寄|回邮)(?:在一起|一起|给我|再|合并|单独|分开|寄回来?|寄出|寄走|寄来|回寄|回邮|退回|寄|发|了)*(?:[，, ]*(?:等我通知|等我确认|等通知|分别寄回|分开寄回|单独寄回))?`)
	agentSumWarningRE = regexp.MustCompile(`(?:总数|总量|总件数|明细|合计|数量).{0,24}(?:不一致|不符|冲突|矛盾|不匹配|不相等|未更新|有误)`)
)

func agentNumber(word string) *int {
	if n, e := strconv.Atoi(word); e == nil && n > 0 && n <= 1000 {
		return &n
	}
	digits := map[string]int{"一": 1, "二": 2, "两": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9, "一千": 1000}
	if n := digits[word]; n > 0 {
		return &n
	}
	m := agentChineseRE.FindStringSubmatch(word)
	if m == nil || word == "" || (m[4] != "" && m[1] == "") {
		return nil
	}
	tens := digits[m[2]]
	if strings.Contains(word, "十") && tens == 0 {
		tens = 1
	}
	n := digits[m[1]]*100 + tens*10 + digits[m[3]] + digits[m[4]]
	return &n
}

func agentExplicit(text string) *int {
	text = agentNormalize(text)
	if totals := agentTotalRE.FindAllStringSubmatch(text, -1); len(totals) > 0 {
		if len(totals) == 1 && !agentHas(text, "每人共", "每种共", "各共", "不是共", "不要共") {
			return agentNumber(totals[0][1])
		}
		return nil
	}
	if m := agentOpeningRE.FindStringSubmatch(text); m != nil && !agentOtherItemsRE.MatchString(text[len(m[0]):]) {
		return agentNumber(m[1])
	}
	return nil
}

func agentClone(d *agentDraft) *agentDraft {
	if d == nil {
		return &agentDraft{Items: []agentItem{}, Warnings: []string{}}
	}
	copy := *d
	copy.Items = slices.Clone(d.Items)
	copy.Warnings = []string{}
	return &copy
}

func agentStampKey(name string) string {
	return strings.NewReplacer("风景日戳", "景戳", "风景戳", "景戳", "普通日戳", "日戳", "普通戳", "日戳", "文化日戳", "文化戳").Replace(name)
}

// 对可唯一定位的增减指令直接按原草稿运算。多行同名时保持不变。
func agentIncrement(text string, previous *agentDraft) (*agentDraft, bool) {
	m := agentIncrementRE.FindStringSubmatch(agentNormalize(text))
	if m == nil {
		return nil, false
	}
	d := agentClone(previous)
	warn := func(s string) (*agentDraft, bool) { d.Warnings = append(d.Warnings, s); return d, true }
	amount := agentNumber(m[3])
	if amount == nil {
		return warn("请填写 1 至 1000 的确定数量，本次未改动草稿。")
	}
	target := -1
	for i, row := range d.Items {
		key := agentStampKey(m[1])
		// 先匹配戳种，再匹配称呼或载体，避免把“普通日戳”误认为“风景日戳”。
		stamp := agentStampKey(row.StampName)
		if strings.Contains(stamp, "（") && !strings.Contains(stamp, "＋") {
			label := agentStampKey(guideCategory(row.StampName))
			if label != "" && strings.Contains(key, label) && !strings.Contains(key, stamp) {
				stamp = label
			}
		}
		for _, part := range []string{stamp, row.Participant, row.Name} {
			if part != "" {
				key = strings.Replace(key, part, "", 1)
			}
		}
		if strings.Trim(key, "的 ") != "" {
			continue
		}
		if target != -1 {
			return warn("多行符合追加条件，请说明参与人和戳种。本次未改动草稿。")
		}
		target = i
	}
	if target < 0 {
		return warn("没有唯一匹配的物品，请核对参与人、物品和戳种。本次未改动草稿。")
	}
	row := &d.Items[target]
	n := *amount
	if !strings.HasPrefix(m[2], "改") {
		if row.Quantity == nil {
			return warn("原数量未知，请先填写再追加。")
		}
		if strings.HasPrefix(m[2], "减") {
			n = -n
		}
		n += *row.Quantity
	}
	if n < 1 || n > 1000 {
		return warn("调整后数量超出 1 至 1000 件，请手动核对。")
	}
	if row.Quantity != nil && d.Total != nil {
		total := *d.Total + n - *row.Quantity
		if total < 1 || total > 1000 {
			return warn("调整后总件数超出范围，本次未改动草稿。")
		}
		d.Total = &total
	}
	row.Quantity = &n
	return d, true
}

func (d *agentDraft) sum() (int, bool) {
	sum := 0
	for _, row := range d.Items {
		if row.Quantity == nil {
			return sum, false
		}
		sum += *row.Quantity
	}
	return sum, len(d.Items) > 0
}

func agentNegative(text string) string {
	parts := []string{}
	for _, pos := range agentNegativeRE.FindAllStringIndex(text, -1) {
		if pos[0] > 0 && strings.HasSuffix(text[:pos[0]], "分") {
			continue
		}
		parts = append(parts, text[pos[0]:pos[1]])
	}
	return strings.Join(agentUnique(parts), "，")
}

// 区分求戳枚数、实际载体数和随附求戳信。仅在对象明确且只有一行时补全。
func agentSingleRequest(d *agentDraft, text string) {
	if len(d.Items) != 1 {
		return
	}
	row := &d.Items[0]
	s := strings.TrimSpace(agentNormalize(text))
	if agentSelfRE.MatchString(s) && !agentHas(s, "帮他", "朋友", "同事", "帮她", "替他", "替她", "大家", "分别", "合寄人") && (row.Participant == "" || row.Participant == "我") {
		row.Participant = "本人"
	}
	matches := agentMakeRE.FindAllStringSubmatch(s, -1)
	if len(matches) == 1 && !agentHas(s, "每人", "各要", "各寄", "另外", "另加", "再加", "每种", "另寄") {
		m := matches[0]
		if qty := agentNumber(m[1]); qty != nil && (row.Name == "" || row.Name == m[2]) {
			row.Name = m[2]
			if row.Quantity == nil {
				row.Quantity = qty
			}
			if d.Total == nil {
				d.Total = qty
			}
		}
	}
	region, point := agentLocalPlace(s)
	if d.Region == "" && region != "" {
		d.Region = region
	}
	if point != "" && region == d.Region && guidePublicPlace(region, point) && agentHas(s, point+"的风景", point+"风景", point+"的文化", point+"文化") {
		d.Keyword = point
	}
	if d.Keyword != "" && !agentHas(s, "不要", "不用", "取消", "不盖", "别盖") {
		for _, kind := range []string{"风景", "文化"} {
			if agentHas(s, d.Keyword+"的"+kind, d.Keyword+kind) && (row.StampName == kind+"戳" || row.StampName == kind+"日戳" || row.StampName == "" || row.StampName == d.Keyword) {
				row.StampName = d.Keyword + "（" + kind + "日戳）"
			}
		}
	}
	// 不向地图发送未明确要求查询附近的留言。
	if !agentHas(s, "附近", "周围", "周边", "旁边", "最近的邮局") {
		d.Nearby = false
	}
}

var correctedOffice = regexp.MustCompile(`(?:^|[ ，。！,：:])(?:是在|改到|改寄|改成|换成|用|选|寄往|指定|在|是|寄到)?([\p{Han}A-Za-z0-9·]{2,22}?(?:邮政支局|邮政所|邮政局|支局|邮局))(?:盖戳|盖的|盖)?[。!！ ]*$`)

func agentOfficeCorrection(text string, d *agentDraft) string {
	if d == nil || d.Region == "" || agentHas(text, "别", "不要", "不是", "不在", "哪个", "哪家", "附近", "想找", "查查", "改成两", "帮我") || agentQuantityRE.MatchString(text) {
		return ""
	}
	m := correctedOffice.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return ""
	}
	name := strings.TrimPrefix(strings.TrimPrefix(m[1], d.Region), "市")
	name = normalizeOffice(name)
	if !guideOfficeRE.MatchString(name) {
		return ""
	}
	return name
}

func agentReconcile(d *agentDraft, text string, previous *agentDraft) {
	if previous != nil && d.Region == previous.Region && d.Keyword == previous.Keyword && d.OfficeArea == previous.OfficeArea && d.Landmark == previous.Landmark && d.StampKind == previous.StampKind && d.OfficeHint == "" {
		d.OfficeHint = previous.OfficeHint
	}
	if previous == nil {
		agentSingleRequest(d, text)
	}
	if explicit := agentExplicit(text); explicit != nil {
		if d.Total != nil && *d.Total != *explicit {
			d.Warnings = append(d.Warnings, "模型给出的总数与留言不同，已保留原文总数。")
		}
		d.Total = explicit
	} else if previous != nil && !agentHas(text, "总数", "总量", "一共", "合计", "总共") {
		old, oldOK := previous.sum()
		now, nowOK := d.sum()
		if now == old && oldOK == nowOK {
			d.Total = previous.Total
		} else if oldOK && nowOK && agentHas(text, "加", "减", "增", "添", "补", "再来", "多要", "少要", "少寄", "去掉", "删", "取消", "改成", "改为") {
			if previous.Total == nil {
				d.Total = nil
			} else if n := *previous.Total + now - old; n >= 1 && n <= 1000 {
				d.Total = &n
			}
		}
	}
	if negative := agentNegative(text); negative != "" && !strings.Contains(d.ReturnRequest, negative) {
		d.ReturnRequest = negative
		d.Warnings = append(d.Warnings, "已按原文保留否定寄回要求，请核对。")
	} else if previous != nil && !agentReturnRE.MatchString(text) && negative == "" {
		d.ReturnRequest = previous.ReturnRequest
	}
	if sum, ok := d.sum(); ok && d.Total != nil && sum == *d.Total {
		d.Warnings = slices.DeleteFunc(d.Warnings, func(s string) bool {
			return agentSumWarningRE.MatchString(s) && !agentHas(s, "重复", "分配", "缺少", "同名", "寄回", "参与人", "邮局")
		})
	}
	d.Warnings = agentUnique(d.Warnings)
	if len(d.Warnings) > 20 {
		d.Warnings = d.Warnings[:20]
	}
}

func agentAmount(n *int) string {
	if n == nil {
		return "待定"
	}
	return strconv.Itoa(*n)
}
func agentItemText(item agentItem) string {
	return strings.TrimSpace(strings.Join([]string{item.Participant, item.Name, item.StampName, agentAmount(item.Quantity) + " 件"}, " "))
}
func agentDiff(previous, current *agentDraft) []string {
	changes := []string{}
	if previous == nil {
		return changes
	}
	compare := func(label, a, b string) {
		if a != b {
			if a == "" {
				a = "未填"
			}
			if b == "" {
				b = "未填"
			}
			changes = append(changes, label+"由「"+a+"」改为「"+b+"」")
		}
	}
	compare("地区", previous.Region, current.Region)
	compare("所求邮戳", previous.StampName, current.StampName)
	compare("地标", previous.Landmark, current.Landmark)
	compare("网点所在地", previous.OfficeArea, current.OfficeArea)
	compare("戳种", previous.StampKind, current.StampKind)
	if current.Nearby != previous.Nearby {
		changes = append(changes, "已更改是否查找附近网点")
	}
	compare("寄回要求", previous.ReturnRequest, current.ReturnRequest)
	for i := 0; i < max(len(previous.Items), len(current.Items)); i++ {
		a, b := "", ""
		if i < len(previous.Items) {
			a = agentItemText(previous.Items[i])
		}
		if i < len(current.Items) {
			b = agentItemText(current.Items[i])
		}
		compare(fmt.Sprintf("第 %d 行", i+1), a, b)
	}
	compare("总数", agentAmount(previous.Total), agentAmount(current.Total))
	return changes
}

func agentDraftWarnings(d *agentDraft) []string {
	warnings := slices.Clone(d.Warnings)
	add := func(s string) { warnings = append(warnings, s) }
	if d.Region == "" {
		add("未说明地区，请核对省市和区县。")
	}
	if len(d.Items) == 0 {
		add("缺少物品明细，请说明物品、数量和戳种。")
	}
	seen := map[[3]string]int{}
	for i, item := range d.Items {
		missing := []string{}
		if item.Participant == "" {
			missing = append(missing, "参与人")
		}
		if item.Name == "" {
			missing = append(missing, "物品")
		}
		if item.Quantity == nil {
			missing = append(missing, "数量")
		}
		if item.StampName == "" {
			missing = append(missing, "戳种")
		}
		if len(missing) > 0 {
			add(fmt.Sprintf("第 %d 行待补充%s。", i+1, strings.Join(missing, "、")))
		}
		key := [3]string{item.Participant, item.Name, agentStampKey(item.StampName)}
		if first := seen[key]; first != 0 {
			add(fmt.Sprintf("第 %d、%d 行需求可能重复，请勿直接累加。", first, i+1))
		} else {
			seen[key] = i + 1
		}
	}
	if sum, ok := d.sum(); ok {
		if d.Total == nil && len(d.Items) > 1 {
			add(fmt.Sprintf("明细合计 %d 件，留言未明确整单总数，请核对。", sum))
		} else if d.Total != nil && sum != *d.Total {
			add(fmt.Sprintf("数量冲突，留言共 %d 件，明细合计 %d 件。", *d.Total, sum))
		}
		if sum > 1000 {
			add("整单最多 1000 件，请拆单。")
		}
	}
	switch {
	case d.ReturnRequest == "":
	case agentNegative(d.ReturnRequest) != "":
		add("请按原文核对是否暂缓或分开寄回。")
	case agentHas(d.ReturnRequest, "之前", "以前", "上次", "一起", "合并", "合寄", "攒"):
		add("请核对需要一起寄回的物品和收件人，系统不会自动合并旧单。")
	}
	return agentUnique(warnings)
}
