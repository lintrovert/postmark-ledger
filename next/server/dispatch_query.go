package main

import (
	"database/sql"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type dispatchPage struct {
	Page   int            `json:"page"`
	Size   int            `json:"page_size"`
	Total  int            `json:"total"`
	Pages  int            `json:"pages"`
	Rows   any            `json:"rows"`
	Counts map[string]int `json:"counts,omitempty"`
}

func dispatchPagination(q url.Values, fallback, limit int) (dispatchPage, error) {
	p := dispatchPage{Page: 1, Size: fallback}
	for k, v := range q {
		if strings.Contains(k, "[") || len(v) != 1 || strings.ContainsRune(v[0], 0) || utf8.RuneCountInString(v[0]) > 200 {
			return p, apiError(422, "查询参数无效。")
		}
	}
	for key, out := range map[string]*int{"page": &p.Page, "page_size": &p.Size} {
		if !q.Has(key) {
			continue
		}
		v, err := strconv.Atoi(q.Get(key))
		if err != nil || v < 1 || strconv.Itoa(v) != q.Get(key) {
			return p, apiError(422, "分页参数无效。")
		}
		*out = v
	}
	if p.Page > 1000000 || p.Size > limit {
		return p, apiError(422, "分页参数无效。")
	}
	return p, nil
}

func (p *dispatchPage) offset() int {
	p.Pages = max(1, (p.Total+p.Size-1)/p.Size)
	p.Page = min(p.Page, p.Pages)
	return (p.Page - 1) * p.Size
}

func getDispatch(c *RequestContext) error {
	q := c.R.URL.Query()
	view := q.Get("view")
	participant := q.Get("participant")
	if participant != "" && !letterTokenPattern.MatchString(participant) {
		return apiError(422, "参与人编号无效。")
	}
	size, limit := 25, 100
	switch view {
	case "batches":
		size, limit = 5, 10
	case "users", "ready_users", "batch_users":
		limit = 25
	case "", "list", "unit", "ready":
	default:
		return apiError(422, "查询类型无效。")
	}
	p, err := dispatchPagination(q, size, limit)
	if err != nil {
		return err
	}
	result, err := withLetters(c, false, func(t *letterStore) (any, error) {
		switch view {
		case "users", "ready_users", "batch_users":
			return t.dispatchUsers(p, view, strings.TrimSpace(q.Get("q")))
		case "unit":
			token, code := q.Get("token"), q.Get("code")
			if (token == "") == (code == "") || token != "" && !letterTokenPattern.MatchString(token) {
				return nil, apiError(422, "请提供一个有效的单件码。")
			}
			field, value := "u.code", code
			if token != "" {
				field, value = "u.public_token", token
			}
			rows, err := t.dispatchRows(" WHERE "+field+"=? LIMIT 1", value)
			if err != nil {
				return nil, err
			}
			if len(rows) == 0 {
				return nil, apiError(422, "本账号未找到此件。")
			}
			return rows[0], nil
		case "ready":
			multi := q.Get("multi") == "1"
			rows, err := t.dispatchReady(participant, !multi)
			if err != nil {
				return nil, err
			}
			if len(rows) <= 100 {
				return rows, nil
			}
			if !multi {
				return nil, apiError(422, "每批最多 100 件，请分批装入。")
			}
			return dispatchPreview(rows), nil
		default:
			return t.dispatchList(p, q)
		}
	})
	if err != nil {
		return err
	}
	return c.JSON(200, result)
}

func (t *letterStore) dispatchUsers(p dispatchPage, view, q string) (dispatchPage, error) {
	from := " FROM " + t.table("pool_members") + " m WHERE EXISTS(SELECT 1 FROM " + t.table("units") + " u WHERE u.member_id=m.id)"
	extra := ""
	if view == "ready_users" {
		from = t.dispatchFrom() + " WHERE (" + dispatchState + ")='ready'"
		extra = ",COUNT(*),COUNT(DISTINCT u.letter_id)"
	}
	if view == "batch_users" {
		from = " FROM " + t.table("dispatch_batches") + " m WHERE 1=1"
		extra = ",COUNT(*),SUM(CASE WHEN m.status='draft' THEN 1 ELSE 0 END)"
	}
	args := []any{}
	if q != "" {
		pattern := "%" + letterLike(q) + "%"
		alias := "m"
		if view == "batch_users" {
			alias = "candidate"
		}
		printed := "CONCAT('P-'," + alias + ".participant_id)"
		if t.c.Server.Demo {
			printed = "('P-'||" + alias + ".participant_id)"
		}
		match := "(" + alias + ".display_name LIKE ? ESCAPE '!' OR " + alias + ".email LIKE ? ESCAPE '!' OR " + printed + " LIKE ? ESCAPE '!')"
		if view == "batch_users" {
			match = "m.participant_id IN (SELECT candidate.participant_id FROM " + t.table("dispatch_batches") + " candidate WHERE " + match + ")"
		}
		from += " AND " + match
		args = append(args, pattern, pattern, pattern)
	}
	if err := t.one("SELECT COUNT(DISTINCT m.participant_id)"+from, args...).Scan(&p.Total); err != nil {
		return p, err
	}
	sqlText := "SELECT m.participant_id,MIN(m.display_name),MIN(m.email)" + extra + from + " GROUP BY m.participant_id ORDER BY MIN(m.email),m.participant_id LIMIT ? OFFSET ?"
	rows := []map[string]any{}
	err := t.each(sqlText, func(r *sql.Rows) error {
		var id, name, email string
		var n, m int
		out := []any{&id, &name, &email}
		if extra != "" {
			out = append(out, &n, &m)
		}
		if err := r.Scan(out...); err != nil {
			return err
		}
		row := map[string]any{"participant_id": id, "display_name": name, "email": email}
		if view == "ready_users" {
			row["ready_count"], row["source_letters"] = n, m
		}
		if view == "batch_users" {
			row["batch_count"], row["draft_count"] = n, m
		}
		rows = append(rows, row)
		return nil
	}, append(args, p.Size, p.offset())...)
	p.Rows = rows
	return p, err
}

func (t *letterStore) dispatchList(p dispatchPage, q url.Values) (dispatchPage, error) {
	where := " WHERE 1=1"
	args := []any{}
	if participant := q.Get("participant"); participant != "" {
		where += " AND m.participant_id=?"
		args = append(args, participant)
	}
	if q.Get("view") == "batches" {
		where += " AND b.id IS NOT NULL"
		if token := q.Get("token"); token != "" {
			if !letterTokenPattern.MatchString(token) {
				return p, apiError(422, "寄回二维码无效。")
			}
			where += " AND b.public_token=?"
			args = append(args, token)
		}
		from := t.dispatchFrom() + where
		if err := t.one("SELECT COUNT(DISTINCT b.id)"+from, args...).Scan(&p.Total); err != nil {
			return p, err
		}
		ids := []any{}
		err := t.each("SELECT DISTINCT b.id"+from+" ORDER BY b.id DESC LIMIT ? OFFSET ?", func(r *sql.Rows) error {
			var id int64
			if err := r.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
			return nil
		}, append(args, p.Size, p.offset())...)
		if err != nil {
			return p, err
		}
		p.Rows = []dispatchUnit{}
		if len(ids) > 0 {
			// 按批次分页，一页中的批次须包含全部明细。
			p.Rows, err = t.dispatchRows(" WHERE b.id IN (?"+strings.Repeat(",?", len(ids)-1)+") ORDER BY b.id DESC,u.id", ids...)
		}
		return p, err
	}
	if state := q.Get("state"); state != "" {
		if !slices.Contains([]string{"waiting", "missing", "ready", "batched", "sent", "direct", "lost", "damaged", "resend"}, state) {
			return p, apiError(422, "状态筛选无效。")
		}
		where += " AND (" + dispatchState + ")=?"
		args = append(args, state)
	}
	if text := strings.TrimSpace(q.Get("q")); text != "" {
		expr := []string{}
		for _, field := range []string{"u.code", "i.name", "i.stamp_name", "i.stamp_number", "m.display_name", "m.email", "l.letter_no", "b.batch_no"} {
			expr = append(expr, field+" LIKE ? ESCAPE '!'")
			args = append(args, "%"+letterLike(text)+"%")
		}
		where += " AND (" + strings.Join(expr, " OR ") + ")"
	}
	var letters, batches, missing, ready, sent int
	query := "SELECT COUNT(*),COUNT(DISTINCT u.letter_id),COUNT(DISTINCT CASE WHEN b.status='draft' THEN b.id END)"
	for _, state := range []string{"missing", "ready", "sent"} {
		query += ",COALESCE(SUM(CASE WHEN (" + dispatchState + ")='" + state + "' THEN 1 ELSE 0 END),0)"
	}
	if err := t.one(query+t.dispatchFrom()+where, args...).Scan(&p.Total, &letters, &batches, &missing, &ready, &sent); err != nil {
		return p, err
	}
	p.Counts = map[string]int{"total": p.Total, "letters": letters, "batches": batches, "missing": missing, "ready": ready, "sent": sent}
	rows, err := t.dispatchRows(where+" ORDER BY u.id LIMIT ? OFFSET ?", append(args, p.Size, p.offset())...)
	p.Rows = rows
	return p, err
}
