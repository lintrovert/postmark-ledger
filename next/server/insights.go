package main

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("POST /api/receipt-match", matchReceipt, "cards", "receive_units")
		s.Handle("GET /api/office-stats", officeStats, "cards")
		s.Handle("GET /api/letter-notes", letterNotes, "cards")
		s.Handle("PUT /api/letter-notes", letterNotes, "cards", "manage_records")
	})
}

type receiptHint struct {
	Place  string `json:"place"`
	Postal string `json:"postal_code"`
	Stamp  string `json:"stamp"`
	Date   string `json:"date"`
	Count  int    `json:"count"`
}
type matchRow struct {
	ID       int64    `json:"id"`
	Number   string   `json:"number"`
	Office   string   `json:"office"`
	Stamp    string   `json:"stamp"`
	Sent     string   `json:"sent"`
	Quantity int      `json:"quantity"`
	Matches  []string `json:"matches"`
	Doubts   []string `json:"doubts"`
	score    int
}

func matchReceipt(c *RequestContext) error {
	var v receiptHint
	if err := c.DecodeStrict(&v); err != nil {
		return err
	}
	v.Place = strings.TrimSpace(v.Place)
	v.Stamp = strings.TrimSpace(v.Stamp)
	v.Postal = strings.TrimSpace(v.Postal)
	if !agentText(v.Place, 80) || !agentText(v.Postal, 20) || !agentText(v.Stamp, 100) || v.Count < 0 || v.Count > 1000 || v.Date != "" && (!letterValidDate(v.Date) || v.Date > letterToday()) ||
		v.Place == "" && v.Stamp == "" && v.Postal == "" && v.Date == "" && v.Count == 0 {
		return apiError(422, "请至少提供一项有效的信件线索。")
	}
	matches, err := withLetters(c, false, func(t *letterStore) ([]matchRow, error) {
		result := []matchRow{}
		stmt := "SELECT l.id,l.institution_name,l.address,l.postal_code,l.requested_postmark,l.sent_date,COALESCE(l.postmark_date,''),(SELECT COUNT(*) FROM " + t.table("units") + " u JOIN " + t.table("pool_items") + " i ON i.id=u.item_id WHERE u.letter_id=l.id AND i.mailing_mode='enclosed') FROM " + t.table("letters") + " l LEFT JOIN " + t.table("pool_plans") + " p ON p.letter_id=l.id WHERE l.record_kind='postmark' AND l.sent_date IS NOT NULL AND (l.returned_date IS NULL OR p.inventory_closed=0) ORDER BY l.sent_date DESC,l.id DESC"
		err := t.each(stmt, func(r *sql.Rows) error {
			m := matchRow{Matches: []string{}, Doubts: []string{}}
			var addr, postal, date string
			if err := r.Scan(&m.ID, &m.Office, &addr, &postal, &m.Stamp, &m.Sent, &date, &m.Quantity); err != nil {
				return err
			}
			m.Number = fmt.Sprintf("PM-%06d", m.ID)
			hit := func(label string, ok bool, weight int) {
				if ok {
					m.score += weight
					m.Matches = append(m.Matches, label)
				} else {
					m.Doubts = append(m.Doubts, label)
					m.score--
				}
			}
			if v.Place != "" {
				hit("地名或网点", strings.Contains(compactOffice(m.Office+addr), compactOffice(v.Place)), 5)
			}
			if v.Stamp != "" {
				hit("戳名", strings.Contains(strings.ToLower(m.Stamp), strings.ToLower(v.Stamp)), 6)
			}
			if v.Postal != "" {
				hit("邮编", postal != "" && strings.EqualFold(postal, v.Postal), 6)
			}
			if v.Count > 0 {
				hit("件数", v.Count == m.Quantity, 2)
			}
			if v.Date != "" {
				if date != "" {
					hit("所求戳日", v.Date == date, 5)
				} else if v.Date >= m.Sent {
					hit("寄出时间相符", true, 1)
				} else {
					m.Doubts = append(m.Doubts, "早于寄出日")
					m.score -= 8
				}
			}
			if m.score <= 0 || len(m.Matches) == 0 {
				return nil
			}
			n := 0
			for n < len(result) && result[n].score >= m.score {
				n++
			}
			if n < 3 {
				result = slices.Insert(result, n, m)
				if len(result) > 3 {
					result = result[:3]
				}
			}
			return nil
		})
		return result, err
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"rows": matches})
}

type officeSummary struct {
	Declined int                 `json:"declined"`
	Missing  int                 `json:"unavailable"`
	Partial  int                 `json:"partial"`
	Feedback []map[string]string `json:"feedback,omitempty"`
	Address  string              `json:"address"`
	Office   string              `json:"office"`
	Postal   string              `json:"postal"`
	Sent     int                 `json:"sent"`
	Back     int                 `json:"returned"`
	Rated    int                 `json:"rated"`
	Success  int                 `json:"success"`
	Latest   string              `json:"last_success"`
	Average  float64             `json:"average_days"`
	Median   float64             `json:"median_days"`
	days     []int
}

func officeStats(c *RequestContext) error {
	term := strings.TrimSpace(c.R.URL.Query().Get("q"))
	if !agentText(term, 100) {
		return apiError(422, "网点关键词过长。")
	}
	data, err := c.journalList("outcome")
	if err != nil {
		return err
	}
	rated := map[string]noteOutcome{}
	for _, r := range data {
		var v noteOutcome
		if json.Unmarshal(r.Body, &v) == nil {
			rated[r.Key] = v
		}
	}
	rows, err := withLetters(c, false, func(t *letterStore) ([]officeSummary, error) {
		found := map[string]*officeSummary{}
		err := t.each("SELECT letter_no,institution_name,postal_code,address,sent_date,COALESCE(returned_date,'') FROM "+t.table("letters")+" WHERE record_kind='postmark' AND sent_date IS NOT NULL ORDER BY returned_date DESC,id DESC", func(r *sql.Rows) error {
			var no, office, postal, address, sent, back string
			if err := r.Scan(&no, &office, &postal, &address, &sent, &back); err != nil {
				return err
			}
			if term != "" && !strings.Contains(office+" "+address+" "+postal, term) {
				return nil
			}
			key := office + "\x00" + postal + "\x00" + address
			stat := found[key]
			if stat == nil {
				stat = &officeSummary{Office: office, Postal: postal, Address: address}
				found[key] = stat
			}
			stat.Sent++
			if back != "" {
				stat.Back++
				a, e1 := time.Parse(time.DateOnly, sent)
				b, e2 := time.Parse(time.DateOnly, back)
				if e1 == nil && e2 == nil && !b.Before(a) {
					stat.days = append(stat.days, int(b.Sub(a).Hours()/24))
				}
				if outcome := rated[no]; outcome.Result != "" {
					result := outcome.Result
					switch result {
					case "declined":
						stat.Declined++
					case "partial":
						stat.Partial++
					case "unavailable":
						stat.Missing++
					}
					if len(stat.Feedback) < 5 {
						stat.Feedback = append(stat.Feedback, map[string]string{"date": back, "result": result, "note": outcome.Note})
					}
					stat.Rated++
					if result == "complete" {
						stat.Success++
						stat.Latest = max(stat.Latest, back)
					}
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		all := []officeSummary{}
		for _, s := range found {
			if n := len(s.days); n != 0 {
				slices.Sort(s.days)
				sum := 0
				for _, v := range s.days {
					sum += v
				}
				s.Average = float64(sum) / float64(n)
				s.Median = float64(s.days[n/2]+s.days[(n-1)/2]) / 2
			}
			all = append(all, *s)
		}
		slices.SortStableFunc(all, func(a, b officeSummary) int {
			return cmp.Or(cmp.Compare(b.Sent, a.Sent), strings.Compare(b.Latest, a.Latest), strings.Compare(a.Office, b.Office), strings.Compare(a.Postal, b.Postal), strings.Compare(a.Address, b.Address))
		})
		return all, nil
	})
	if err != nil {
		return err
	}
	page := min(max(1, positiveParam(c, "page")), 100000)
	start := min(len(rows), int(page-1)*20)
	return c.JSON(200, map[string]any{"rows": rows[start:min(start+20, len(rows))], "total": len(rows)})
}
