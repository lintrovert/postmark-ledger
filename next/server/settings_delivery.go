package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("POST /api/mail-test", sendMailTest, "notifications")
		s.Handle("GET /api/letter-mail", letterMail, "cards", "notifications")
		s.Handle("POST /api/letter-mail", letterMail, "cards", "notifications")
	})
}

func sendMailTest(c *RequestContext) error {
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if err := c.DecodeStrict(&input); err != nil {
		return err
	}
	if !input.Confirm {
		return apiError(422, "请先确认向本人已验证邮箱发送测试邮件。")
	}
	if !c.Server.Demo && c.Server.sender == nil {
		return apiCode(503, "MAIL_UNAVAILABLE", "本站尚未配置 SMTP。")
	}
	status, err := c.emailStatus(nil)
	if err != nil {
		return err
	}
	if !status.Verified {
		return apiError(422, "请先完成本人邮箱验证。")
	}
	if c.Server.Demo {
		return c.JSON(200, map[string]any{"simulated": true, "message": "已模拟邮件测试，未连接发件服务器。"})
	}
	key := authDigest("mail-test:" + c.User.install)
	err = c.write(func(tx *sql.Tx) error {
		table := c.Table("admin_login_attempts")
		if _, err := tx.ExecContext(c.Context(), c.Server.insertIgnore()+table+"(client_hash) VALUES(?)", key); err != nil {
			return err
		}
		var until int64
		if err := tx.QueryRowContext(c.Context(), "SELECT blocked_until FROM "+table+" WHERE client_hash=?"+c.Server.lock(), key).Scan(&until); err != nil {
			return err
		}
		now := time.Now().Unix()
		if until > now {
			c.W.Header().Set("Retry-After", strconv.FormatInt(until-now, 10))
			return apiError(429, "请等待一分钟后再测试。")
		}
		_, err := tx.ExecContext(c.Context(), "UPDATE "+table+" SET blocked_until=? WHERE client_hash=?", now+60, key)
		return err
	})
	if err != nil {
		return err
	}
	if err = c.Server.sender(c.Context(), status.Email, siteName()+" · 发信测试", "这是一封手动发送的测试邮件。收到邮件表示发信配置可以正常工作。"); err != nil {
		return apiError(502, "测试邮件提交失败，请检查 SMTP 配置。")
	}
	return c.JSON(200, map[string]any{"simulated": false, "message": "测试邮件已提交，请检查本人邮箱。"})
}

type deliveryNotice struct {
	LetterID  int64  `json:"letter_id"`
	MemberID  int64  `json:"member_id,omitempty"`
	Revision  int    `json:"revision"`
	Email     string `json:"email"`
	Language  string `json:"language"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	Stale     bool   `json:"stale"`
	Enabled   bool   `json:"enabled"`
	Simulated bool   `json:"simulated"`
	Digest    string `json:"preview_digest,omitempty"`
	Message   string `json:"message,omitempty"`
}

func (n deliveryNotice) target(t *letterStore) (string, string, string, int64) {
	if n.MemberID > 0 {
		return t.table("pool_notices"), "member_id", "mail_language", n.MemberID
	}
	return t.table("notifications"), "letter_id", "language", n.LetterID
}

var receiptLabels = map[string][]string{
	"zh": {"已收到", "遗失", "损坏", "补寄", "缺失，待补收"},
	"en": {"Received", "Lost", "Damaged", "Replacement", "Missing, awaiting receipt"},
	"ja": {"受取済み", "紛失", "破損", "再送", "未着・受取待ち"},
	"fr": {"Reçu", "Perdu", "Endommagé", "Réexpédition", "Manquant, en attente"},
	"ru": {"Получено", "Утеряно", "Повреждено", "Повторная отправка", "Отсутствует, ожидается"},
}

func receiptLines(units []letterUnit, lang string) string {
	var lines []string
	indexes := map[string]int{"received": 0, "lost": 1, "damaged": 2, "resend": 3}
	for _, unit := range units {
		i, ok := indexes[unit.OriginStatus]
		if !ok {
			i = 4
		}
		lines = append(lines, unit.Code+" — "+receiptLabels[lang][i])
	}
	return strings.Join(lines, "\n")
}

func (t *letterStore) noticeTemplates(kind string) (map[string]any, error) {
	if !t.c.Server.Demo {
		return t.c.readTemplates(kind, t.tx, t.write)
	}
	// 演示时个人设置与信件分别保存在两个独立的 SQLite 内存库。
	tx, err := t.c.Server.accounts.BeginTx(t.c.Context(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return t.c.readTemplates(kind, tx, false)
}

func (t *letterStore) previewNotice(letterID, memberID int64) (deliveryNotice, error) {
	n := deliveryNotice{LetterID: letterID, MemberID: memberID, Simulated: t.c.Server.Demo, Status: "draft"}
	pool, err := t.load(letterID)
	if err != nil {
		return n, err
	}
	l := pool.Letter
	n.Revision = l.Revision
	vars := map[string]string{"letter_no": l.LetterNo}
	kind := "postcard"
	var units []letterUnit
	if l.RecordKind == "postcard" {
		if memberID != 0 {
			return n, apiError(422, "明信片不使用合寄参与人。")
		}
		n.Email, n.Language = l.NotificationEmail, l.MailLanguage
		vars["institution"], vars["postmark"] = l.InstitutionName, l.RequestedPostmark
		if vars["postmark"] == "" {
			vars["postmark"] = l.PostcardSubject
		}
	} else {
		kind = "pool_return"
		if memberID <= 0 {
			return n, apiError(422, "请先选择合寄参与人。")
		}
		for _, m := range pool.Members {
			if m.ID == memberID {
				n.Email, n.Language = m.Email, m.MailLanguage
				vars["participant"], vars["return_address"] = m.DisplayName, m.ReturnAddress
				break
			}
		}
		for _, u := range pool.Units {
			if u.MemberID != nil && *u.MemberID == memberID && u.MailingMode != "direct" {
				units = append(units, u)
			}
		}
		if len(units) == 0 {
			return n, apiError(422, "此参与人没有需要统一寄回的物品。")
		}
		vars["expected_send_date"], vars["returned_date"] = letterValue(pool.ExpectedSendDate), letterValue(l.ReturnedDate)
	}
	if !bareMailbox(n.Email) {
		return n, apiError(422, "请先为收件人设置有效邮箱。")
	}
	if _, ok := receiptLabels[n.Language]; !ok {
		n.Language = "zh"
	}
	settings, err := t.noticeTemplates(kind)
	if err != nil {
		return n, err
	}
	n.Enabled = settings["enabled"] == true && (n.Simulated || t.c.Server.sender != nil)
	table, key, language, id := n.target(t)
	var to, attempted string
	err = t.one("SELECT email,subject,body,"+language+",status,attempts,COALESCE(attempted_at,'') FROM "+table+" WHERE "+key+"=?"+t.lock(), id).
		Scan(&to, &n.Subject, &n.Body, &n.Language, &n.Status, &n.Attempts, &attempted)
	if err != nil && err != sql.ErrNoRows {
		return n, err
	}
	if err == nil && to != n.Email {
		return n, apiError(409, "收件邮箱与已安排的通知不一致，请先核对。")
	}
	n.Stale = n.Status == "sending" && attempted != "" && attempted < dbTime(time.Now().Add(-5*time.Minute))
	if memberID > 0 && n.Status != "sent" {
		if !pool.Plan.InventoryClosed || vars["returned_date"] == "" {
			return n, apiError(422, "请先登记回收并结束整封核收。")
		}
		if vars["expected_send_date"] < letterToday() || vars["expected_send_date"] < vars["returned_date"] {
			return n, apiError(422, "预计寄回日期不能早于今天及回收日期。")
		}
	}
	if err == sql.ErrNoRows || n.Status == "draft" {
		expand := func(part, lang string) string {
			vars["items"], vars["site_name"] = receiptLines(units, lang), siteNameFor(lang)
			return mailVariable.ReplaceAllStringFunc(settings[part+"_"+lang].(string), func(match string) string { return vars[match[1:len(match)-1]] })
		}
		n.Subject, n.Body = expand("subject", n.Language), expand("body", n.Language)
		if settings["bilingual"] == true {
			other, title := "zh", "中文"
			if n.Language == "zh" {
				other, title = "en", "English"
			}
			n.Body += "\n\n--------------------\n" + title + "\n\n" + expand("body", other)
		}
	}
	if strings.ContainsAny(n.Subject, "\r\n") || utf8.RuneCountInString(n.Subject) > 255 || len(n.Body) > 65535 {
		return n, apiError(422, "展开后的邮件过长或主题包含换行，请调整模板。")
	}
	raw, err := json.Marshal(n)
	if err != nil {
		return n, err
	}
	n.Digest = authDigest(string(raw))
	return n, nil
}

type deliveryInput struct {
	LetterID       int64  `json:"letter_id"`
	MemberID       int64  `json:"member_id"`
	Action         string `json:"action"`
	Confirm        bool   `json:"confirm"`
	ConfirmUnknown bool   `json:"confirm_unknown"`
	Digest         string `json:"preview_digest"`
}

func letterMail(c *RequestContext) error {
	send := c.R.Method == "POST"
	var input deliveryInput
	if send {
		if err := c.DecodeStrict(&input); err != nil {
			return err
		}
		if !input.Confirm || input.Digest == "" || input.Action != "send" && input.Action != "retry" {
			return apiError(422, "请先预览并确认发送通知。")
		}
		if !c.Server.Demo && c.Server.sender == nil {
			return apiCode(503, "MAIL_UNAVAILABLE", "本站尚未配置 SMTP。")
		}
	}
	for key, dest := range map[string]*int64{"id": &input.LetterID, "member_id": &input.MemberID} {
		if str := c.R.URL.Query().Get(key); str != "" {
			value, err := strconv.ParseInt(str, 10, 64)
			if err != nil || value <= 0 || *dest != 0 && *dest != value {
				return apiError(422, "信件或参与人编号无效。")
			}
			*dest = value
		}
	}
	if input.LetterID <= 0 || input.MemberID < 0 {
		return apiError(422, "请选择有效的信件。")
	}
	notice, err := withLetters(c, send, func(t *letterStore) (deliveryNotice, error) {
		n, err := t.previewNotice(input.LetterID, input.MemberID)
		if err != nil || !send {
			return n, err
		}
		if !n.Enabled {
			return n, apiError(422, "请在个人设置中开启邮件通知。")
		}
		if input.Digest != n.Digest {
			return n, apiError(409, "通知内容或状态已变化，请重新预览。")
		}
		if input.Action == "send" {
			if n.Status != "draft" && n.Status != "pending" {
				return n, apiError(409, "该通知已提交，请检查发送状态。")
			}
		} else {
			if n.Status != "failed" && n.Status != "unknown" && !n.Stale {
				return n, apiError(409, "该通知无法重试。")
			}
			if (n.Status == "unknown" || n.Stale) && !input.ConfirmUnknown {
				return n, apiError(409, "上次提交结果不确定，请核实后确认重试。")
			}
		}
		table, key, language, id := n.target(t)
		n.Attempts++
		err = c.upsert(t.tx, table, key, "email,subject,body,"+language+",status,attempts,attempted_at,last_error", id, n.Email, n.Subject, n.Body, n.Language, "sending", n.Attempts, dbTime(time.Now()), "")
		return n, err
	})
	if err != nil {
		return err
	}
	if !send {
		return c.JSON(200, notice)
	}

	// 先提交占用状态再发信。确认提交后，即使浏览器断开连接也要记录本次结果。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Context()), 30*time.Second)
	defer cancel()
	var sent any = dbTime(time.Now())
	notice.Status, notice.Message, notice.Digest = "sent", "通知已提交给发件服务器。", ""
	problem := ""
	if c.Server.Demo {
		notice.Message = "已模拟提交通知，未发送邮件。"
	} else if err = c.Server.sender(ctx, notice.Email, notice.Subject, notice.Body); err != nil {
		notice.Status, sent = "unknown", nil
		problem = "提交结果不确定，请先核对收件情况。"
	}
	final := *c
	final.R = c.R.WithContext(ctx)
	_, err = withLetters(&final, true, func(t *letterStore) (bool, error) {
		table, key, _, id := notice.target(t)
		if err := t.exec("UPDATE "+table+" SET status=?,last_error=?,sent_at=? WHERE "+key+"=? AND status='sending' AND attempts=?", notice.Status, problem, sent, id, notice.Attempts); err != nil {
			return false, err
		}
		if notice.MemberID > 0 {
			pool, err := t.load(notice.LetterID)
			if err != nil {
				return false, err
			}
			if err = t.syncShares(pool); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	if err != nil {
		return apiError(503, "通知状态未能保存，请先核实收件情况。")
	}
	if problem != "" {
		return apiError(502, problem)
	}
	return c.JSON(200, notice)
}
