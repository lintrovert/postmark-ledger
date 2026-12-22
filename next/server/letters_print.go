package main

import (
	"database/sql"
	"slices"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/letter-units-print", printLetterUnits, "cards", "print_labels")
		s.Handle("GET /api/return-print", printDispatch, "cards", "print_labels")
		s.Handle("POST /api/letter-print-mark", freezeLetterCodes, "cards", "print_labels")
		s.Handle("DELETE /api/unit-delete", deleteLetterUnit, "cards", "remove_records")
	})
}

type letterPrintCard struct {
	letterRecord
	RecordNo           string  `json:"record_no"`
	CallSign           string  `json:"call_sign"`
	ReceivedDate       *string `json:"received_date"`
	IncomingReceived   int     `json:"incoming_card_received"`
	IncomingReceivedAt *string `json:"incoming_received_at"`
	Unit               bool    `json:"unit,omitempty"`
	LetterID           int64   `json:"letter_id,omitempty"`
	ReturnBatch        bool    `json:"return_batch,omitempty"`
}

func newLetterCard(r letterRecord) letterPrintCard {
	card := letterPrintCard{letterRecord: r, RecordNo: r.LetterNo, CallSign: r.InstitutionName, ReceivedDate: r.DeliveredDate, IncomingReceivedAt: r.ReturnedDate}
	if r.ReturnedDate != nil {
		card.IncomingReceived = 1
	}
	if r.RecordKind != "postcard" {
		card.NotificationEmail = ""
	}
	if r.RecordKind != "postcard" || r.NotificationStatus == nil {
		status := "none"
		if card.NotificationEmail != "" {
			status = "draft"
		}
		card.NotificationStatus = &status
	}
	return card
}

func printLetterUnits(c *RequestContext) error {
	if c.R.URL.Query().Has("export") && !c.Allow("export_records") {
		return apiError(403, "没有导出权限。")
	}
	id, err := letterID(c, "letter_id")
	if err != nil {
		return err
	}
	cards, err := withLetters(c, false, func(t *letterStore) ([]letterPrintCard, error) {
		p, err := t.postmark(id)
		if err != nil {
			return nil, err
		}
		names := map[int64]string{}
		for _, item := range p.Items {
			names[item.ID] = item.StampName + " / " + item.Name
		}
		cards := []letterPrintCard{}
		for _, u := range p.Units {
			card := newLetterCard(p.Letter)
			card.ID, card.LetterID, card.Unit = u.ID, id, true
			card.RecordNo, card.LetterNo, card.PublicToken, card.CallSign = u.Code, u.Code, u.PublicToken, names[u.ItemID]
			cards = append(cards, card)
		}
		return cards, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"cards": cards, "mail_enabled": false, "sync_error": "逐件标签仅用于打印，不登记寄出或发送邮件。"})
}

func printDispatch(c *RequestContext) error {
	if c.R.URL.Query().Has("export") && !c.Allow("export_records") {
		return apiError(403, "没有导出权限。")
	}
	id, err := letterID(c, "batch_id")
	if err != nil {
		return err
	}
	card, err := withLetters(c, false, func(t *letterStore) (letterPrintCard, error) {
		r := letterRecord{ID: id, letterFields: letterFields{RecordKind: "return"}}
		err := t.one("SELECT batch_no,display_name,return_address,public_token,sent_date,created_at,revision FROM "+t.table("dispatch_batches")+" WHERE id=?", id).
			Scan(&r.LetterNo, &r.InstitutionName, &r.Address, &r.PublicToken, &r.SentDate, &r.CreatedAt, &r.Revision)
		if err == sql.ErrNoRows {
			return letterPrintCard{}, apiError(422, "寄回总包不存在。")
		}
		if err != nil {
			return letterPrintCard{}, err
		}
		if !c.User.Root {
			r.TenantID = c.User.ID
		}
		r.setStatus()
		card := newLetterCard(r)
		card.ReturnBatch = true
		return card, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"cards": []letterPrintCard{card}, "mail_enabled": false, "sync_error": "寄回标签仅用于打印，不登记寄出或发送邮件。"})
}

func freezeLetterCodes(c *RequestContext) error {
	var in struct {
		IDs   []int64 `json:"letter_ids"`
		Units []struct {
			Token string `json:"token"`
			Code  string `json:"code"`
		} `json:"units"`
	}
	if err := c.Decode(&in); err != nil {
		return err
	}
	if len(in.IDs) < 1 || len(in.IDs) > 100 || len(in.Units) > 1000 {
		return apiError(422, "打印清单无效。")
	}
	slices.Sort(in.IDs)
	ids := slices.Compact(in.IDs)
	if ids[0] < 1 {
		return apiError(422, "打印编号无效。")
	}
	_, err := withLetters(c, true, func(t *letterStore) (bool, error) {
		for _, id := range ids {
			var found int64
			err := t.one("SELECT id FROM "+t.table("letters")+" WHERE id=? AND record_kind='postmark'"+t.lock(), id).Scan(&found)
			if err == sql.ErrNoRows {
				return false, apiError(422, "找不到要打印的求戳信。")
			}
			if err != nil {
				return false, err
			}
		}
		for _, unit := range in.Units {
			if !letterTokenPattern.MatchString(unit.Token) || unit.Code == "" {
				return false, apiError(422, "打印明细无效。")
			}
			var id int64
			var code string
			err := t.one("SELECT letter_id,code FROM "+t.table("units")+" WHERE public_token=?", unit.Token).Scan(&id, &code)
			if err == sql.ErrNoRows || err == nil && (code != unit.Code || !slices.Contains(ids, id)) {
				return false, apiError(422, "编码已变化，请重新生成打印预览。")
			}
			if err != nil {
				return false, err
			}
		}
		for _, id := range ids {
			if err := t.upsertPlan("pool_plans", id, "codes_printed", 1); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]bool{"frozen": true})
}

func deleteLetterUnit(c *RequestContext) error {
	var in struct {
		UnitID   int64 `json:"unit_id"`
		Revision int   `json:"revision"`
	}
	if err := c.Decode(&in); err != nil {
		return err
	}
	if in.UnitID < 1 || in.Revision < 1 {
		return apiError(422, "编号或版本无效。")
	}
	updated, err := withLetters(c, true, func(t *letterStore) (*letterPool, error) {
		p, id, err := t.byUnit("", "", in.UnitID)
		if err != nil {
			return nil, err
		}
		if p.Letter.Revision != in.Revision {
			return nil, letterConflict()
		}
		if p.Locked {
			return nil, apiError(409, "信件已寄出、核收或安排通知，不能删除实物编码。")
		}
		var target letterUnit
		slots := map[int64][]int64{}
		for _, u := range p.Units {
			if u.ID == id {
				target = u
				continue
			}
			slots[u.ItemID] = append(slots[u.ItemID], u.ID)
		}
		if err = t.exec("DELETE FROM "+t.table("units")+" WHERE id=? AND letter_id=?", id, p.Letter.ID); err != nil {
			return nil, err
		}
		if target.MemberID != nil {
			if err = t.exec("UPDATE "+t.table("pool_allocations")+" SET quantity=quantity-1 WHERE member_id=? AND item_id=? AND quantity>0", target.MemberID, target.ItemID); err != nil {
				return nil, err
			}
		}
		if len(slots[target.ItemID]) == 0 {
			err = t.exec("DELETE FROM "+t.table("pool_items")+" WHERE id=?", target.ItemID)
		} else {
			err = t.exec("UPDATE "+t.table("pool_items")+" SET quantity=? WHERE id=?", len(slots[target.ItemID]), target.ItemID)
		}
		if err != nil {
			return nil, err
		}
		if err = t.assignCodes(p, p.Items, p.Plan, slots); err != nil {
			return nil, err
		}
		fresh, err := t.postmark(p.Letter.ID)
		if err != nil {
			return nil, err
		}
		if err = t.touch(fresh); err != nil {
			return nil, err
		}
		return fresh, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, updated)
}
