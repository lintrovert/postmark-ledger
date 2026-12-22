package main

import (
	"database/sql"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var mailDefaults = map[string]map[string]string{
	"pool_return": {
		"subject_zh": "合寄求戳信已回收 - {letter_no}",
		"body_zh":    "{participant}，您好：\n\n您参加的求戳信 {letter_no} 已于 {returned_date} 回收。\n为您分配的明细：\n{items}\n\n预计于 {expected_send_date} 寄回（这是预计安排，尚未代表实际寄出）。\n您的回信地址：\n{return_address}\n\n如需核对地址或明细，请直接回复邮件。\n\n{site_name}\n\n这是一封系统自动发送邮件，如有疑问请联系网站管理员。",
		"subject_en": "Shared postmark request returned - {letter_no}",
		"body_en":    "Hello {participant},\n\nYour shared postmark request {letter_no} was returned on {returned_date}.\nYour items:\n{items}\n\nExpected onward mailing date: {expected_send_date}. This is an estimate, not confirmation of dispatch.\nYour return address:\n{return_address}\n\nPlease reply to check your address or items.\n\n{site_name}\n\nThis is an automated email. For questions, please contact the site administrator.",
		"subject_ja": "共同で依頼した郵頼の返送品が届きました：{letter_no}",
		"body_ja":    "{participant} 様\n\nご参加の郵頼 {letter_no} の返送品が {returned_date} に届きました。\nお申し込みの品と確認結果：\n{items}\n\nお届け先への発送予定日：{expected_send_date}（発送前の見込みです）\nお届け先：\n{return_address}\n\n住所や内訳については、このメールにご返信ください。\n\n{site_name}\n\nこのメールは自動送信されています。ご不明な点はサイト管理者までお問い合わせください。",
		"subject_fr": "Retour de la demande groupée d’oblitération · {letter_no}",
		"body_fr":    "Bonjour {participant},\n\nNous avons reçu le retour de la demande groupée d’oblitération {letter_no} le {returned_date}.\nVoici le détail de vos pièces et leur état à réception :\n{items}\n\nNous prévoyons de vous les expédier le {expected_send_date}. Cette date reste indicative.\nVotre adresse de retour :\n{return_address}\n\nPour vérifier votre adresse ou le détail des pièces, répondez à ce message.\n\n{site_name}\n\nCe message est envoyé automatiquement. Pour toute question, contactez l’administration du site.",
		"subject_ru": "Получен ответ на коллективную заявку на гашение · {letter_no}",
		"body_ru":    "Здравствуйте, {participant}!\n\n{returned_date} мы получили ответ на коллективную заявку на гашение {letter_no}.\nВаши экземпляры и результаты проверки:\n{items}\n\nПланируем отправить их вам {expected_send_date}. Дата предварительная.\nАдрес для отправки:\n{return_address}\n\nЧтобы уточнить адрес или состав отправления, ответьте на это письмо.\n\n{site_name}\n\nЭто автоматическое письмо. Если у вас есть вопросы, обратитесь к администратору сайта.",
	},
	"postcard": {
		"subject_zh": "明信片寄送安排 - {letter_no}",
		"body_zh":    "{institution}，您好：\n\n明信片 {letter_no} 已安排寄送。主题：{postmark}。\n本邮件仅为寄送安排通知，不代表已经寄出或送达。\n收到实物后，可扫描明信片上的二维码确认签收并选填留言，签收后显示回邮地址。\n\n{site_name}\n\n这是一封系统自动发送邮件，如有疑问请联系网站管理员。",
		"subject_en": "Postcard mailing plan - {letter_no}",
		"body_en":    "Hello {institution},\n\nPostcard {letter_no} is being prepared for mailing. Subject: {postmark}.\nThis is a mailing plan, not confirmation of dispatch or delivery.\nAfter receiving the postcard, you may scan its QR code to confirm receipt and optionally leave a message. The return address is shown after confirmation.\n\n{site_name}\n\nThis is an automated email. For questions, please contact the site administrator.",
		"subject_ja": "絵はがきの発送予定：{letter_no}",
		"body_ja":    "{institution} 様\n\n絵はがき {letter_no} の発送を準備しています。テーマは「{postmark}」です。発送と配達はまだ確認されていません。\n\nお手元に届きましたら、はがきの QR コードから受け取りを登録できます。メッセージの記入は任意です。登録後に返信先の住所が表示されます。\n\n{site_name}\n\nこのメールは自動送信されています。ご不明な点はサイト管理者までお問い合わせください。",
		"subject_fr": "Préparation de votre carte postale · {letter_no}",
		"body_fr":    "Bonjour {institution},\n\nVotre carte postale {letter_no}, sur le thème « {postmark} », est en préparation. Son expédition et sa livraison restent à confirmer.\n\nÀ réception, vous pourrez scanner le code QR de la carte pour en confirmer la réception et laisser un message si vous le souhaitez. L’adresse de retour s’affichera après confirmation.\n\n{site_name}\n\nCe message est envoyé automatiquement. Pour toute question, contactez l’administration du site.",
		"subject_ru": "Открытка готовится к отправке · {letter_no}",
		"body_ru":    "Здравствуйте, {institution}!\n\nМы готовим к отправке открытку {letter_no} на тему «{postmark}». Отправка и доставка пока не подтверждены.\n\nКогда открытка придёт, вы сможете отсканировать её QR-код, подтвердить получение и при желании оставить сообщение. После подтверждения появится обратный адрес.\n\n{site_name}\n\nЭто автоматическое письмо. Если у вас есть вопросы, обратитесь к администратору сайта.",
	},
}

var mailVariable = regexp.MustCompile(`\{([^{}]+)\}`)

func (c *RequestContext) readTemplates(kind string, tx *sql.Tx, lock bool) (map[string]any, error) {
	settings := map[string]any{"enabled": false, "bilingual": false}
	for key, val := range mailDefaults[kind] {
		settings[key] = val
	}
	ctx := c.Context()
	table := c.Table("postmark_mail_templates")
	suffix := ""
	if lock {
		suffix = c.Server.lock()
	}
	var enabled, bilingual bool
	err := tx.QueryRowContext(ctx, "SELECT mail_enabled,bilingual FROM "+c.Table("postmark_settings")+" WHERE id=1"+suffix).Scan(&enabled, &bilingual)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	settings["enabled"], settings["bilingual"] = enabled, bilingual
	rows, err := tx.QueryContext(ctx, "SELECT language,subject,body FROM "+table+" WHERE record_kind=?"+suffix, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var lang, subject, body string
		if err = rows.Scan(&lang, &subject, &body); err != nil {
			return nil, err
		}
		if _, ok := settings["body_"+lang]; ok {
			settings["subject_"+lang], settings["body_"+lang] = subject, body
		}
	}
	return settings, rows.Err()
}

func mailSettings(c *RequestContext) error {
	kind := c.R.URL.Query().Get("kind")
	if kind == "" {
		kind = "postcard"
	}
	if mailDefaults[kind] == nil {
		return apiError(422, "邮件模板类型无效。")
	}
	var settings map[string]any
	table := c.Table("postmark_mail_templates")
	err := c.write(func(tx *sql.Tx) error {
		var err error
		settings, err = c.readTemplates(kind, tx, c.R.Method == "PUT")
		if err != nil {
			return err
		}
		if c.R.Method == "GET" {
			return nil
		}
		var input map[string]any
		if err := c.Decode(&input); err != nil {
			return err
		}
		if len(input) == 0 {
			return apiError(422, "未提交邮件模板设置。")
		}
		variables := []string{"institution", "letter_no", "postmark", "site_name"}
		if kind == "pool_return" {
			variables = []string{"participant", "letter_no", "items", "returned_date", "expected_send_date", "return_address", "site_name"}
		}
		changed := map[string]bool{}
		for key, value := range input {
			if _, ok := settings[key]; !ok {
				return apiError(422, "包含未知的邮件设置。")
			}
			if key == "enabled" || key == "bilingual" {
				if _, ok := value.(bool); !ok {
					return apiError(422, "开关格式无效。")
				}
			} else {
				text, ok := value.(string)
				field, lang, _ := strings.Cut(key, "_")
				limit := 16000
				if field == "subject" {
					limit = 200
					if strings.ContainsAny(text, "\r\n") {
						return apiError(422, "邮件主题不能换行。")
					}
				}
				if !ok || strings.TrimSpace(text) == "" || strings.ContainsRune(text, 0) || utf8.RuneCountInString(text) > limit {
					return apiError(422, "主题或正文无效。")
				}
				for _, match := range mailVariable.FindAllStringSubmatch(text, -1) {
					if !slices.Contains(variables, match[1]) {
						return apiError(422, "模板中含有不支持的变量。")
					}
				}
				changed[lang] = true
			}
			settings[key] = value
		}
		if err = c.upsert(tx, c.Table("postmark_settings"), "id", "mail_enabled,bilingual", 1, settings["enabled"], settings["bilingual"]); err != nil {
			return err
		}
		for lang := range changed {
			if err = c.upsert(tx, table, "record_kind,language", "subject,body", kind, lang, settings["subject_"+lang], settings["body_"+lang]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"kind": kind, "settings": settings, "defaults": mailDefaults[kind], "mail_ready": c.Server.sender != nil && !c.Server.Demo, "simulated": c.Server.Demo, "from_address": ""})
}
