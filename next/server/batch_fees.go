package main

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/batch-fees", batchFees, "cards", "manage_records")
		s.Handle("PUT /api/batch-fees", batchFees, "cards", "manage_records")
	})
}

type batchSplit struct {
	ID       int64  `json:"id"`
	Number   string `json:"number"`
	MemberID int64  `json:"member_id"`
	Count    int64  `json:"count"`
	Amount   int64  `json:"amount"`
}
type dispatchCost struct {
	Total int64        `json:"total"`
	Rule  string       `json:"rule"`
	Parts []batchSplit `json:"parts"`
}
type linkedCost struct {
	Batch  string `json:"batch_no"`
	Member string `json:"member_id"`
	Amount int64  `json:"amount"`
}

func splitBatch(parts []batchSplit, rule string, total int64, manual map[string]int64) error {
	if total < 0 || total > 100000000 || len(parts) < 1 || len(parts) > 100 || !slices.Contains([]string{"units", "equal", "manual"}, rule) {
		return apiError(422, "请核对邮费、来源信件和分摊方式。")
	}
	if rule == "manual" && len(manual) != len(parts) {
		return apiError(422, "请填写所有来源信件的分摊金额。")
	}
	var weight int64
	for _, p := range parts {
		if p.Count < 1 || p.Count > 100 {
			return apiError(422, "批次件数无效。")
		}
		if rule == "units" {
			weight += p.Count
		} else {
			weight++
		}
	}
	remain := total
	remainders := make([]int64, len(parts))
	for i, p := range parts {
		if rule == "manual" {
			value, ok := manual[strconv.FormatInt(p.ID, 10)]
			if !ok || value < 0 || value > total {
				return apiError(422, "请核对各封信金额。")
			}
			parts[i].Amount = value
		} else {
			raw := total
			if rule == "units" {
				raw *= p.Count
			}
			parts[i].Amount = raw / weight
			remainders[i] = raw % weight
		}
		remain -= parts[i].Amount
	}
	if rule == "manual" && remain != 0 {
		return apiError(422, "各封信的分摊金额与批次总额不一致。")
	}
	for ; remain > 0; remain-- {
		i := slices.Index(remainders, slices.Max(remainders))
		parts[i].Amount++
		remainders[i] = -1
	}
	return nil
}
func batchFees(c *RequestContext) error {
	if c.User.Demo {
		return apiError(403, "只读账号不可操作。")
	}
	id, err := letterID(c, "id")
	if err != nil {
		return err
	}
	if !c.Server.Demo {
		if err = c.Server.ensureJournal(c.Context()); err != nil {
			return err
		}
	}
	var input struct {
		Revision      int64            `json:"revision"`
		BatchRevision int              `json:"batch_revision"`
		Total         int64            `json:"total"`
		Rule          string           `json:"rule"`
		Manual        map[string]int64 `json:"manual"`
		Clear         bool             `json:"clear"`
	}
	write := c.R.Method == "PUT"
	if write {
		if err = c.DecodeStrict(&input); err != nil {
			return err
		}
	}
	state, err := withLetters(c, write, func(t *letterStore) (map[string]any, error) {
		var no string
		var revision int
		err := t.one("SELECT batch_no,revision FROM "+t.table("dispatch_batches")+" WHERE id=?"+t.lock(), id).Scan(&no, &revision)
		if err == sql.ErrNoRows {
			return nil, apiError(404, "未找到这个寄回批次。")
		}
		if err != nil {
			return nil, err
		}
		cost := dispatchCost{Rule: "units"}
		rev, err := c.journalGet(t.tx, "batch_cost", no, &cost)
		if err != nil {
			return nil, err
		}
		if write && (input.Revision != rev || input.BatchRevision != revision) {
			return nil, letterConflict()
		}
		cost.Parts = nil
		err = t.each("SELECT l.id,l.letter_no,u.member_id,COUNT(*)"+t.dispatchFrom()+" WHERE b.id=? GROUP BY l.id,l.letter_no,u.member_id ORDER BY l.id,u.member_id", func(r *sql.Rows) error {
			var p batchSplit
			if e := r.Scan(&p.ID, &p.Number, &p.MemberID, &p.Count); e != nil {
				return e
			}
			cost.Parts = append(cost.Parts, p)
			return nil
		}, id)
		if err != nil {
			return nil, err
		}
		if write {
			if input.Clear {
				if rev <= 0 {
					return nil, letterConflict()
				}
				if err = c.journalPut(t.tx, "batch_cost", no, rev, nil); err != nil {
					return nil, err
				}
				cost.Total = 0
				cost.Rule = "units"
				rev = 0
			} else {
				cost.Total = input.Total
				cost.Rule = input.Rule
				if err = splitBatch(cost.Parts, cost.Rule, cost.Total, input.Manual); err != nil {
					return nil, err
				}
				if err = c.journalPut(t.tx, "batch_cost", no, rev, cost); err != nil {
					return nil, err
				}
				rev++
			}
		} else if rev > 0 {
			var saved dispatchCost
			if _, err = c.journalGet(t.tx, "batch_cost", no, &saved); err != nil {
				return nil, err
			}
			if len(saved.Parts) != len(cost.Parts) {
				return nil, letterConflict()
			}
			for i, p := range saved.Parts {
				if p.ID != cost.Parts[i].ID || p.MemberID != cost.Parts[i].MemberID || p.Count != cost.Parts[i].Count {
					return nil, letterConflict()
				}
			}
			cost = saved
		}
		return map[string]any{"revision": rev, "batch_revision": revision, "batch_no": no, "cost": cost}, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, state)
}
func (t *letterStore) linkedCosts(letterID int64) ([]linkedCost, error) {
	list := []linkedCost{}
	sqlText := "SELECT DISTINCT b.batch_no,j.body FROM " + t.table("dispatch_batches") + " b JOIN " + t.table("dispatch_entries") + " e ON e.batch_id=b.id JOIN " + t.table("units") + " u ON u.id=e.unit_id JOIN postmark_journal j ON j.item_key=b.batch_no WHERE u.letter_id=? AND j.owner=? AND j.install_version=? AND j.kind='batch_cost' ORDER BY b.batch_no"
	err := t.each(sqlText, func(r *sql.Rows) error {
		var no, body string
		if e := r.Scan(&no, &body); e != nil {
			return e
		}
		var v dispatchCost
		if e := json.Unmarshal([]byte(body), &v); e != nil {
			return e
		}
		for _, p := range v.Parts {
			if p.ID == letterID {
				list = append(list, linkedCost{no, strconv.FormatInt(p.MemberID, 10), p.Amount})
			}
		}
		return nil
	}, letterID, t.c.User.ID, t.c.User.install)
	return list, err
}
