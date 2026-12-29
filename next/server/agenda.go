package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

func init() { registerModule(func(s *Server) { s.Handle("GET /api/agenda", agenda, "cards") }) }

type calendarItem struct {
	Day   string `json:"date"`
	Event string `json:"event"`
	Title string `json:"title"`
	ID    int64  `json:"letter_id,omitempty"`
}
type suggestedPair struct {
	Title string  `json:"title"`
	Type  string  `json:"type"`
	IDs   []int64 `json:"ids"`
	Items int     `json:"items"`
}

func (t *letterStore) plannedLetters() (map[string]mailPlan, error) {
	plans := map[string]mailPlan{}
	err := t.each("SELECT item_key,body FROM postmark_journal WHERE owner=? AND install_version=? AND kind='mail_plan'", func(rows *sql.Rows) error {
		var no, raw string
		if e := rows.Scan(&no, &raw); e != nil {
			return e
		}
		var p mailPlan
		if e := json.Unmarshal([]byte(raw), &p); e != nil {
			return e
		}
		plans[no] = p
		return nil
	}, t.c.User.ID, t.c.User.install)
	return plans, err
}
func agenda(c *RequestContext) error {
	if c.User.Demo {
		return apiError(403, "演示访客不可查看提醒。")
	}
	month := c.R.URL.Query().Get("month")
	if month == "" {
		month = letterToday()[:7]
	}
	if _, e := time.Parse("2006-01", month); e != nil {
		return apiError(422, "请使用 YYYY-MM 月份。")
	}
	days := positiveParam(c, "days")
	if days == 0 {
		days = 30
	}
	if days > 3650 {
		return apiError(422, "未回天数过大。")
	}
	now := letterToday()
	overdueAt := shiftDate(now, -int(days))
	near := shiftDate(now, 7)
	records, err := c.journalList("book")
	if err != nil {
		return err
	}
	if err = collectionProgress(c, records); err != nil {
		return err
	}
	calendar := []calendarItem{}
	urgent := []calendarItem{}
	dedup := map[string]bool{}
	totalDue, overdue, expiring := 0, 0, 0
	dueIDs := map[int64]bool{}
	add := func(day, kind, label string, id int64) {
		if day == "" {
			return
		}
		key := fmt.Sprint(day, "/", kind, "/", id, "/", label)
		if dedup[key] {
			return
		}
		dedup[key] = true
		v := calendarItem{day, kind, label, id}
		if strings.HasPrefix(day, month+"-") {
			calendar = append(calendar, v)
		}
		switch kind {
		case "截止", "收件截止", "交寄截止":
			if day >= now && day <= near {
				expiring++
				urgent = append(urgent, v)
			}
		case "计划交寄", "建议交寄":
			if day <= near {
				if !dueIDs[id] {
					dueIDs[id] = true
					totalDue++
				}
				urgent = append(urgent, v)
			}
		}
	}
	for _, r := range records {
		var item bookEntry
		if json.Unmarshal(r.Body, &item) != nil || item.Type != "wish" && item.Type != "note" || item.State == "got" || r.Progress != nil && r.Progress.State == "got" {
			continue
		}
		label := strings.TrimSpace(item.Office + " " + item.Stamp)
		add(item.From, "启用", label, 0)
		add(item.Until, "截止", label, 0)
	}
	groups := map[string]*suggestedPair{}
	_, err = withLetters(c, false, func(t *letterStore) (bool, error) {
		plans, e := t.plannedLetters()
		if e != nil {
			return false, e
		}
		stmt := "SELECT id,letter_no,institution_name,address,postal_code,requested_postmark,COALESCE(postmark_date,''),COALESCE(sent_date,''),notes,recipient_name FROM " + t.table("letters") + " WHERE record_kind='postmark' AND returned_date IS NULL ORDER BY id DESC"
		e = t.each(stmt, func(rows *sql.Rows) error {
			var id int64
			var no, name, address, zip, stamp, date, sent, notes, to string
			if e := rows.Scan(&id, &no, &name, &address, &zip, &stamp, &date, &sent, &notes, &to); e != nil {
				return e
			}
			label := fmt.Sprintf("PM-%06d · %s", id, name)
			if sent != "" {
				if sent <= overdueAt {
					overdue++
					if overdue <= 30 {
						urgent = append(urgent, calendarItem{sent, "未回收", label, id})
					}
				}
				return nil
			}
			add(date, "指定戳日", label, id)
			if p, ok := plans[no]; ok {
				add(p.Day, "计划交寄", label, id)
				advice := p.assess(date)
				if advice.Last != "" && advice.Last != p.Day {
					add(advice.Last, "建议交寄", label, id)
				}
				for _, m := range p.Marks {
					mark := label + " " + m.Name
					add(m.From, "启用", mark, id)
					add(m.Until, "截止", mark, id)
					if m.Mail != nil {
						add(m.Mail.Arrive, "收件截止", mark, id)
						add(m.Mail.Send, "交寄截止", mark, id)
					}
				}
			}
			if address != "" && name != "" && !agentHas(notes, "暂缓", "分开寄", "不合寄", "不合并", "不要一起", "先别", "单独寄", "单寄", "不要合", "别合并") {
				key := "out\x00" + strings.Join([]string{name, address, zip, to, date}, "\x00")
				if groups[key] == nil {
					groups[key] = &suggestedPair{Title: name, Type: "outbound"}
				}
				groups[key].IDs = append(groups[key].IDs, id)
				groups[key].Items++
			}
			return nil
		})
		if e != nil {
			return false, e
		}
		if !c.Allow("manage_records") {
			return true, nil
		}
		e = t.each("SELECT m.participant_id,m.display_name,m.return_address,u.letter_id,l.notes,COUNT(*)"+t.dispatchFrom()+" WHERE i.mailing_mode='enclosed' AND u.origin_status='received' AND u.recipient_status='pending' AND e.batch_id IS NULL AND u.received_date IS NOT NULL GROUP BY m.participant_id,m.display_name,m.return_address,u.letter_id,l.notes", func(rows *sql.Rows) error {
			var id int64
			var person, label, addr, notes string
			var n int
			if e := rows.Scan(&person, &label, &addr, &id, &notes, &n); e != nil {
				return e
			}
			if person == "" || addr == "" || agentHas(notes, "暂缓", "分开寄", "不合寄", "不合并", "不要一起", "先别", "单独寄", "单寄", "不要合", "别合并") {
				return nil
			}
			key := "back\x00" + person + "\x00" + addr
			if groups[key] == nil {
				groups[key] = &suggestedPair{Title: label, Type: "return"}
			}
			if !slices.Contains(groups[key].IDs, id) {
				groups[key].IDs = append(groups[key].IDs, id)
			}
			groups[key].Items += n
			return nil
		})
		return true, e
	})
	if err != nil {
		return err
	}
	recommended := []suggestedPair{}
	for _, g := range groups {
		if len(g.IDs) >= 2 {
			recommended = append(recommended, *g)
		}
	}
	slices.SortStableFunc(recommended, func(a, b suggestedPair) int { return strings.Compare(a.Title, b.Title) })
	sortEvents := func(list []calendarItem) {
		slices.SortStableFunc(list, func(a, b calendarItem) int { return strings.Compare(a.Day, b.Day) })
	}
	sortEvents(calendar)
	sortEvents(urgent)
	return c.JSON(200, map[string]any{"events": calendar, "today": now, "month": month, "urgent": urgent, "suggestions": recommended, "overdue": overdue, "due": totalDue, "expiring": expiring})
}
