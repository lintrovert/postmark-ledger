package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type letterPage struct {
	Rows     []letterRecord `json:"rows"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
	Total    int            `json:"total"`
	Pages    int            `json:"pages"`
}

func (t *letterStore) missingSQL() string {
	return " FROM " + t.table("units") + " u JOIN " + t.table("pool_items") + " i ON i.id=u.item_id LEFT JOIN " + t.table("pool_plans") + " p ON p.letter_id=u.letter_id WHERE u.letter_id=l.id AND i.mailing_mode='enclosed' AND (u.origin_status='lost' OR (u.origin_status='pending' AND p.inventory_closed=1))"
}

func (t *letterStore) listSQL() string {
	return "SELECT l.id,l.letter_no,l.revision,l.public_token,l.visitor_message,l.created_at,l.updated_at,l." + strings.ReplaceAll(letterColumns, ",", ",l.") +
		",COALESCE(d.scope,''),COALESCE(d.country,''),n.status,n.last_error,n.language,n.sent_at," +
		"(SELECT COUNT(*) FROM " + t.table("units") + " u WHERE u.letter_id=l.id)," +
		"(SELECT COUNT(*) FROM " + t.table("units") + " u JOIN " + t.table("pool_items") + " i ON i.id=u.item_id WHERE u.letter_id=l.id AND i.mailing_mode='enclosed' AND u.origin_status<>'received')," +
		"(SELECT COUNT(*)" + t.missingSQL() + ") FROM " + t.table("letters") + " l LEFT JOIN " + t.table("destinations") + " d ON d.letter_id=l.id LEFT JOIN " + t.table("notifications") + " n ON n.letter_id=l.id"
}

func (t *letterStore) scanRecord(row interface{ Scan(...any) error }) (letterRecord, error) {
	var r letterRecord
	err := row.Scan(&r.ID, &r.LetterNo, &r.Revision, &r.PublicToken, &r.VisitorMessage, &r.CreatedAt, &r.UpdatedAt,
		&r.RecordKind, &r.InstitutionName, &r.RecipientName, &r.PostalCode, &r.Address, &r.RequestedPostmark, &r.PostcardSubject, &r.TrackingNumber,
		&r.ReturnTrackingNumber, &r.ReturnAddress, &r.NotificationEmail, &r.Notes, &r.MailLanguage, &r.OutboundCarrier, &r.ReturnCarrier,
		&r.PostmarkDate, &r.SentDate, &r.DeliveredDate, &r.ReturnedDate, &r.DestinationScope, &r.DestinationCountry,
		&r.NotificationStatus, &r.NotificationError, &r.NotificationLanguage, &r.NotificationSentAt, &r.UnitCount, &r.UnreceivedCount, &r.MissingCount)
	if !t.c.User.Root {
		r.TenantID = t.c.User.ID
	}
	r.setStatus()
	return r, err
}

// 人读短号仅在当前账号内使用。原始编号和签收令牌分别保留，用于防重和扫码。
func (r letterRecord) shortNo() string {
	prefix := "PM"
	if r.RecordKind == "postcard" {
		prefix = "PC"
	}
	return fmt.Sprintf("%s-%06d", prefix, r.ID)
}

func shortLookup(value string) (string, int64) {
	prefix, digits, ok := strings.Cut(strings.ToUpper(value), "-")
	kind := map[string]string{"PM": "postmark", "PC": "postcard"}[prefix]
	id, err := strconv.ParseInt(digits, 10, 64)
	if !ok || kind == "" || err != nil || id <= 0 || digits != fmt.Sprintf("%06d", id) {
		return "", 0
	}
	return kind, id
}

func letterLike(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}

func searchLetters(c *RequestContext, query, kind, status string, page, size int) (*letterPage, error) {
	if !c.Allow("cards") {
		return nil, apiError(403, "没有查询寄送记录的权限。")
	}
	if page < 1 || page > 1000000 || size < 1 || size > 100 {
		return nil, apiError(422, "分页参数无效。")
	}
	return withLetters(c, false, func(t *letterStore) (*letterPage, error) {
		return t.list(query, kind, status, page, size)
	})
}

func (t *letterStore) list(query, kind, status string, page, size int) (*letterPage, error) {
	if query != "" && (utf8.RuneCountInString(query) > 200 || strings.ContainsRune(query, 0)) {
		return nil, apiError(422, "搜索内容最多 200 字。")
	}
	states := map[string]string{
		"pending":   "l.sent_date IS NULL AND l.returned_date IS NULL AND l.delivered_date IS NULL",
		"sent":      "l.sent_date IS NOT NULL AND l.returned_date IS NULL AND l.delivered_date IS NULL",
		"returned":  "l.returned_date IS NOT NULL",
		"delivered": "l.delivered_date IS NOT NULL AND l.returned_date IS NULL",
		"missing":   "EXISTS(SELECT 1" + t.missingSQL() + ")",
	}
	filters := []string{}
	params := []any{}
	if kind != "" {
		if kind != "postmark" && kind != "postcard" {
			return nil, apiError(422, "记录类型无效。")
		}
		filters = append(filters, "l.record_kind=?")
		params = append(params, kind)
	}
	if status != "" {
		if states[status] == "" {
			return nil, apiError(422, "状态筛选无效。")
		}
		filters = append(filters, states[status])
	}
	if value := strings.TrimSpace(query); value != "" {
		// 用 EXISTS 避免一封信有多位参与人或多个相同戳名时重复计数。
		match := "%" + letterLike(value) + "%"
		expr := []string{}
		for _, field := range []string{"letter_no", "institution_name", "recipient_name", "address", "postal_code", "requested_postmark", "postcard_subject", "tracking_number", "return_tracking_number"} {
			expr = append(expr, "l."+field+" LIKE ? ESCAPE '!'")
		}
		for _, part := range []struct{ table, field string }{{"pool_members", "display_name"}, {"pool_items", "stamp_name"}, {"units", "code"}} {
			expr = append(expr, "EXISTS(SELECT 1 FROM "+t.table(part.table)+" v WHERE v.letter_id=l.id AND v."+part.field+" LIKE ? ESCAPE '!')")
		}
		for range expr {
			params = append(params, match)
		}
		if kind, id := shortLookup(value); id > 0 {
			expr = append(expr, "(l.id=? AND l.record_kind=?)")
			params = append(params, id, kind)
		}
		filters = append(filters, "("+strings.Join(expr, " OR ")+")")
	}
	where := ""
	if len(filters) > 0 {
		where = " WHERE " + strings.Join(filters, " AND ")
	}
	p := &letterPage{Rows: []letterRecord{}, Page: page, PageSize: size, Pages: 1}
	q := t.listSQL() + where + " ORDER BY l.created_at DESC,l.id DESC"
	if size > 0 {
		if err := t.one("SELECT COUNT(*) FROM "+t.table("letters")+" l"+where, params...).Scan(&p.Total); err != nil {
			return nil, err
		}
		p.Pages = max(1, (p.Total+size-1)/size)
		p.Page = min(page, p.Pages)
		q += " LIMIT ? OFFSET ?"
		params = append(params, size, (p.Page-1)*size)
	}
	err := t.each(q, func(rows *sql.Rows) error {
		r, err := t.scanRecord(rows)
		if err != nil {
			return err
		}
		p.Rows = append(p.Rows, r)
		return nil
	}, params...)
	if size == 0 {
		p.Total = len(p.Rows)
	}
	return p, err
}

func getLetters(c *RequestContext) error {
	q := c.R.URL.Query()
	for k, v := range q {
		if strings.Contains(k, "[") || len(v) != 1 {
			return apiError(422, "查询参数无效。")
		}
	}
	if q.Get("view") == "print" || q.Get("view") == "export" {
		return printLetters(c)
	}
	if q.Has("id") || q.Has("token") {
		r, err := withLetters(c, false, func(t *letterStore) (letterRecord, error) {
			var row *sql.Row
			if q.Has("id") {
				id, err := letterID(c, "id")
				if err != nil {
					return letterRecord{}, err
				}
				row = t.one(t.listSQL()+" WHERE l.id=?", id)
			} else {
				token := q.Get("token")
				if !letterTokenPattern.MatchString(token) {
					return letterRecord{}, apiError(422, "总包二维码无效。")
				}
				row = t.one(t.listSQL()+" WHERE l.public_token=?", token)
			}
			r, err := t.scanRecord(row)
			if errors.Is(err, sql.ErrNoRows) {
				return r, apiError(422, "本账号下未找到此记录。")
			}
			return r, err
		})
		if err != nil {
			return err
		}
		return c.JSON(200, r)
	}
	if q.Get("view") == "" && !q.Has("page") && !q.Has("page_size") {
		p, err := withLetters(c, false, func(t *letterStore) (*letterPage, error) {
			return t.list(q.Get("q"), q.Get("kind"), q.Get("status"), 1, 0)
		})
		if err != nil {
			return err
		}
		return c.JSON(200, p.Rows)
	}
	if view := q.Get("view"); view != "" && view != "list" {
		return apiError(422, "列表视图无效。")
	}
	number := func(key string, fallback int) int {
		if !q.Has(key) {
			return fallback
		}
		value := q.Get(key)
		n, err := strconv.Atoi(value)
		if err != nil || strconv.Itoa(n) != value {
			return 0
		}
		return n
	}
	p, err := searchLetters(c, q.Get("q"), q.Get("kind"), q.Get("status"), number("page", 1), number("page_size", 25))
	if err != nil {
		return err
	}
	return c.JSON(200, p)
}
