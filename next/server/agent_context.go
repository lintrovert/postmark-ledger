package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// 历史记录以账号、安装版本和会话三者定位。对外只提供查戳、建单所需的内容，不传信件、地址或网页正文。
type conversationContext struct {
	place         *officeStampQuery
	messages      []agentMessage
	notes         []json.RawMessage
	bytes         int
	topics        []*agentDraft
	latest        *agentDraft
	legacyKeyword string
	compact       bool
}

const historyTextBudget = 48 * 1024

func previousTurn(a agentResponse) *agentDraft {
	if a.Draft != nil && a.Intent == "create" {
		return agentClone(a.Draft)
	}
	g := a.Guide
	if a.Intent != "stamp" || g == nil {
		return nil
	}
	mark := g.StampName
	if mark == "" && g.Landmark == "" {
		mark = g.Keyword
	}
	label := g.StampKind
	if mark != "" {
		label = mark + "（" + g.StampKind + "）"
	}
	return &agentDraft{Region: g.Region, Keyword: g.Keyword, StampName: mark, StampKind: g.StampKind, Landmark: g.Landmark, OfficeArea: g.OfficeArea, OfficeHint: g.OfficeName, Items: []agentItem{{Participant: "本人", StampName: label}}, Warnings: []string{}}
}

func (h *conversationContext) add(turn conversationTurn) {
	a := turn.Answer
	h.place = nil
	if p := a.OfficeStamps; p != nil && p.Office == nil && len(p.Locations) > 0 {
		q := p.Query
		h.place = &q
	} else if a.Intent == "stamp" && len(a.Locations) == 1 && len(a.Candidates) == 0 {
		p := a.Locations[0]
		h.place = &officeStampQuery{Region: p.Region, Office: p.LocationName, LocalOnly: true}
	}
	d := previousTurn(a)
	if d != nil {
		h.legacyKeyword = ""
		// 旧版会把“这枚戳在某地”保存为新主题。恢复时只修正当前上下文，不改写原记录。
		if h.latest != nil && (a.Guide == nil || a.Guide.StampName == "" && a.Guide.OfficeArea == "" && a.Guide.Landmark == "") && (a.Draft == nil || a.Draft.StampName == "" && a.Draft.OfficeArea == "" && a.Draft.Landmark == "" && a.Draft.StampKind == "") {
			if f := parseFollow(turn.Message); f.field == "area" && d.Keyword == f.value && d.Region == h.latest.Region {
				h.legacyKeyword = d.Keyword
				d = f.apply(h.latest)
				a.Intent = d.lookupIntent()
			}
		}
		h.latest = d
		if d.Keyword != "" || d.StampName != "" || d.Landmark != "" {
			if n := len(h.topics); n > 0 && sameTopic(h.topics[n-1], d) {
				h.topics[n-1] = d
			} else {
				h.topics = append(h.topics, d)
			}
		}
	}
	// 不将旧单、物流、收件资料、联系人及系统核对提醒发送给模型。
	if a.Intent != "create" && a.Intent != "stamp" && a.Intent != "office_stamps" && a.Intent != "unknown" {
		return
	}
	safe := map[string]any{}
	prior := agentIntent{Intent: "unknown"}
	msg := turn.Message
	if a.Intent == "unknown" {
		if !agentHas(msg, "邮局", "网点", "明信片", "求戳", "邮戳", "戳", "地标", "上一", "那枚", "这枚", "查找", "合寄", "寄回") || agentPrivacy(msg, nil) != nil || historySensitive.MatchString(msg) {
			return
		}
	} else if a.Intent == "office_stamps" {
		if a.OfficeStamps == nil || a.OfficeStamps.Office == nil || a.OfficeStamps.Office.Edited {
			return
		}
		o := a.OfficeStamps.Office
		if !officeText.MatchString(o.Name) || guideSensitiveRE.MatchString(o.Name) || agentPrivateRE.MatchString(o.Name) {
			return
		}
		safe["office"] = o.Name
		var marks []string
		for _, s := range a.OfficeStamps.Stamps {
			if !s.Review && !s.Upcoming && !s.Expired && agentText(s.Name, 80) && !agentPrivateRE.MatchString(s.Name) {
				marks = append(marks, s.Name+"（"+s.Kind+"）")
			}
		}
		safe["stamps"] = marks
		msg = o.Name + "有哪些邮戳"
	} else {
		if d == nil || !d.valid() {
			return
		}
		clean := agentClone(d)
		clean.OfficeHint = ""
		for i, row := range clean.Items {
			if row.Participant != "" && row.Participant != "本人" && row.Participant != "我" {
				msg = strings.ReplaceAll(msg, row.Participant, "合寄人")
				clean.Items[i].Participant = "合寄人"
			}
		}
		if agentPrivacy("", clean) != nil {
			return
		}
		if historySensitive.MatchString(clean.ReturnRequest) {
			clean.ReturnRequest = ""
		}
		prior.Intent = a.Intent
		prior.Draft = clean
		if a.Reply != "" && agentText(a.Reply, 200) && agentPrivacy(a.Reply, nil) == nil && !historySensitive.MatchString(a.Reply) {
			safe["reply"] = a.Reply
		}
		var offices []string
		for _, o := range a.Candidates {
			if o.Citation > 0 && !o.Edited && officeText.MatchString(o.Name) && !guideSensitiveRE.MatchString(o.Name) && !agentPrivateRE.MatchString(o.Name) {
				offices = append(offices, o.Name)
			}
			if len(offices) == 5 {
				break
			}
		}
		if len(offices) > 0 {
			safe["offices"] = offices
		}
	}
	if agentPrivacy(msg, nil) != nil || historySensitive.MatchString(msg) || !agentText(msg, 4000) {
		msg = "沿用已提取的公开信息"
	}
	// 之前的每轮回复沿用抽取结构，避免模型模仿界面的额外字段。
	notes, _ := json.Marshal(safe)
	assistant, _ := json.Marshal(prior)
	if agentPrivateRE.Match(notes) || agentPrivateRE.Match(assistant) {
		return
	}
	request, _ := json.Marshal(map[string]string{"message": msg})
	h.notes = append(h.notes, notes)
	h.messages = append(h.messages, agentMessage{"user", string(request)}, agentMessage{"assistant", string(assistant)})
	h.bytes += len(request) + len(assistant) + len(notes)
	for h.bytes > historyTextBudget && len(h.messages) > 2 {
		h.bytes -= len(h.messages[0].Content) + len(h.messages[1].Content) + len(h.notes[0])
		h.notes[0] = nil
		h.notes = h.notes[1:]
		h.messages[0], h.messages[1] = agentMessage{}, agentMessage{}
		h.messages = h.messages[2:]
		h.compact = true
	}
}

var historySensitive = regexp.MustCompile(`(?:地址|邮编|姓名|收件|私宅|个人资料|联系人|电话|手机|微信|邮箱|单号|密码|账号|小区|身份证|[0-9零一二三四五六七八九十]+(?:室|号楼|号院|栋|单元|弄|号))`)

func readConversation(c *RequestContext, room string) (conversationContext, error) {
	var h conversationContext
	if room == "" || c.User.Demo || c.User.ID == "" {
		return h, nil
	}
	db, key, err := historyStore(c)
	if err != nil {
		return h, err
	}
	rows, err := db.QueryContext(c.Context(), "SELECT payload FROM "+chatTable+" WHERE owner=? AND install_version=? AND conversation=? ORDER BY id", c.User.ID, c.User.install, room)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	scope := historyScope(c, room)
	for rows.Next() {
		var blob []byte
		if err = rows.Scan(&blob); err != nil {
			return conversationContext{}, err
		}
		raw, e := key.Open(nil, nil, blob, scope)
		if e != nil {
			return conversationContext{}, e
		}
		var t conversationTurn
		if err = json.Unmarshal(raw, &t); err != nil {
			return conversationContext{}, err
		}
		h.add(t)
	}
	if err = rows.Err(); err != nil {
		return conversationContext{}, err
	}
	return h, nil
}

func sameTopic(a, b *agentDraft) bool {
	return strings.TrimSuffix(a.Region, "市") == strings.TrimSuffix(b.Region, "市") && guideLandmark(a.Keyword) == guideLandmark(b.Keyword)
}

func (h *conversationContext) topicIndex() []string {
	if !h.compact {
		return nil
	}
	// 长会话保留近期逐轮内容和早期目标索引。指定轮次的完整草稿由服务端单独找回。
	var index []string
	remaining := 12 * 1024
	for i, d := range h.topics {
		if !guidePublicPlace(d.Region, d.Keyword) {
			continue
		}
		line := fmt.Sprintf("第%d个 %s", i+1, strings.Join(agentUnique([]string{d.Region, d.OfficeArea, d.Landmark, d.Keyword, d.StampKind}), " "))
		if agentPrivateRE.MatchString(line) || guideSensitiveRE.MatchString(line) {
			continue
		}
		if remaining < len(line) {
			break
		}
		index = append(index, line)
		remaining -= len(line)
	}
	return index
}

var priorSubject = regexp.MustCompile(`^(?:请|再|还是|继续|回到|换回|切回|说回|查查|找|看|我要|我说的是|刚才的?|之前的?|前面的?|[ ，,])*(第一|第二|第三|第四|第五|第六|第七|第八|第九|第十|第[0-9]{1,4}|最初|最早|上一个城市|上一个提到的|上一个|上一枚|上一款)(?:个|枚|款|种|次|座|站)?(?:的)?(?:邮戳|戳|城市|目标|那个|那枚|那款)?(.*)$`)

func (h *conversationContext) reference(message string) *agentDraft {
	m := priorSubject.FindStringSubmatch(strings.TrimSpace(agentNormalize(message)))
	if m == nil || len(h.topics) == 0 || agentHas(m[2], "回收", "寄出", "单号", "信件", "编号") || strings.HasPrefix(m[2], "张") || strings.HasPrefix(m[2], "封") {
		return nil
	}
	idx := 0
	if strings.HasPrefix(m[1], "上") {
		idx = len(h.topics) - 2
	} else if strings.HasPrefix(m[1], "第") {
		n := strings.TrimPrefix(m[1], "第")
		if i, e := strconv.Atoi(n); e == nil {
			idx = i - 1
		} else {
			idx = slices.Index([]string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}, n)
		}
	}
	if idx < 0 || idx >= len(h.topics) {
		return nil
	}
	return agentClone(h.topics[idx])
}
