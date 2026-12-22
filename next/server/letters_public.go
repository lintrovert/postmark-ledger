package main

import (
	"database/sql"
	"net"
	"regexp"
	"time"
)

func init() {
	registerModule(func(s *Server) {
		for _, method := range []string{"GET", "POST"} {
			s.Public(method+" /api/letter-public", publicPostcard)
			s.Public(method+" /api/postmark-public", publicPostmark)
		}
		s.Public("GET /api/return-public", publicReturn)
	})
}

var letterCodeDate = regexp.MustCompile("^[0-9]{8}-")

// 公开二维码只读取指定来源，不借用浏览器中另一账号的会话。
func publicLetterContext(c *RequestContext, scope string) (string, error) {
	q := c.R.URL.Query()
	token := q.Get("token")
	if !letterTokenPattern.MatchString(token) || len(q["token"]) != 1 || len(q["tenant"]) > 1 || len(q["unit"]) > 1 {
		return "", apiError(404, "二维码无效。")
	}
	owner := q.Get("tenant")
	if owner == "" {
		owner = "root"
	}
	if owner != "root" && !letterTokenPattern.MatchString(owner) {
		return "", apiError(404, "二维码无效。")
	}
	if c.R.Method == "POST" {
		if err := c.publicLimit(scope); err != nil {
			return "", err
		}
	}
	err := c.write(func(tx *sql.Tx) error {
		if c.R.Method == "GET" {
			now := time.Now().Unix()
			ip, _, _ := net.SplitHostPort(c.R.RemoteAddr)
			key := authDigest(scope + ":GET:" + ip)
			if _, err := tx.ExecContext(c.Context(), c.Server.insertIgnore()+"postmark_request_limits(client_hash,window_start,attempts) VALUES(?,?,0)", key, now); err != nil {
				return err
			}
			var start int64
			var count int
			if err := tx.QueryRowContext(c.Context(), "SELECT window_start,attempts FROM postmark_request_limits WHERE client_hash=?"+c.Server.lock(), key).Scan(&start, &count); err != nil {
				return err
			}
			if start+900 <= now {
				start, count = now, 0
			}
			if count >= 120 {
				c.W.Header().Set("Retry-After", "900")
				return apiError(429, "请求过于频繁，请稍后重试。")
			}
			if _, err := tx.ExecContext(c.Context(), "UPDATE postmark_request_limits SET window_start=?,attempts=? WHERE client_hash=?", start, count+1, key); err != nil {
				return err
			}
		}
		u, err := c.loadUser(tx, owner, false)
		if err != nil || !u.Permissions["cards"] || u.Demo && c.R.Method == "POST" {
			return apiError(404, "此入口暂不可用。")
		}
		c.User = u
		return nil
	})
	return token, err
}

func publicPostcard(c *RequestContext) error {
	token, err := publicLetterContext(c, "postcard-confirm")
	if err != nil {
		return err
	}
	write := c.R.Method == "POST"
	var in struct {
		Message string `json:"message"`
	}
	if write {
		if err = c.Decode(&in); err != nil {
			return err
		}
		if err = letterText(&in.Message, 2000, "留言", false); err != nil {
			return err
		}
	}
	data, err := withLetters(c, write, func(t *letterStore) (map[string]any, error) {
		var no, subject, msg, address string
		var sent, delivered, returned *string
		err := t.one("SELECT letter_no,postcard_subject,sent_date,delivered_date,returned_date,visitor_message,return_address FROM "+t.table("letters")+" WHERE public_token=? AND record_kind='postcard'"+t.lock(), token).
			Scan(&no, &subject, &sent, &delivered, &returned, &msg, &address)
		if err == sql.ErrNoRows {
			return nil, apiError(404, "没有找到可公开签收的明信片。")
		}
		if err != nil {
			return nil, err
		}
		if write && sent == nil {
			return nil, apiError(422, "此明信片尚未登记寄出，暂不能签收。")
		}
		if write && delivered == nil {
			today := letterToday()
			msg = in.Message
			if err = t.exec("UPDATE "+t.table("letters")+" SET delivered_date=?,visitor_message=?,revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE public_token=? AND record_kind='postcard' AND delivered_date IS NULL AND sent_date IS NOT NULL", today, msg, token); err != nil {
				return nil, err
			}
			delivered = &today
		}
		out := map[string]any{"letter_no": no, "postcard_subject": subject, "sent_date": sent, "delivered_date": delivered, "visitor_message": msg}
		if delivered != nil && returned == nil {
			out["return_address"] = address
		}
		return out, nil
	})
	if err != nil {
		return err
	}
	if value, ok := data["return_address"]; ok && value == "" {
		address, err := c.readAddress()
		if err != nil {
			return err
		}
		data["return_address"] = address
	}
	return c.JSON(200, data)
}

func publicPostmark(c *RequestContext) error {
	token, err := publicLetterContext(c, "postmark-message")
	if err != nil {
		return err
	}
	single := c.R.URL.Query().Get("unit") == "1"
	write := c.R.Method == "POST"
	var in struct {
		Message string `json:"message"`
	}
	if write {
		if err = c.Decode(&in); err != nil {
			return err
		}
		if err = letterText(&in.Message, 1000, "留言", true); err != nil {
			return err
		}
	}
	data, err := withLetters(c, write, func(t *letterStore) (map[string]any, error) {
		var letterID int64
		var unitID *int64
		var no, stamp, address, office string
		var sent, returned *string
		from := t.table("letters") + " l"
		predicate, extra := "l.public_token", "NULL"
		if single {
			from += " JOIN " + t.table("units") + " u ON u.letter_id=l.id"
			predicate, extra = "u.public_token", "u.id"
		}
		err := t.one("SELECT l.id,l.letter_no,l.requested_postmark,l.address,l.institution_name,l.sent_date,l.returned_date,"+extra+" FROM "+from+" WHERE l.record_kind='postmark' AND "+predicate+"=?"+t.lock(), token).
			Scan(&letterID, &no, &stamp, &address, &office, &sent, &returned, &unitID)
		if err == sql.ErrNoRows {
			return nil, apiError(404, "二维码无效。")
		}
		if err != nil {
			return nil, err
		}
		if write {
			if err = t.exec("INSERT INTO "+t.table("unit_messages")+"(letter_id,unit_id,message) VALUES(?,?,?)", letterID, unitID, in.Message); err != nil {
				return nil, err
			}
			return map[string]any{"message": "留言已保存，寄出者可在管理页面查看。"}, nil
		}
		items := []map[string]any{}
		participant := returned != nil
		suffix := " WHERE u.letter_id=?"
		args := []any{letterID}
		if single {
			suffix += " AND u.id=?"
			args = append(args, unitID)
		}
		err = t.each("SELECT u.code,u.received_date,u.delivered_date,i.mailing_mode,i.name,i.stamp_name,i.stamp_number,b.sent_date FROM "+t.table("units")+" u JOIN "+t.table("pool_items")+" i ON i.id=u.item_id AND i.letter_id=u.letter_id LEFT JOIN "+t.table("dispatch_entries")+" e ON e.unit_id=u.id LEFT JOIN "+t.table("dispatch_batches")+" b ON b.id=e.batch_id"+suffix+" ORDER BY u.id", func(rows *sql.Rows) error {
			var code, mode, name, stamp, number string
			var received, delivered, dispatch *string
			if err := rows.Scan(&code, &received, &delivered, &mode, &name, &stamp, &number, &dispatch); err != nil {
				return err
			}
			display := code
			if !single {
				display = letterCodeDate.ReplaceAllString(code, "")
			}
			if single && mode == "direct" && sent != nil {
				participant = true
			}
			items = append(items, map[string]any{"code": code, "display_code": display, "mailing_mode": mode, "carrier": name, "stamp_name": stamp, "stamp_number": number,
				"received_date": received, "delivered_date": delivered, "dispatch_date": dispatch})
			return nil
		}, args...)
		if err != nil {
			return nil, err
		}
		contact := map[string]string{}
		var wechat, phone, contactAddress string
		err = t.one("SELECT contact_wechat,contact_phone,contact_address FROM "+t.table("pool_plans")+" WHERE letter_id=? AND contact_enabled=1", letterID).Scan(&wechat, &phone, &contactAddress)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if wechat != "" {
			contact["wechat"] = wechat
		}
		if phone != "" {
			contact["phone"] = phone
		}
		letter := map[string]any{"letter_no": no, "requested_postmark": stamp, "institution_name": office, "sent_date": sent,
			"returned_date": returned, "sender_id": c.User.ID, "participant_mode": participant}
		if !participant {
			letter["address"] = address
			if contactAddress != "" {
				contact["address"] = contactAddress
			}
		}
		return map[string]any{"letter": letter, "items": items, "contact": contact, "package": !single}, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, data)
}

func publicReturn(c *RequestContext) error {
	token, err := publicLetterContext(c, "return-public")
	if err != nil {
		return err
	}
	data, err := withLetters(c, false, func(t *letterStore) (map[string]any, error) {
		var id int64
		var no, status string
		var sent, delivered *string
		err := t.one("SELECT id,batch_no,sent_date,status,delivered_date FROM "+t.table("dispatch_batches")+" WHERE public_token=?", token).Scan(&id, &no, &sent, &status, &delivered)
		if err == sql.ErrNoRows {
			return nil, apiError(404, "总包不存在。")
		}
		if err != nil {
			return nil, err
		}
		batch := map[string]any{"batch_no": no, "sent_date": sent, "status": status, "delivered_date": delivered}
		items := []map[string]any{}
		err = t.each("SELECT u.code,i.name,i.stamp_name,u.recipient_status,l.sent_date,l.returned_date"+t.dispatchFrom()+" WHERE b.id=? ORDER BY u.id", func(rows *sql.Rows) error {
			var code, name, stamp, status string
			var origin, returned *string
			if err := rows.Scan(&code, &name, &stamp, &status, &origin, &returned); err != nil {
				return err
			}
			items = append(items, map[string]any{"code": code, "display_code": letterCodeDate.ReplaceAllString(code, ""), "carrier": name, "stamp_name": stamp,
				"recipient_status": status, "origin_sent_date": origin, "returned_date": returned})
			return nil
		}, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"batch": batch, "items": items, "count": len(items), "sender_id": c.User.ID, "owner": c.User.ID}, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, data)
}
