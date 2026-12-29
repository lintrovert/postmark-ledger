package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("POST /api/agent", agentHandle, "cards", "manage_records")
		s.Handle("POST /api/agent/letter", agentPrintLetter, "cards", "manage_records", "print_labels")
		s.Handle("POST /api/agent/map", agentMap, "cards", "manage_records")
		s.Handle("POST /api/agent/guide", agentGuide, "cards", "manage_records")
		s.Handle("POST /api/agent/office-stamps", officeStampsHandler, "cards", "manage_records")
		s.Handle("GET /api/offices", agentOffices, "cards")
		s.Handle("GET /api/agent/settings", agentSettings, "cards", "manage_records")
		s.Handle("POST /api/agent/settings", agentSettings, "cards", "manage_records")
		s.Handle("POST /api/agent/test", agentTest, "cards", "manage_records")
	})
}

type agentInput struct {
	Conversation string      `json:"conversation"`
	Message      string      `json:"message"`
	Previous     *agentDraft `json:"previous"`
	LetterNo     string      `json:"letter_no"`
	Review       *agentDraft `json:"review"`
	Office       *struct {
		Name    string `json:"institution_name"`
		Address string `json:"address"`
	} `json:"office"`
}

type agentAction struct {
	Kind                 string `json:"kind"`
	LetterNo             string `json:"letter_no,omitempty"`
	RequiresConfirmation bool   `json:"requires_confirmation"`
}

type agentLetter struct {
	ID              int64  `json:"id"`
	Revision        int    `json:"revision"`
	LetterNo        string `json:"letter_no"`
	InstitutionName string `json:"institution_name"`
	Status          string `json:"status"`
}

type agentResponse struct {
	Locations    []locationHit      `json:"locations,omitempty"`
	OfficeStamps *officeStampResult `json:"office_stamps,omitempty"`
	Leads        []guideLead        `json:"leads,omitempty"`
	SearchStatus string             `json:"search_status,omitempty"`
	Intent       string             `json:"intent"`
	Reply        string             `json:"reply"`
	Draft        *agentDraft        `json:"draft,omitempty"`
	Warnings     []string           `json:"warnings"`
	Changes      []string           `json:"changes"`
	Candidates   []stampOffice      `json:"candidates"`
	Letters      []agentLetter      `json:"letters"`
	Total        int                `json:"total"`
	Action       *agentAction       `json:"action,omitempty"`
	Guide        *guidePlan         `json:"guide,omitempty"`
	Sources      []guideSource      `json:"sources"`
	Mock         bool               `json:"mock"`
	Mode         string             `json:"mode"`
}

func agentNewResponse() agentResponse {
	return agentResponse{Intent: "unknown", Mode: "local", Warnings: []string{}, Changes: []string{}, Candidates: []stampOffice{}, Letters: []agentLetter{}, Sources: []guideSource{}}
}

var agentNumberRE = regexp.MustCompile(`(?i)\b(?:PM|PC)-[a-z0-9-]{2,29}\b`)
var agentIntentStamp = regexp.MustCompile(`找戳|查戳|找[找一]*.*(?:日戳|风景戳|文化戳|邮戳)|(?:哪[里儿家个]|什么地方|哪个邮局|能盖|可盖|可以盖|有没有|查一?下|攻略|求证|查查|查询|搜一?下).*戳|戳.*(?:哪|有吗|有没有|攻略|查询|邮局|查找|可盖|怎么盖)`)
var agentIntentCreate = regexp.MustCompile(`建单|开单|新建|帮我寄|再加|追加|[零一二两三四五六七八九十百千0-9]+[件枚封张份个]|明信片|信封|戳卡|邮简`)
var agentIntentCheck = regexp.MustCompile(`检查|查一?下|查查|看看|统计|查询|查看|核对|列出|还有几|多少|哪些|状态|漏寄|未寄|没寄|待寄|还没回|没回收|未回收|待回收|逾期|进度|催收|未回信|清单`)
var agentIntentDeny = regexp.MustCompile(`别寄出|不要寄|别回收|取消|不回收|不要回收|暂缓|删除|清空|全部确认|不要邮寄`)

// 明确的操作和查询直接走站内权限，不向模型传单号、记录或工具结果。
func agentLocalIntent(text string, previous *agentDraft, number string) string {
	switch {
	case agentHas(text, "登记回收", "登记核收", "收齐了") && !agentHas(text, "未登记", "没登记", "检查") && !agentIntentDeny.MatchString(text):
		return "receive"
	case agentHas(text, "登记寄出", "登记邮寄") && !agentHas(text, "未登记", "没登记", "检查") && !agentIntentDeny.MatchString(text):
		return "mail"
	case number == "" && agentKindRE.MatchString(text) && !agentIntentCreate.MatchString(text) && !agentHas(text, "记录", "寄出", "回收", "状态", "待寄", "没回", "未回", "修改", "不要", "不要查"):
		return "stamp"
	case agentIntentCheck.MatchString(text) && (number != "" || !agentIntentStamp.MatchString(text)):
		return "check"
	case previous != nil && number == "" && agentReturnRE.MatchString(text) && !agentHas(text, "收到回信", "已寄回"):
		return "create"
	case agentIntentDeny.MatchString(text) && !agentIntentCreate.MatchString(text):
		return "unknown"
	case agentHas(text, "帮我寄出", "帮我邮寄", "帮我寄走") && !agentCarrierRE.MatchString(text) && !agentQuantityRE.MatchString(text):
		return "mail"
	case !agentIntentCreate.MatchString(text) && agentHas(text, "查", "找", "搜") && agentKindRE.MatchString(text):
		return "stamp"
	case agentIntentCreate.MatchString(text) && number == "":
		return "create"
	case agentIntentStamp.MatchString(text):
		return "stamp"
	case agentHas(text, "回收", "核收", "收回", "收到回信", "已寄回", "收到回件", "回来了", "收到了", "回件登记"):
		return "receive"
	case agentHas(text, "寄出", "邮寄", "发出", "寄走", "已寄", "发信"):
		return "mail"
	case number != "":
		return "check"
	case previous != nil && agentHas(text, "改成", "改为", "调整", "换成", "减", "增加", "分别", "暂缓", "先别", "不要", "寄回", "合并", "寄到", "改寄", "追加", "改到", "补充", "加上", "加两"):
		return "create"
	}
	return "unknown"
}

func agentHandle(c *RequestContext) error {
	c.W.Header().Set("Cache-Control", "no-store")
	var in agentInput
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	if in.Conversation != "" && !letterTokenPattern.MatchString(in.Conversation) {
		return apiError(422, "对话编号无效。")
	}
	in.Message = strings.TrimSpace(in.Message)
	out := agentNewResponse()
	if in.Review != nil {
		if in.Message != "" || in.Previous != nil || in.LetterNo != "" || !in.Review.valid() {
			return apiError(422, "请单独提交需要核对的草稿。")
		}
		if o := in.Office; o != nil && (strings.TrimSpace(o.Name) == "" || !agentText(o.Name, 160) || !agentText(o.Address, 2000)) {
			return apiError(422, "请核对网点名称和地址。")
		}
		out.Intent, out.Draft = "create", in.Review
		agentReview(c, &out, in)
		return c.JSON(http.StatusOK, out)
	}
	if in.Office != nil || in.Message == "" || !agentText(in.Message, 4000) || (in.Previous != nil && !in.Previous.valid()) {
		return apiError(422, "请输入 1 至 4000 字留言，并核对上次草稿。")
	}
	if in.LetterNo != "" && (len(in.LetterNo) > 32 || agentNumberRE.FindString(in.LetterNo) != in.LetterNo) {
		return apiError(422, "请核对信件单号。")
	}
	seen := map[string]bool{}
	if in.LetterNo != "" {
		seen[strings.ToUpper(in.LetterNo)] = true
	}
	for _, no := range agentNumberRE.FindAllString(in.Message, -1) {
		seen[strings.ToUpper(no)] = true
	}
	if len(seen) > 1 {
		return apiError(422, "请每次核对一个单号，避免选错信件。")
	}
	for number := range seen {
		in.LetterNo = number
	}
	var history conversationContext
	if in.Conversation != "" && in.LetterNo == "" {
		var err error
		history, err = readConversation(c, in.Conversation)
		if err != nil {
			out.Warnings = append(out.Warnings, "历史对话暂不可用，本次只用当前输入和草稿。")
		}
	}
	if followup := locationFollow(c, in, &history); followup != nil {
		out.Intent, out.OfficeStamps, out.Reply = "office_stamps", followup, followup.summary()
		if err := saveTurn(c, in, out); err != nil {
			out.Warnings = append(out.Warnings, "对话未保存。")
		}
		return c.JSON(http.StatusOK, out)
	}
	follow, recalled := history.prepare(&in)
	out.Intent = agentLocalIntent(in.Message, in.Previous, in.LetterNo)
	if follow.field != "" || recalled {
		out.Intent = in.Previous.lookupIntent()
	}
	if query, hits, ok := locationQuestion(c, in); ok && follow.field == "" && !recalled {
		result := officeStampResult{Query: query, Stamps: []stampOption{}, Status: "local", Locations: hits, Reusable: len(hits) > 0}
		if len(hits) == 0 {
			var err error
			result, err = lookupOfficeStamps(c, query)
			if err != nil {
				return err
			}
		}
		out.Intent, out.OfficeStamps, out.Reply = "office_stamps", &result, result.summary()
		if err := saveTurn(c, in, out); err != nil {
			out.Warnings = append(out.Warnings, "对话未保存。")
		}
		return c.JSON(http.StatusOK, out)
	}
	if follow.field == "office" {
		out.Draft = follow.apply(in.Previous)
	} else if lookup := continueLookup(in); lookup != nil {
		out.Intent = "create"
		out.Draft = lookup
	} else if in.Previous != nil && in.LetterNo == "" && agentHas(in.Message, "小红书", "查网页", "查一下网页", "重新查", "联网查", "查找网页", "再搜索") && !agentQuantityRE.MatchString(in.Message) && !agentKindRE.MatchString(in.Message) {
		out.Intent = in.Previous.lookupIntent()
		out.Draft = agentClone(in.Previous)
	} else if resolved := resolveStampSplit(in.Message, in.Previous); resolved != nil && in.LetterNo == "" {
		out.Intent = "create"
		out.Draft = resolved
	} else if name := agentOfficeCorrection(in.Message, in.Previous); follow.field == "" && in.LetterNo == "" && name != "" {
		out.Intent = "create"
		out.Draft = agentClone(in.Previous)
		out.Draft.OfficeHint = name
		out.Draft.Nearby = false
	} else if out.Intent == "create" && in.Previous != nil {
		if updated, ok := agentIncrement(in.Message, in.Previous); ok {
			out.Draft = updated
		}
	}
	if out.Draft == nil && out.Intent == "stamp" && in.LetterNo == "" && in.Previous == nil {
		out.Draft = localSignalDraft(c, in.Message)
	}
	if out.Draft == nil && in.LetterNo == "" && (out.Intent == "create" || out.Intent == "stamp" || out.Intent == "unknown") {
		cfg, err := agentReadConfig(c)
		if err != nil {
			return err
		}
		if cfg.Enabled && !cfg.Mock {
			if err := agentPrivacy(in.Message, in.Previous); err != nil {
				return err
			}
			if err := agentLimit(c, "model", 20); err != nil {
				return err
			}
			result, err := extractConversation(c.Context(), cfg, in.Message, in.Previous, &history)
			if err != nil {
				if err != errAgentFormat || follow.field == "" {
					return err
				}
				out.Draft = follow.apply(in.Previous)
				out.Warnings = append(out.Warnings, "模型结果无法解析，已按本轮明确补充更新。")
			} else {
				out.Intent, out.Draft, out.Mode = result.Intent, result.Draft, "model"
			}
			if out.Intent == "stamp" && (agentMakeRE.MatchString(in.Message) || enclosedCount.MatchString(in.Message)) {
				out.Intent = "create"
				if out.Draft == nil || len(out.Draft.Items) == 0 {
					out.Draft = agentLocalDraft(in.Message, in.Previous, "create", c)
				}
			}
		} else if out.Intent == "stamp" || out.Intent == "create" {
			out.Draft = agentLocalDraft(in.Message, in.Previous, out.Intent, c)
			out.Mock = cfg.Mock
			if cfg.Mock {
				out.Mode = "mock"
			}

		}
	}
	applyFollow(&out, in, follow, recalled)
	switch out.Intent {
	case "create", "stamp":
		if out.Draft == nil {
			return apiError(422, "未能整理出有效的目的地或物品，请补充留言。")
		}
		agentReconcile(out.Draft, in.Message, in.Previous)
		enrichRequest(c, &out, in)
		normalizeTarget(out.Draft, in)
		if out.Intent == "stamp" {
			out.Draft.Keyword = guideLandmark(out.Draft.Keyword)
		}
		if !out.Draft.valid() {
			return apiError(422, "草稿过长或数量超出范围，请拆分留言后重试。")
		}
		out.Changes = agentDiff(in.Previous, out.Draft)
		agentReview(c, &out, in)
		if out.Intent == "stamp" {
			out.Draft = nil
			out.Changes = []string{}
		}
	case "mail", "receive", "check":
		if err := agentCheck(c, &out, in); err != nil {
			return err
		}
	default:
		out.Reply = "可以帮你整理求戳信、找戳、检查信件，或预览邮寄和回收操作。请说明要处理的事项。"
	}
	if err := saveTurn(c, in, out); err != nil {
		out.Warnings = append(out.Warnings, "本次对话未能保存，当前草稿仍可使用。")
	}
	return c.JSON(http.StatusOK, out)
}

func agentCheck(c *RequestContext, out *agentResponse, in agentInput) error {
	text := in.Message
	if out.Intent == "mail" && !c.Allow("send_parcels") || out.Intent == "receive" && !c.Allow("receive_units") {
		return apiError(403, "此账号没有相应的寄出或回收权限。")
	}
	status, scope := "", "求戳信"
	switch {
	case agentHas(text, "缺件", "丢件", "丢失"):
		status, scope = "missing", "缺件信件"
	case agentHas(text, "还没回", "未寄回", "没寄回", "没收到回信", "未收到回信", "没回信"):
		status, scope = "sent", "已寄未回信件"
	case out.Intent == "mail" || agentHas(text, "待寄", "未寄", "没寄", "漏寄", "尚未寄"):
		status, scope = "pending", "待寄出信件"
	case out.Intent == "receive" || agentHas(text, "待回收", "未回收", "没回收", "未回信", "还没回", "待收", "已寄", "在途", "逾期", "催收"):
		status, scope = "sent", "已寄未回信件"
	case agentHas(text, "已回收", "已收回"):
		status, scope = "returned", "已回收信件"
	}
	query := in.LetterNo
	if query != "" {
		status = ""
		scope = "指定信件"
	} else if city, _ := agentLocalPlace(text, c); city != "" && !agentHas(city, "检查", "查查", "查询", "哪些") {
		query = city
		scope = city + "相关" + scope
	}
	if agentHas(text, "逾期", "催收", "今天", "昨天", "本月", "上周", "最近") {
		out.Warnings = append(out.Warnings, "当前仅按状态筛选，日期和是否逾期请在信件详情中核对。")
	}
	page, err := searchLetters(c, query, "postmark", status, 1, 10)
	if err != nil {
		return err
	}
	out.Total = page.Total
	for _, row := range page.Rows {
		if in.LetterNo != "" && !strings.EqualFold(row.LetterNo, in.LetterNo) && !strings.EqualFold(row.shortNo(), in.LetterNo) {
			continue
		}
		out.Letters = append(out.Letters, agentLetter{row.ID, row.Revision, row.LetterNo, row.InstitutionName, row.Status})
	}
	if in.LetterNo != "" {
		out.Total = len(out.Letters)
	}
	out.Reply = fmt.Sprintf("当前账号的%s共 %d 封。", scope, out.Total)
	if len(out.Letters) == 0 {
		return nil
	}
	if out.Total > len(out.Letters) {
		out.Warnings = append(out.Warnings, "仅展示前 10 封，可输入具体单号核对。")
	}
	if out.Intent == "check" {
		return nil
	}
	target, required := "登记寄出", "pending"
	if out.Intent == "receive" {
		target, required = "登记回收", "sent"
	}
	if agentIntentDeny.MatchString(text) {
		out.Intent = "check"
		out.Warnings = append(out.Warnings, "已暂停操作，请明确要处理的事项。")
		return nil
	}
	out.Reply += "请先核对单号，再到信件详情确认" + target + "。尚未更改任何记录。"
	if out.Total == 1 {
		row := out.Letters[0]
		if row.Status != required && !(required == "sent" && row.Status == "delivered") {
			out.Warnings = append(out.Warnings, "这封信的当前状态不支持"+target+"。")
			out.Intent = "check"
			out.Reply = "已找到指定信件，请核对当前状态。"
			return nil
		}
		out.Action = &agentAction{out.Intent, row.LetterNo, true}
	} else {
		out.Warnings = append(out.Warnings, "存在多个可选记录，请指定一封信。")
	}
	return nil
}
