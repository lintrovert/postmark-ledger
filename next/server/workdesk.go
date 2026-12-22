package main

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/workspace", workspaceSummary, "cards")
	})
}

// 同一快照下读工作台计数和首屏，避免并发四次列表请求。
func workspaceSummary(c *RequestContext) error {
	data, err := withLetters(c, false, func(t *letterStore) (map[string]any, error) {
		var total, pending, sent, returned int
		query := "SELECT COUNT(*),COUNT(CASE WHEN sent_date IS NULL AND returned_date IS NULL THEN 1 END),COUNT(CASE WHEN sent_date IS NOT NULL AND returned_date IS NULL THEN 1 END),COUNT(returned_date) FROM " + t.table("letters") + " WHERE record_kind='postmark'"
		if err := t.one(query).Scan(&total, &pending, &sent, &returned); err != nil {
			return nil, err
		}
		rows := []letterRecord{}
		err := t.each(t.listSQL()+" WHERE l.record_kind='postmark' ORDER BY l.created_at DESC,l.id DESC LIMIT 6", func(r *sql.Rows) error {
			row, err := t.scanRecord(r)
			if err == nil {
				rows = append(rows, row)
			}
			return err
		})
		return map[string]any{"rows": rows, "counts": map[string]int{"total": total, "pending": pending, "sent": sent, "returned": returned}}, err
	})
	if err != nil {
		return err
	}
	return c.JSON(200, data)
}

type deskCommand struct {
	Action      string   `json:"action"`
	ID          int64    `json:"id"`
	Revision    int      `json:"revision"`
	Name        string   `json:"name"`
	Address     string   `json:"address"`
	PostalCode  string   `json:"postal_code"`
	Recipient   string   `json:"recipient"`
	Notes       string   `json:"notes"`
	Longitude   *float64 `json:"longitude"`
	Latitude    *float64 `json:"latitude"`
	Original    string   `json:"original"`
	Replacement string   `json:"replacement"`
}

func deskRead(c *RequestContext) error {
	q := c.R.URL.Query()
	view := q.Get("view")
	page := min(1000000, max(1, positiveParam(c, "page")))
	rows, err := withLetters(c, false, func(t *letterStore) ([]map[string]any, error) {
		stmt := ""
		args := []any{}
		switch view {
		case "presets", "preset":
			stmt = "SELECT * FROM " + t.table("office_presets")
			if view == "preset" {
				stmt += " WHERE id=?"
				args = append(args, positiveParam(c, "id"))
			}
			stmt += " ORDER BY id DESC"
		case "history":
			stmt = "SELECT id AS letter_id,letter_no AS label,requested_postmark AS detail,sent_date,returned_date FROM " + t.table("letters") + " WHERE record_kind='postmark' AND institution_name=? AND address=? ORDER BY id DESC"
			args = append(args, q.Get("name"), q.Get("address"))
		case "replacements":
			stmt = "SELECT a.code AS original,b.code AS replacement,b.letter_id FROM " + t.table("replacements") + " r JOIN " + t.table("units") + " a ON a.id=r.original_id JOIN " + t.table("units") + " b ON b.id=r.replacement_id ORDER BY r.original_id DESC"
		case "", "tasks":
			switch q.Get("kind") {
			case "", "late":
				days := positiveParam(c, "days")
				if days == 0 {
					days = 30
				}
				if days > 3650 {
					return nil, apiError(422, "请核实天数。")
				}
				stmt = "SELECT id AS letter_id,letter_no AS label,institution_name AS detail,sent_date FROM " + t.table("letters") + " WHERE record_kind='postmark' AND returned_date IS NULL AND sent_date<=? ORDER BY sent_date,id"
				args = append(args, letterNow().AddDate(0, 0, -int(days)).Format(time.DateOnly))
			case "ship":
				stmt = "SELECT id AS batch_id,batch_no AS label,display_name AS detail FROM " + t.table("dispatch_batches") + " WHERE status='draft' ORDER BY id"
			case "pack", "missing":
				stmt = "SELECT u.letter_id,u.code AS label,COALESCE(m.display_name,'自留') AS detail FROM " + t.table("units") + " u JOIN " + t.table("pool_items") + " i ON i.id=u.item_id LEFT JOIN " + t.table("pool_members") + " m ON m.id=u.member_id LEFT JOIN " + t.table("pool_plans") + " p ON p.letter_id=u.letter_id LEFT JOIN " + t.table("replacements") + " r ON r.original_id=u.id LEFT JOIN " + t.table("dispatch_entries") + " e ON e.unit_id=u.id WHERE i.mailing_mode<>'direct' AND r.original_id IS NULL AND "
				if q.Get("kind") == "pack" {
					stmt += "m.id IS NOT NULL AND e.unit_id IS NULL AND u.origin_status='received' AND u.recipient_status='pending'"
				} else {
					stmt += "(u.origin_status IN ('lost','damaged') OR (u.origin_status='pending' AND p.inventory_closed=1))"
				}
				stmt += " ORDER BY u.id"
			default:
				return nil, apiError(422, "待办类型无效。")
			}
		default:
			return nil, apiError(422, "查询类型无效。")
		}
		out := []map[string]any{}
		err := t.each(stmt+" LIMIT 26 OFFSET ?", func(r *sql.Rows) error {
			cols, err := r.Columns()
			if err != nil {
				return err
			}
			vals := make([]any, len(cols))
			ptr := make([]any, len(cols))
			for i := range vals {
				ptr[i] = &vals[i]
			}
			if err = r.Scan(ptr...); err != nil {
				return err
			}
			row := map[string]any{}
			for i, k := range cols {
				if k == "office_key" {
					continue
				}
				v := vals[i]
				if body, ok := v.([]byte); ok {
					v = string(body)
				}
				row[k] = v
			}
			out = append(out, row)
			return nil
		}, append(args, (page-1)*25)...)
		return out, err
	})
	if err != nil {
		return err
	}
	if view == "preset" {
		if len(rows) == 0 {
			return apiError(404, "未找到收藏。")
		}
		return c.JSON(200, rows[0])
	}
	return c.JSON(200, map[string]any{"rows": rows[:min(25, len(rows))], "has_more": len(rows) > 25})
}
func deskUpdate(c *RequestContext) error {
	var in deskCommand
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	id, err := withLetters(c, true, func(t *letterStore) (int64, error) {
		if in.Action == "link" {
			var old, cur int64
			var oldOwner, owner, origin, recipient, mode string
			var closed bool
			if in.Original == "" || in.Replacement == "" || in.Original == in.Replacement {
				return 0, apiError(422, "请输入两件不同的完整编码。")
			}
			stmt := "SELECT u.id,COALESCE(m.participant_id,''),u.origin_status,u.recipient_status,i.mailing_mode,COALESCE(p.inventory_closed,0) FROM " + t.table("units") + " u LEFT JOIN " + t.table("pool_members") + " m ON m.id=u.member_id JOIN " + t.table("pool_items") + " i ON i.id=u.item_id LEFT JOIN " + t.table("pool_plans") + " p ON p.letter_id=u.letter_id WHERE u.code=?" + t.lock()
			err := t.one(stmt, in.Original).Scan(&old, &oldOwner, &origin, &recipient, &mode, &closed)
			if err != nil {
				return 0, apiError(422, "请核对原件编号。")
			}
			bad := func(s string) bool { return s == "lost" || s == "damaged" || s == "resend" }
			if !bad(origin) && !bad(recipient) && !(closed && origin == "pending" && mode != "direct") {
				return 0, apiError(422, "原件尚未标记缺失、损坏或补寄。")
			}
			err = t.one(stmt, in.Replacement).Scan(&cur, &owner, &origin, &recipient, &mode, &closed)
			if err != nil || cur <= old || oldOwner != owner {
				return 0, apiError(422, "请选择相同归属的新建补件。")
			}
			err = t.exec("INSERT INTO "+t.table("replacements")+" (original_id,replacement_id) VALUES (?,?)", old, cur)
			if err != nil {
				return 0, apiError(409, "该实物已关联补件或无法登记。")
			}
			return cur, nil
		}
		var result sql.Result
		var err error
		if in.Action == "unfavorite" {
			result, err = t.tx.ExecContext(c.Context(), "DELETE FROM "+t.table("office_presets")+" WHERE id=? AND revision=?", in.ID, in.Revision)
		} else if in.Action == "favorite" {
			in.Name = strings.TrimSpace(in.Name)
			in.Address = strings.TrimSpace(in.Address)
			if in.Name == "" || in.Address == "" || utf8.RuneCountInString(in.Name) > 160 || utf8.RuneCountInString(in.Address) > 2000 || utf8.RuneCountInString(in.Notes) > 1000 || utf8.RuneCountInString(in.Recipient) > 128 || utf8.RuneCountInString(in.PostalCode) > 20 || strings.ContainsRune(in.Name+in.Address, 0) {
				return 0, apiError(422, "请核对网点资料。")
			}
			if (in.Latitude == nil) != (in.Longitude == nil) || in.Latitude != nil && (*in.Latitude > 90 || *in.Latitude < -90 || *in.Longitude > 180 || *in.Longitude < -180) {
				return 0, apiError(422, "地图坐标无效。")
			}
			key := fmt.Sprintf("%x", sha256.Sum256([]byte(in.Name+"\x00"+in.Address)))
			vals := []any{key, in.Name, in.Address, in.PostalCode, in.Recipient, in.Notes, in.Longitude, in.Latitude}
			var exists int64
			err = t.one("SELECT id FROM "+t.table("office_presets")+" WHERE office_key=? AND id<>?"+t.lock(), key, in.ID).Scan(&exists)
			if err == nil {
				return 0, apiError(409, "网点已收藏。")
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
			if in.ID == 0 {
				return t.insert("INSERT INTO "+t.table("office_presets")+" (office_key,name,address,postal_code,recipient,notes,longitude,latitude) VALUES(?,?,?,?,?,?,?,?)", vals...)
			}
			result, err = t.tx.ExecContext(c.Context(), "UPDATE "+t.table("office_presets")+" SET office_key=?,name=?,address=?,postal_code=?,recipient=?,notes=?,longitude=?,latitude=?,revision=revision+1 WHERE id=? AND revision=?", append(vals, in.ID, in.Revision)...)
		} else {
			return 0, apiError(422, "无效的工作台操作。")
		}
		if err != nil {
			return 0, err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return 0, letterConflict()
		}
		return in.ID, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"ok": true, "id": id})
}
