package main

import (
	"database/sql"
	"slices"
)

func (t *letterStore) editParticipant(identity string, in participantEdit) error {
	if in.Address == nil && len(in.Quantities) == 0 {
		return apiError(422, "请填写回邮地址或数量。")
	}
	var permitted int
	err := t.one("SELECT 1 FROM "+t.shared("pool_shares")+" WHERE owner=? AND letter_id=? AND participant_id=?", in.Owner, in.LetterID, identity).Scan(&permitted)
	if err == sql.ErrNoRows {
		return apiError(422, "没有此参与记录。")
	}
	if err != nil {
		return err
	}
	source, err := t.ownerStore(in.Owner)
	if err != nil {
		return err
	}
	p, err := source.postmark(in.LetterID)
	if err != nil {
		return err
	}
	if p.Letter.Revision != in.Revision {
		return letterConflict()
	}
	index := slices.IndexFunc(p.Members, func(m letterMember) bool { return m.ParticipantID == identity })
	if index < 0 {
		return apiError(422, "参与记录已移除。")
	}
	member := &p.Members[index]
	for _, u := range p.Units {
		if u.MemberID == nil || *u.MemberID != member.ID {
			continue
		}
		if letterValue(u.DispatchStatus) == "sent" || u.MailingMode == "direct" && p.Letter.SentDate != nil {
			return apiError(409, "已有物品寄给您，参与信息已锁定。")
		}
	}
	if in.Quantities != nil {
		if p.Locked {
			return apiError(409, "信件已寄出或开始核收，不能修改数量。")
		}
		seen := map[int64]bool{}
		for _, change := range in.Quantities {
			if seen[change.ItemID] || change.Quantity == nil || *change.Quantity < 0 || *change.Quantity > 1000 || !slices.ContainsFunc(p.Items, func(i letterItem) bool { return i.ID == change.ItemID }) {
				return apiError(422, "请检查载体编号和分配数量。")
			}
			seen[change.ItemID] = true
			if err := source.reallocate(p, member.ID, change.ItemID, *change.Quantity); err != nil {
				return err
			}
		}
	}
	if in.Address != nil {
		if err = letterText(in.Address, 2000, "回邮地址", true); err != nil {
			return err
		}
		member.ReturnAddress = *in.Address
		if err = source.exec("UPDATE "+source.table("pool_members")+" SET return_address=? WHERE id=?", member.ReturnAddress, member.ID); err != nil {
			return err
		}
		// 已装包但未寄出的批次有独立的地址快照，也要更新其版本。
		if err = source.exec("UPDATE "+source.table("dispatch_batches")+" SET return_address=?,revision=revision+1 WHERE status='draft' AND participant_id=? AND id IN (SELECT e.batch_id FROM "+source.table("dispatch_entries")+" e JOIN "+source.table("units")+" u ON u.id=e.unit_id WHERE u.member_id=?)",
			member.ReturnAddress, identity, member.ID); err != nil {
			return err
		}
	}
	return source.touch(p)
}

func (t *letterStore) reallocate(p *letterPool, memberID, itemID int64, count int) error {
	owned, free := []*letterUnit{}, []*letterUnit{}
	for j := range p.Units {
		u := &p.Units[j]
		if u.ItemID != itemID {
			continue
		}
		if u.MemberID == nil {
			free = append(free, u)
		} else if *u.MemberID == memberID {
			owned = append(owned, u)
		}
	}
	if count > len(owned)+len(free) {
		return apiError(422, "可分配数量不足，不能占用其他参与人的物品。")
	}
	var assigned *int64
	var change []*letterUnit
	if count < len(owned) {
		change = owned[count:]
	} else {
		assigned = &memberID
		change = free[:count-len(owned)]
	}
	for _, u := range change {
		if err := t.exec("UPDATE "+t.table("units")+" SET member_id=? WHERE id=? AND letter_id=?", assigned, u.ID, p.Letter.ID); err != nil {
			return err
		}
		u.MemberID = assigned
	}
	if err := t.exec("DELETE FROM "+t.table("pool_allocations")+" WHERE member_id=? AND item_id=?", memberID, itemID); err != nil {
		return err
	}
	if count > 0 {
		return t.exec("INSERT INTO "+t.table("pool_allocations")+"(member_id,item_id,quantity) VALUES(?,?,?)", memberID, itemID, count)
	}
	return nil
}
