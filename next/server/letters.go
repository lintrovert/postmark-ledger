package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/letters", getLetters, "cards")
		s.Handle("POST /api/letters", changeLetter, "cards", "manage_records")
		s.Handle("PUT /api/letters", changeLetter, "cards", "manage_records")
		s.Handle("DELETE /api/letters", changeLetter, "cards", "remove_records")
		s.Handle("GET /api/letter-pool", getLetterPool, "cards")
		s.Handle("PUT /api/letter-pool", changeLetterPool, "cards", "manage_records")
		s.Handle("GET /api/letter-receive", receiveLetter, "cards")
		s.Handle("POST /api/letter-receive", receiveLetter, "cards", "receive_units")
		s.Handle("GET /api/unit-receive", receiveUnits, "cards")
		s.Handle("POST /api/unit-receive", receiveUnits, "cards", "receive_units")
	})
}

// 表单只包含可编辑字段。单号、二维码、账号、状态和修订号由服务端决定。
type letterFields struct {
	RecordKind           string  `json:"record_kind"`
	InstitutionName      string  `json:"institution_name"`
	RecipientName        string  `json:"recipient_name"`
	PostalCode           string  `json:"postal_code"`
	Address              string  `json:"address"`
	RequestedPostmark    string  `json:"requested_postmark"`
	PostcardSubject      string  `json:"postcard_subject"`
	TrackingNumber       string  `json:"tracking_number"`
	ReturnTrackingNumber string  `json:"return_tracking_number"`
	ReturnAddress        string  `json:"return_address"`
	NotificationEmail    string  `json:"notification_email"`
	Notes                string  `json:"notes"`
	MailLanguage         string  `json:"mail_language"`
	OutboundCarrier      string  `json:"outbound_carrier"`
	ReturnCarrier        string  `json:"return_carrier"`
	DestinationScope     string  `json:"destination_scope"`
	DestinationCountry   string  `json:"destination_country"`
	PostmarkDate         *string `json:"postmark_date"`
	SentDate             *string `json:"sent_date"`
	DeliveredDate        *string `json:"delivered_date"`
	ReturnedDate         *string `json:"returned_date"`
}

type letterRecord struct {
	letterFields
	ID                   int64   `json:"id"`
	LetterNo             string  `json:"letter_no"`
	Revision             int     `json:"revision"`
	PublicToken          string  `json:"public_token"`
	VisitorMessage       string  `json:"visitor_message"`
	TenantID             string  `json:"tenant_id,omitempty"`
	CreatedAt            string  `json:"created_at"`
	UpdatedAt            string  `json:"updated_at"`
	Status               string  `json:"status"`
	UnitCount            int     `json:"unit_count"`
	UnreceivedCount      int     `json:"unreceived_count"`
	MissingCount         int     `json:"missing_count"`
	NotificationStatus   *string `json:"notification_status"`
	NotificationError    *string `json:"notification_error"`
	NotificationLanguage *string `json:"notification_language"`
	NotificationSentAt   *string `json:"notification_sent_at"`
}

type letterEdit struct {
	MailPlan *mailPlan `json:"mail_plan"`
	letterFields
	Revision  int             `json:"revision"`
	Action    string          `json:"action"`
	AIDraft   json.RawMessage `json:"ai_draft"`
	RequestID string          `json:"request_id"`
}

type letterDraft struct {
	ID            string `json:"id"`
	Confirmed     bool   `json:"confirmed"`
	TotalQuantity int    `json:"total_quantity"`
	letterPoolEdit
}

var (
	letterTokenPattern = regexp.MustCompile("^[0-9a-f]{32}$")
	letterDraftPattern = regexp.MustCompile("^[0-9]{8}[0-9a-f]{20}$")
	letterZone         = time.FixedZone("UTC+8", 8*3600)
)

func letterRandom(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func letterNow() time.Time { return time.Now().In(letterZone) }
func letterToday() string  { return letterNow().Format(time.DateOnly) }

func letterID(c *RequestContext, name string) (int64, error) {
	id, err := strconv.ParseInt(c.R.URL.Query().Get(name), 10, 64)
	if err != nil || id < 1 {
		return 0, apiError(422, "请选择有效的记录。")
	}
	return id, nil
}

func letterValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func letterCopyDate(v *string) *string {
	if v == nil {
		return nil
	}
	copy := *v
	return &copy
}

func letterValidDate(value string) bool {
	_, err := time.Parse(time.DateOnly, value)
	return err == nil && value >= "1900-01-01"
}

func letterText(value *string, limit int, label string, required bool) error {
	if !utf8.ValidString(*value) || utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
		return apiError(422, label+"格式无效或过长。")
	}
	*value = strings.TrimSpace(*value)
	if required && *value == "" {
		return apiError(422, "请填写"+label+"。")
	}
	return nil
}

func letterEmail(value string) bool {
	a, err := mail.ParseAddress(value)
	if err != nil || a.Name != "" || a.Address != value || len(value) > 254 || len(value) != utf8.RuneCountInString(value) {
		return false
	}
	_, domain, ok := strings.Cut(value, "@")
	return ok && strings.Contains(domain, ".")
}

func letterLanguage(value string) bool {
	return slices.Contains([]string{"zh", "en", "ja", "fr", "ru"}, value)
}

func letterCarrier(value string) bool {
	return slices.Contains([]string{"china-post", "sf", "yto", "zto", "ups", "fedex"}, value)
}

func (r *letterRecord) setStatus() {
	switch {
	case r.ReturnedDate != nil:
		r.Status = "returned"
	case r.DeliveredDate != nil:
		r.Status = "delivered"
	case r.SentDate != nil:
		r.Status = "sent"
	default:
		r.Status = "pending"
	}
}

func (f *letterFields) validate(c *RequestContext, old *letterPool) error {
	if f.RecordKind != "postmark" && f.RecordKind != "postcard" {
		return apiError(422, "记录类型无效。")
	}
	if old != nil && old.Letter.RecordKind != f.RecordKind {
		return apiError(422, "已有记录类型不可更改。")
	}
	for _, field := range []struct {
		v     *string
		max   int
		label string
	}{
		{&f.InstitutionName, 160, "邮局或收件人名称"}, {&f.RecipientName, 128, "收件人"},
		{&f.PostalCode, 20, "邮编"}, {&f.Address, 2000, "收件地址"}, {&f.ReturnAddress, 2000, "回邮地址"},
		{&f.RequestedPostmark, 255, "所求邮戳"}, {&f.PostcardSubject, 255, "明信片主题"},
		{&f.TrackingNumber, 128, "寄出单号"}, {&f.ReturnTrackingNumber, 128, "回邮单号"},
		{&f.NotificationEmail, 254, "通知邮箱"}, {&f.Notes, 4000, "备注"}, {&f.DestinationCountry, 100, "国家或地区"},
	} {
		if err := letterText(field.v, field.max, field.label, field.v == &f.InstitutionName); err != nil {
			return err
		}
	}
	today := letterToday()
	for _, date := range []**string{&f.PostmarkDate, &f.SentDate, &f.DeliveredDate, &f.ReturnedDate} {
		if *date == nil || **date == "" {
			*date = nil
			continue
		}
		if !letterValidDate(**date) {
			return apiError(422, "日期无效，请使用 YYYY-MM-DD 格式。")
		}
		if date != &f.PostmarkDate && **date > today {
			return apiError(422, "实际寄送、签收或回收日期不能晚于今天。")
		}
	}
	if f.SentDate != nil && f.Address == "" {
		return apiError(422, "寄出前请填写收件地址。")
	}
	for _, d := range []*string{f.DeliveredDate, f.ReturnedDate} {
		if d != nil && (f.SentDate == nil || *d < *f.SentDate) {
			return apiError(422, "请先登记寄出，签收和回收日期不能早于寄出日期。")
		}
	}
	if !letterLanguage(f.MailLanguage) {
		return apiError(422, "邮件语言无效。")
	}
	if !letterCarrier(f.OutboundCarrier) || !letterCarrier(f.ReturnCarrier) {
		return apiError(422, "请选择有效的物流公司。")
	}
	if f.RecordKind == "postmark" {
		if f.DeliveredDate != nil {
			return apiError(422, "求戳信请登记回收日期。")
		}
		if f.SentDate != nil && f.OutboundCarrier != "china-post" && f.TrackingNumber == "" {
			return apiError(422, "请填写此物流公司的寄出单号。")
		}
		f.NotificationEmail = ""
		switch f.DestinationScope {
		case "domestic":
			f.DestinationCountry = "中国大陆"
		case "international":
		case "existing", "":
			if old == nil {
				return apiError(422, "请确认寄递范围。")
			}
			f.DestinationScope = old.Letter.DestinationScope
			f.DestinationCountry = old.Letter.DestinationCountry
		default:
			return apiError(422, "寄递范围无效。")
		}
	} else {
		f.DestinationScope = ""
		f.DestinationCountry = ""
		if f.ReturnedDate != nil || f.PostmarkDate != nil || f.RequestedPostmark != "" {
			return apiError(422, "明信片不使用求戳或回收字段。")
		}
		if f.NotificationEmail != "" && !letterEmail(f.NotificationEmail) {
			return apiError(422, "通知邮箱格式无效。")
		}
	}

	var before letterFields
	if old != nil {
		before = old.Letter.letterFields
	}
	sentChanged := letterValue(before.SentDate) != letterValue(f.SentDate)
	returnedChanged := letterValue(before.ReturnedDate) != letterValue(f.ReturnedDate)
	deliveredChanged := letterValue(before.DeliveredDate) != letterValue(f.DeliveredDate)
	if sentChanged && !c.Allow("send_parcels") || (returnedChanged || deliveredChanged) && !c.Allow("receive_units") {
		return apiError(403, "没有登记此日期的权限。")
	}
	if old != nil && len(old.Units) > 0 {
		if returnedChanged {
			return apiError(409, "请通过逐件核收或结束整封核收登记回收。")
		}
		if sentChanged && (before.ReturnedDate != nil || old.hasReceipt()) {
			return apiError(409, "已经开始核收，原寄出日期不可更改。")
		}
	}
	return nil
}

func (m *letterEdit) draft() (*letterDraft, error) {
	var d letterDraft
	if err := json.Unmarshal(m.AIDraft, &d); err != nil || !d.Confirmed {
		return nil, apiError(422, "请先核对并确认助手草稿。")
	}
	if !letterDraftPattern.MatchString(d.ID) {
		return nil, apiError(422, "草稿编号无效。")
	}
	if m.RecordKind != "postmark" || m.SentDate != nil {
		return nil, apiError(422, "助手仅建立待寄出的求戳信，请建单后再登记寄出。")
	}
	if m.Address == "" || m.RequestedPostmark == "" {
		return nil, apiError(422, "请核实收件地址和所求邮戳。")
	}
	if len(d.Items) < 1 || len(d.Items) > 50 {
		return nil, apiError(422, "请填写 1 至 50 行明细。")
	}
	total := 0
	for _, item := range d.Items {
		if strings.TrimSpace(item.StampName) == "" || item.Quantity < 1 || item.Quantity > 1000 {
			return nil, apiError(422, "请核对明细戳名和数量。")
		}
		total += item.Quantity
	}
	if total != d.TotalQuantity || total > 1000 {
		return nil, apiError(422, "明细合计与确认的总数不符，或超过 1000 件。")
	}
	// 草稿只传入核对过的明细和类型，不能开启公开联系方式或设置寄出状态。
	stampType := d.Plan.StampType
	if stampType == "" {
		stampType = "求戳"
	}
	d.Plan = letterPlan{StampType: stampType}
	return &d, nil
}

func changeLetter(c *RequestContext) error {
	create := c.R.Method == "POST"
	var id int64
	var err error
	if !create {
		if id, err = letterID(c, "id"); err != nil {
			return err
		}
	}
	var raw json.RawMessage
	if err = c.Decode(&raw); err != nil {
		return err
	}
	var extra struct {
		Plan *mailPlan `json:"mail_plan"`
	}
	if json.Unmarshal(raw, &extra) != nil {
		return apiError(422, "交寄计划格式无效。")
	}
	if !create && extra.Plan != nil {
		return apiError(422, "请通过交寄计划入口修改。")
	}
	if !c.Server.Demo && (extra.Plan != nil || c.R.Method == "DELETE") {
		if err = c.Server.ensureJournal(c.Context()); err != nil {
			return err
		}
	}
	result, err := withLetters(c, true, func(t *letterStore) (any, error) {
		var old *letterPool
		m := letterEdit{letterFields: letterFields{RecordKind: "postmark", DestinationScope: "domestic", MailLanguage: "zh", OutboundCarrier: "china-post", ReturnCarrier: "china-post"}}
		if !create {
			var err error
			old, err = t.load(id)
			if err != nil {
				return nil, err
			}
			m.letterFields = old.Letter.letterFields
			// 解码补丁时不能复用原记录的日期指针，否则会覆盖权限检查的比较基准。
			m.SentDate = letterCopyDate(old.Letter.SentDate)
			m.ReturnedDate = letterCopyDate(old.Letter.ReturnedDate)
			m.DeliveredDate = letterCopyDate(old.Letter.DeliveredDate)
			m.PostmarkDate = letterCopyDate(old.Letter.PostmarkDate)
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, apiError(422, "请检查表单字段和日期。")
		}
		if !create && len(m.AIDraft) > 0 {
			return nil, apiError(422, "助手草稿仅用于新增求戳信。")
		}
		if !create && m.Revision != old.Letter.Revision {
			return nil, letterConflict()
		}
		if c.R.Method == "DELETE" {
			if err := t.remove(old); err != nil {
				return nil, err
			}
			if err = t.exec("DELETE FROM postmark_journal WHERE owner=? AND install_version=? AND kind IN ('mail_plan','fees','outcome') AND item_key=?", c.User.ID, c.User.install, old.Letter.LetterNo); err != nil {
				return nil, err
			}
			return map[string]bool{"deleted": true}, nil
		}
		if m.Action != "" {
			if create || m.Action != "send" {
				return nil, apiError(422, "操作无效。")
			}
			if old.Letter.SentDate != nil {
				return nil, apiError(409, "此信件已经寄出，请刷新后核对。")
			}
			if m.SentDate == nil || *m.SentDate == "" {
				return nil, apiError(422, "请填写寄出日期。")
			}
			// 首页快捷寄出仅修改寄出日期、物流公司和运单，保留原始地址等资料。
			f := old.Letter.letterFields
			f.SentDate, f.OutboundCarrier, f.TrackingNumber = m.SentDate, m.OutboundCarrier, m.TrackingNumber
			m.letterFields = f
		}
		if create && m.RecordKind == "postmark" && m.DestinationScope == "domestic" && m.RecipientName == "" {
			m.RecipientName = "工作人员"
		}
		if err := m.validate(c, old); err != nil {
			return nil, err
		}
		if !create {
			if err := t.edit(old, m.letterFields); err != nil {
				return nil, err
			}
			return old.Letter, nil
		}
		var draft *letterDraft
		if len(m.AIDraft) > 0 {
			draft, err = m.draft()
			if err != nil {
				return nil, err
			}
			m.RequestID = draft.ID
		}
		if m.RequestID != "" && !letterDraftPattern.MatchString(m.RequestID) {
			return nil, apiError(422, "建单请求编号无效。")
		}
		p, err := t.create(m.letterFields, m.RequestID)
		if err != nil {
			return nil, err
		}
		if draft != nil {
			if err := t.writePool(p, draft.letterPoolEdit); err != nil {
				return nil, err
			}
		}
		if m.MailPlan != nil {
			if err = t.savePlan(p, m.MailPlan, 0); err != nil {
				return nil, err
			}
		}
		return p.Letter, nil
	})
	if err != nil {
		return err
	}
	if create {
		return c.JSON(201, result)
	}
	return c.JSON(200, result)
}

func letterConflict() error {
	return apiError(409, "记录已在其他页面修改，请刷新后核对。")
}
