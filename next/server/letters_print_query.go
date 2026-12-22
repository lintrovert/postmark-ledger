package main

import (
	"bufio"
	"database/sql"
	"io"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const letterFlow = "CASE WHEN l.returned_date IS NOT NULL THEN 'returned' WHEN l.delivered_date IS NOT NULL THEN 'delivered' WHEN l.sent_date IS NOT NULL THEN 'sent' ELSE 'pending' END"

type printSelection struct {
	base  string
	args  []any
	state string
	order string
	ids   []int64
	page  dispatchPage
}

func letterPrintFilter(q url.Values) (printSelection, error) {
	var f printSelection
	f.state = q.Get("status")
	f.order = map[string]string{"": "l.created_at DESC,l.id DESC", "created_desc": "l.created_at DESC,l.id DESC",
		"sent_desc": "l.sent_date IS NULL,l.sent_date DESC,l.id DESC", "sent_asc": "l.sent_date IS NULL,l.sent_date ASC,l.id ASC",
		"call_asc": "l.institution_name ASC,l.id ASC"}[q.Get("sort")]
	if f.order == "" || !slices.Contains([]string{"", "pending", "sent", "returned", "delivered"}, f.state) {
		return f, apiError(422, "打印筛选条件无效。")
	}
	f.base = " WHERE 1=1"
	if q.Has("ids") {
		ids := strings.Split(q.Get("ids"), ",")
		if len(ids) > 100 {
			return f, apiError(422, "每次最多选择 100 条记录。")
		}
		for _, s := range ids {
			id, err := strconv.ParseInt(s, 10, 64)
			if err != nil || id < 1 || strconv.FormatInt(id, 10) != s || slices.Contains(f.ids, id) {
				return f, apiError(422, "记录编号无效或重复。")
			}
			f.ids = append(f.ids, id)
			f.args = append(f.args, id)
		}
		f.base += " AND l.id IN (?" + strings.Repeat(",?", len(ids)-1) + ")"
		q.Del("ids")
	}
	p, err := dispatchPagination(q, 25, 100)
	if err != nil {
		return f, err
	}
	if len(f.ids) > 0 {
		p.Size = 100
	}
	f.page = p
	if kind := q.Get("kind"); kind != "" {
		if kind != "postcard" && kind != "postmark" {
			return f, apiError(422, "记录类型无效。")
		}
		f.base += " AND l.record_kind=?"
		f.args = append(f.args, kind)
	}
	from, to := q.Get("from"), q.Get("to")
	if from != "" && !letterValidDate(from) || to != "" && (!letterValidDate(to) || from > to) {
		return f, apiError(422, "日期范围无效。")
	}
	if from != "" {
		f.base += " AND l.sent_date>=?"
		f.args = append(f.args, from)
	}
	if to != "" {
		f.base += " AND l.sent_date<=?"
		f.args = append(f.args, to)
	}
	switch q.Get("incoming") {
	case "1":
		f.base += " AND l.returned_date IS NOT NULL"
	case "0":
		f.base += " AND l.returned_date IS NULL"
	case "":
	default:
		return f, apiError(422, "回收状态无效。")
	}
	if value := strings.TrimSpace(q.Get("q")); value != "" {
		expr := []string{}
		for _, field := range []string{"letter_no", "institution_name", "recipient_name", "requested_postmark", "postcard_subject", "tracking_number", "return_tracking_number"} {
			expr = append(expr, "l."+field+" LIKE ? ESCAPE '!'")
			f.args = append(f.args, "%"+letterLike(value)+"%")
		}
		if kind, id := shortLookup(value); id > 0 {
			expr = append(expr, "(l.id=? AND l.record_kind=?)")
			f.args = append(f.args, id, kind)
		}
		f.base += " AND (" + strings.Join(expr, " OR ") + ")"
	}
	return f, nil
}

func printLetters(c *RequestContext) error {
	q := c.R.URL.Query()
	export := q.Get("view") == "export"
	if export && (!c.Allow("export_records") || c.User.Demo) || !export && !c.Allow("print_labels") {
		return apiError(403, "没有打印或导出权限。")
	}
	filter, err := letterPrintFilter(q)
	if err != nil {
		return err
	}
	var file *os.File
	if export {
		file, err = os.CreateTemp("", "postmark-*.csv")
		if err != nil {
			return err
		}
		defer os.Remove(file.Name())
		defer file.Close()
	}
	result, err := withLetters(c, false, func(t *letterStore) (map[string]any, error) {
		counts := map[string]int{"all": 0, "pending": 0, "sent": 0, "returned": 0, "delivered": 0}
		err := t.each("SELECT "+letterFlow+" AS flow,COUNT(*) FROM "+t.table("letters")+" l"+filter.base+" GROUP BY flow", func(rows *sql.Rows) error {
			var state string
			var n int
			if err := rows.Scan(&state, &n); err != nil {
				return err
			}
			counts[state] = n
			counts["all"] += n
			return nil
		}, filter.args...)
		if err != nil {
			return nil, err
		}
		p := filter.page
		p.Total = counts["all"]
		where := filter.base
		args := filter.args
		if filter.state != "" {
			p.Total = counts[filter.state]
			where += " AND (" + letterFlow + ")=?"
			args = append(args, filter.state)
		}
		if len(filter.ids) > 0 && p.Total != len(filter.ids) {
			return nil, apiError(409, "部分记录已删除或不可读取，请重新选择。")
		}
		where += " ORDER BY " + filter.order
		if export {
			if p.Total == 0 {
				return nil, apiError(422, "没有可导出的记录。")
			}
			return map[string]any{"total": p.Total}, t.exportLetters(file, where, args)
		}
		cards := []letterPrintCard{}
		err = t.each(t.listSQL()+where+" LIMIT ? OFFSET ?", func(rows *sql.Rows) error {
			r, err := t.scanRecord(rows)
			if err != nil {
				return err
			}
			cards = append(cards, newLetterCard(r))
			return nil
		}, append(args, p.Size, p.offset())...)
		if err != nil {
			return nil, err
		}
		if len(filter.ids) > 0 {
			slices.SortFunc(cards, func(a, b letterPrintCard) int { return slices.Index(filter.ids, a.ID) - slices.Index(filter.ids, b.ID) })
		}
		return map[string]any{"cards": cards, "page": p.Page, "page_size": p.Size, "pages": p.Pages, "total": p.Total, "counts": counts, "mail_enabled": false, "sync_error": ""}, nil
	})
	if err != nil {
		return err
	}
	if !export {
		return c.JSON(200, result)
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	n := strconv.Itoa(result["total"].(int))
	c.W.Header().Set("Content-Type", "text/csv; charset=utf-8")
	c.W.Header().Set("Content-Disposition", `attachment; filename="Postmark-`+letterNow().Format("20060102")+"-"+n+`.csv"`)
	c.W.Header().Set("X-Export-Count", n)
	_, err = io.Copy(c.W, file)
	return err
}

// 先完整生成临时文件再响应，原样保留多行备注。只选择导出字段，不包含二维码或令牌。
func (t *letterStore) exportLetters(dst io.Writer, where string, args []any) error {
	w := bufio.NewWriter(dst)
	if _, err := w.WriteString("\ufeff"); err != nil {
		return err
	}
	write := func(fields []string) error {
		for i, s := range fields {
			trimmed := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
			if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) || s != "" && strings.ContainsRune("\r\n\t", rune(s[0])) {
				s = "'" + s
			}
			fields[i] = `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
		}
		_, err := w.WriteString(strings.Join(fields, ",") + "\r\n")
		return err
	}
	if err := write([]string{"编号", "类别", "邮局 / 收件人", "邮戳 / 主题", "状态", "寄出日期", "签收日期", "回收日期", "邮政编码", "收件地址", "回邮地址", "寄出单号", "回邮单号", "通知邮箱", "留言", "备注", "生成时间"}); err != nil {
		return err
	}
	stmt := "SELECT l.letter_no,CASE WHEN l.record_kind='postcard' THEN '明信片' ELSE '求戳信' END,l.institution_name,COALESCE(NULLIF(l.requested_postmark,''),l.postcard_subject)," + letterFlow +
		",COALESCE(l.sent_date,''),COALESCE(l.delivered_date,''),COALESCE(l.returned_date,''),l.postal_code,l.address,l.return_address,l.tracking_number,l.return_tracking_number,CASE WHEN l.record_kind='postcard' THEN l.notification_email ELSE '' END,l.visitor_message,l.notes,l.created_at FROM " + t.table("letters") + " l"
	labels := map[string]string{"pending": "待寄出", "sent": "寄出在途", "delivered": "已签收", "returned": "已回收"}
	err := t.each(stmt+where, func(rows *sql.Rows) error {
		cells := make([]string, 17)
		scan := make([]any, len(cells))
		for i := range cells {
			scan[i] = &cells[i]
		}
		if err := rows.Scan(scan...); err != nil {
			return err
		}
		cells[4] = labels[cells[4]]
		return write(cells)
	}, args...)
	if err != nil {
		return err
	}
	return w.Flush()
}
