package main

import (
	"database/sql"
	"slices"
	"strconv"
	"strings"
)

type noteOutcome struct {
	Result string `json:"result"`
	Note   string `json:"note"`
}
type feeInput struct {
	Out     int64            `json:"outbound"`
	Back    int64            `json:"return"`
	Forward int64            `json:"forward"`
	Rule    string           `json:"rule"`
	Manual  map[string]int64 `json:"manual"`
}
type costShare struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Count     int64  `json:"count"`
	Amount    int64  `json:"amount"`
	remainder int64
}
type noteRequest struct {
	Revision       int64        `json:"revision"`
	LetterRevision int          `json:"letter_revision"`
	Outcome        *noteOutcome `json:"outcome"`
	Fees           *feeInput    `json:"fees"`
}

func feeShares(p *letterPool, f feeInput) ([]costShare, error) {
	if !slices.Contains([]string{"equal", "units", "manual"}, f.Rule) {
		return nil, apiError(422, "请选择分摊方式。")
	}
	for _, v := range []int64{f.Out, f.Back, f.Forward} {
		if v < 0 || v > 100000000 {
			return nil, apiError(422, "邮费金额超出范围。")
		}
	}
	amount := f.Out + f.Back + f.Forward
	members := map[int64]int64{}
	var remaining int64
	for _, item := range p.Items {
		remaining += int64(item.Quantity)
	}
	for _, m := range p.Members {
		for _, a := range m.Allocations {
			members[m.ID] += int64(a.Quantity)
			remaining -= int64(a.Quantity)
		}
	}
	shares := []costShare{}
	if remaining > 0 || len(p.Members) == 0 {
		shares = append(shares, costShare{ID: "self", Label: "本人", Count: max(remaining, 1)})
	}
	for _, m := range p.Members {
		if members[m.ID] > 0 {
			shares = append(shares, costShare{ID: strconv.FormatInt(m.ID, 10), Label: m.DisplayName, Count: members[m.ID]})
		}
	}
	if len(shares) == 0 {
		return nil, apiError(422, "尚无分配明细。")
	}
	var total int64
	for _, s := range shares {
		if f.Rule == "units" {
			total += s.Count
		} else {
			total++
		}
	}
	left := amount
	if f.Rule == "manual" && len(f.Manual) != len(shares) {
		return nil, apiError(422, "请填写每个人的分摊金额。")
	}
	for i := range shares {
		s := &shares[i]
		weight := int64(1)
		if f.Rule == "units" {
			weight = s.Count
		}
		s.Amount = amount * weight / total
		s.remainder = amount * weight % total
		if f.Rule == "manual" {
			v, ok := f.Manual[s.ID]
			if !ok || v < 0 || v > amount {
				return nil, apiError(422, "请核对参与人及金额。")
			}
			s.Amount = v
		}
		left -= s.Amount
	}
	if f.Rule == "manual" && left != 0 {
		return nil, apiError(422, "分摊之和必须等于三段邮费合计。")
	}
	// 以分为单位，尾差优先给余数最大的参与人，余数相同按原顺序。
	for ; left > 0; left-- {
		pos := 0
		for j := range shares {
			if shares[j].remainder > shares[pos].remainder {
				pos = j
			}
		}
		shares[pos].Amount++
		shares[pos].remainder = -1
	}
	return shares, nil
}
func letterNotes(c *RequestContext) error {
	id, err := letterID(c, "id")
	if err != nil {
		return err
	}
	if c.User.Demo {
		return apiError(403, "演示访客不可维护信件记录。")
	}
	var in noteRequest
	write := c.R.Method == "PUT"
	if write {
		if err := c.DecodeStrict(&in); err != nil {
			return err
		}
		if (in.Fees == nil) == (in.Outcome == nil) {
			return apiError(422, "请一次保存一类资料。")
		}
	}
	if err = c.Server.ensureJournal(c.Context()); err != nil {
		return err
	}
	type answer map[string]any
	result, err := withLetters(c, write, func(t *letterStore) (answer, error) {
		p, e := t.load(id)
		if e != nil {
			return nil, e
		}
		if p.Letter.RecordKind != "postmark" {
			return nil, apiError(422, "请选择求戳信。")
		}
		if write && p.Letter.Revision != in.LetterRevision {
			return nil, apiError(409, "信件资料已更新，请重新打开。")
		}
		linked, e := t.linkedCosts(id)
		if e != nil {
			return nil, e
		}
		var linkedTotal int64
		for _, part := range linked {
			linkedTotal += part.Amount
		}
		apply := func(tx *sql.Tx) (answer, error) {
			no := p.Letter.LetterNo
			if in.Outcome != nil {
				v := in.Outcome
				v.Note = strings.TrimSpace(v.Note)
				if p.Letter.ReturnedDate == nil || !slices.Contains([]string{"complete", "partial", "unavailable", "declined", ""}, v.Result) || !agentText(v.Note, 240) {
					return nil, apiError(422, "请在回收后核对实际盖戳情况。")
				}
				if !c.Allow("receive_units") {
					return nil, apiError(403, "缺少核收权限。")
				}
				var item any = v
				if v.Result == "" {
					item = nil
				}
				if e = c.journalPut(tx, "outcome", no, in.Revision, item); e != nil {
					return nil, e
				}
			}
			if in.Fees != nil && len(linked) > 0 && in.Fees.Forward != 0 {
				return nil, apiError(409, "已从寄回批次分摊，请刷新后保存，避免重复记账。")
			}
			if in.Fees != nil {
				if _, e = feeShares(p, *in.Fees); e != nil {
					return nil, e
				}
				if in.Fees.Rule != "manual" {
					in.Fees.Manual = nil
				}
				if e = c.journalPut(tx, "fees", no, in.Revision, in.Fees); e != nil {
					return nil, e
				}
			}
			var outcome noteOutcome
			fees := feeInput{Rule: "equal"}
			rev1, e := c.journalGet(tx, "outcome", no, &outcome)
			if e != nil {
				return nil, e
			}
			rev2, e := c.journalGet(tx, "fees", no, &fees)
			if e != nil {
				return nil, e
			}
			oldForward := fees.Forward
			if len(linked) > 0 {
				fees.Forward = 0
			}
			shares, e := feeShares(p, fees)
			stale := e != nil
			if stale {
				fees.Rule = "equal"
				fees.Manual = nil
				shares, _ = feeShares(p, fees)
			}
			return answer{"linked": linked, "linked_total": linkedTotal, "prior_forward": oldForward, "outcome": outcome, "outcome_revision": rev1, "fees": fees, "fee_revision": rev2, "shares": shares, "stale": stale}, nil
		}
		if !c.Server.Demo {
			return apply(t.tx)
		}
		var state answer
		e = c.write(func(tx *sql.Tx) error { var inner error; state, inner = apply(tx); return inner })
		return state, e
	})
	if err != nil {
		return err
	}
	return c.JSON(200, result)
}
