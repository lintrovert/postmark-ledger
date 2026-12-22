package main

import (
	"database/sql"
	"errors"
	"unicode/utf8"
)

type letterReceipt struct {
	Revision     *int    `json:"revision"`
	Token        string  `json:"token"`
	Code         string  `json:"code"`
	Package      bool    `json:"package"`
	Confirmed    bool    `json:"confirmed"`
	Finish       bool    `json:"finish"`
	UnitIDs      []int64 `json:"unit_ids"`
	ReceivedDate string  `json:"received_date"`
	ReturnedDate string  `json:"returned_date"`
}

func (t *letterStore) byToken(token string) (*letterPool, error) {
	if !letterTokenPattern.MatchString(token) {
		return nil, apiError(422, "总包二维码无效。")
	}
	var id int64
	err := t.one("SELECT id FROM "+t.table("letters")+" WHERE public_token=? AND record_kind='postmark'"+t.lock(), token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apiError(404, "本账号下没有这封求戳信。")
	}
	if err != nil {
		return nil, err
	}
	return t.postmark(id)
}

func (t *letterStore) byUnit(token, code string, unitID int64) (*letterPool, int64, error) {
	var id, uid int64
	var field string
	var key any
	switch {
	case unitID > 0:
		field, key = "id", unitID
	case letterTokenPattern.MatchString(token):
		field, key = "public_token", token
	case token == "" && code != "" && utf8.RuneCountInString(code) <= 200:
		field, key = "code", code
	default:
		return nil, 0, apiError(422, "请扫描单件二维码或输入完整编码。")
	}
	err := t.one("SELECT letter_id,id FROM "+t.table("units")+" WHERE "+field+"=?", key).Scan(&id, &uid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, apiError(422, "本账号下未找到此件。")
	}
	if err != nil {
		return nil, 0, err
	}
	p, err := t.postmark(id)
	if err != nil {
		return nil, 0, err
	}
	// 初次查找与锁住整封信之间，单件可能已经被删除或重新编码。
	for _, u := range p.Units {
		if u.ID == uid && (token == "" || token == u.PublicToken) && (code == "" || code == u.Code) {
			return p, uid, nil
		}
	}
	return nil, 0, letterConflict()
}

func receiveLetter(c *RequestContext) error {
	var in letterReceipt
	write := c.R.Method == "POST"
	if write {
		if err := c.Decode(&in); err != nil {
			return err
		}
	}
	r, err := withLetters(c, write, func(t *letterStore) (letterRecord, error) {
		p, err := t.byToken(c.R.URL.Query().Get("token"))
		if err != nil {
			return letterRecord{}, err
		}
		if !write {
			return p.Letter, nil
		}
		if in.Revision == nil || *in.Revision != p.Letter.Revision {
			return letterRecord{}, letterConflict()
		}
		if p.Plan.InventoryClosed && p.Letter.ReturnedDate != nil {
			return p.Letter, nil
		}
		if p.Letter.ReturnedDate == nil {
			if !letterValidDate(in.ReturnedDate) || p.Letter.SentDate == nil || in.ReturnedDate < *p.Letter.SentDate || in.ReturnedDate > letterToday() {
				return letterRecord{}, apiError(422, "请先登记寄出，并填写有效回收日期。")
			}
			for _, u := range p.Units {
				if letterValue(u.ReceivedDate) > in.ReturnedDate {
					return letterRecord{}, apiError(422, "整封回收日期不能早于已核收件的日期。")
				}
			}
			p.Letter.ReturnedDate = &in.ReturnedDate
		}
		if err = t.closeInventory(p); err != nil {
			return letterRecord{}, err
		}
		if err = t.touch(p); err != nil {
			return letterRecord{}, err
		}
		return p.Letter, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, r)
}

func receiveUnits(c *RequestContext) error {
	var in letterReceipt
	write := c.R.Method == "POST"
	if write {
		if err := c.Decode(&in); err != nil {
			return err
		}
		if !in.Confirmed {
			return apiError(422, "请通过内部核收工具确认收到。")
		}
		if in.ReceivedDate == "" {
			in.ReceivedDate = letterToday()
		}
	} else {
		q := c.R.URL.Query()
		in.Token, in.Code, in.Package = q.Get("token"), q.Get("code"), q.Get("package") == "1"
	}
	p, err := withLetters(c, write, func(t *letterStore) (*letterPool, error) {
		var p *letterPool
		var err error
		if in.Package {
			p, err = t.byToken(in.Token)
		} else {
			var uid int64
			p, uid, err = t.byUnit(in.Token, in.Code, 0)
			in.UnitIDs = []int64{uid}
		}
		if err != nil {
			return nil, err
		}
		if write {
			if in.Revision != nil && *in.Revision != p.Letter.Revision {
				return nil, letterConflict()
			}
			if err = t.receive(p, in); err != nil {
				return nil, err
			}
		}
		return p, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, p)
}

func (t *letterStore) closeInventory(p *letterPool) error {
	p.Plan.InventoryClosed = true
	return t.upsertPlan("pool_plans", p.Letter.ID, "inventory_closed", 1)
}

func (t *letterStore) receive(p *letterPool, in letterReceipt) error {
	if !in.Confirmed || len(in.UnitIDs) > 1000 {
		return apiError(422, "请重新核对核收清单。")
	}
	if !letterValidDate(in.ReceivedDate) || p.Letter.SentDate == nil || in.ReceivedDate < *p.Letter.SentDate || in.ReceivedDate > letterToday() {
		return apiError(422, "请先登记寄出，妥收日期不能早于寄出或晚于今天。")
	}
	index := map[int64]*letterUnit{}
	for j := range p.Units {
		index[p.Units[j].ID] = &p.Units[j]
	}
	for _, id := range in.UnitIDs {
		u := index[id]
		if u == nil {
			return apiError(422, "所选实物与总包不匹配。")
		}
		if u.MailingMode == "direct" {
			return apiError(422, "实寄件由参与人直接签收，不计入总包核收。")
		}
	}
	changed := false
	if p.Letter.ReturnedDate == nil {
		p.Letter.ReturnedDate = &in.ReceivedDate
		changed = true
	}
	for _, id := range in.UnitIDs {
		u := index[id]
		if u.OriginStatus == "received" {
			continue
		}
		if err := t.addEvent(id, "origin", "received", in.ReceivedDate, t.c.User.ID); err != nil {
			return err
		}
		u.OriginStatus = "received"
		u.ReceivedDate = &in.ReceivedDate
		changed = true
	}
	if in.Finish && !p.Plan.InventoryClosed {
		if err := t.closeInventory(p); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		return t.touch(p)
	}
	return nil
}
