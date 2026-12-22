package main

import (
	"fmt"
	"slices"
)

func participantReceive(c *RequestContext) error {
	var in struct {
		Owner           string  `json:"owner"`
		Token           string  `json:"token"`
		Batch           bool    `json:"batch"`
		ExpectedBatchNo *string `json:"expected_batch_no"`
		Confirmed       bool    `json:"confirmed"`
	}
	if err := c.Decode(&in); err != nil {
		return err
	}
	if !in.Confirmed {
		return apiError(422, "请明确确认实物已收到。")
	}
	if !letterTokenPattern.MatchString(in.Token) {
		return apiError(422, "二维码无效。")
	}
	identity, err := claimParticipant(c)
	if err != nil {
		return err
	}
	if identity == "" {
		return apiError(403, "请先验证参与邮箱。")
	}
	if in.Owner == "" {
		in.Owner = c.User.ID
	}
	count, err := withLetters(c, true, func(base *letterStore) (int, error) {
		t, err := base.ownerStore(in.Owner)
		if err != nil {
			return 0, err
		}
		column := "u.public_token"
		if in.Batch {
			column = "b.public_token"
		}
		load := func() ([]dispatchUnit, error) {
			return t.dispatchRows(" WHERE "+column+"=? AND m.participant_id=? ORDER BY u.letter_id,u.id", in.Token, identity)
		}
		rows, err := load()
		if err != nil {
			return 0, err
		}
		if len(rows) == 0 {
			return 0, apiError(422, "没有与此二维码匹配的参与记录。")
		}
		if _, err = t.lockDispatchSources(rows); err != nil {
			return 0, err
		}
		current, err := load()
		if err != nil {
			return 0, err
		}
		if len(current) != len(rows) {
			return 0, letterConflict()
		}
		changed := []int64{}
		count := 0
		for j, u := range current {
			if u.ID != rows[j].ID {
				return 0, letterConflict()
			}
			if in.ExpectedBatchNo != nil && *in.ExpectedBatchNo != letterValue(u.BatchNo) {
				return 0, apiError(422, "总包不匹配，请扫描所选批次的二维码。")
			}
			if u.MailingMode == "direct" {
				var sent *string
				if err = t.one("SELECT sent_date FROM "+t.table("letters")+" WHERE id=?", u.LetterID).Scan(&sent); err != nil {
					return 0, err
				}
				if sent == nil || *sent > letterToday() {
					return 0, apiError(422, "此件尚未寄给您。")
				}
			} else if letterValue(u.BatchStatus) != "sent" || u.DispatchDate == nil || *u.DispatchDate > letterToday() {
				return 0, apiError(422, "此件尚未寄给您。")
			}
			if u.RecipientStatus == "received" {
				continue
			}
			if err = t.addEvent(u.ID, "recipient", "received", letterToday(), c.User.ID); err != nil {
				return 0, err
			}
			changed = append(changed, u.LetterID)
			count++
		}
		return count, t.touchDispatchSources(slices.Compact(changed))
	})
	if err != nil {
		return err
	}
	message := fmt.Sprintf("已签收 %d 件。", count)
	if count == 0 {
		message = "已签收，无新增登记。"
	}
	return c.JSON(200, map[string]any{"received": count, "message": message})
}
