package main

import (
	"database/sql"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

func letterSegment(value *string, label string, required bool) error {
	if err := letterText(value, 32, label, required); err != nil {
		return err
	}
	if strings.ContainsAny(*value, "-/\\?#&<>") || strings.IndexFunc(*value, unicode.IsSpace) >= 0 {
		return apiError(422, label+"不能包含空白、连字符或网址分隔符。")
	}
	return nil
}

func (m *letterPoolEdit) validatePlan(p *letterPool) error {
	f := &m.Plan
	if f.ExpectedSendDate != nil && *f.ExpectedSendDate == "" {
		f.ExpectedSendDate = nil
	}
	if f.ExpectedSendDate != nil && (!letterValidDate(*f.ExpectedSendDate) || *f.ExpectedSendDate < letterValue(p.Letter.ReturnedDate)) {
		return apiError(422, "预计寄回日期无效或早于实际回收日期。")
	}
	if p.NoticeLocked && letterValue(f.ExpectedSendDate) != letterValue(p.ExpectedSendDate) {
		return apiError(409, "已安排回收通知，预计日期已锁定。")
	}
	if f.CodeDate == "" {
		f.CodeDate = p.Plan.CodeDate
	}
	if !letterValidDate(f.CodeDate) {
		return apiError(422, "请填写有效编码日期。")
	}
	if f.StampType == "" {
		f.StampType = p.Plan.StampType
	}
	if err := letterSegment(&f.StampType, "邮戳类型", true); err != nil {
		return err
	}
	if len(p.Units) > 0 && (f.CodeDate != p.Plan.CodeDate || f.StampType != p.Plan.StampType) {
		return apiError(409, "已生成逐件编码，编码日期和邮戳类型不可更改。")
	}
	if err := letterText(&f.ContactWechat, 128, "微信号", false); err != nil {
		return err
	}
	if err := letterText(&f.ContactPhone, 64, "手机号", false); err != nil {
		return err
	}
	if err := letterText(&f.ContactAddress, 2000, "联系地址", false); err != nil {
		return err
	}
	return nil
}

func (m *letterPoolEdit) validateContents(c *RequestContext, p *letterPool) error {
	if p.Locked {
		return apiError(409, "信件已寄出、核收或安排通知，不能再修改种类、数量和归属。")
	}
	if m.Items == nil || m.Members == nil && len(p.Members) > 0 {
		return apiError(422, "请同时核对载体和参与人清单。")
	}
	if len(m.Items) > 50 || len(m.Members) > 100 {
		return apiError(422, "每封信最多 50 种载体明细、100 位参与人。")
	}
	old := map[int64]letterItem{}
	for _, i := range p.Items {
		old[i.ID] = i
	}
	seen := map[[4]string]bool{}
	stamps := map[string]string{}
	total := 0
	for j := range m.Items {
		i := &m.Items[j]
		if i.StampName == "" {
			i.StampName = p.Letter.RequestedPostmark
		}
		if i.MailingMode == "" {
			i.MailingMode = "enclosed"
		}
		if err := letterSegment(&i.Name, "载体类型", true); err != nil {
			return err
		}
		if err := letterText(&i.StampName, 160, "戳名", true); err != nil {
			return err
		}
		if err := letterSegment(&i.StampNumber, "戳号", false); err != nil {
			return err
		}
		if i.MailingMode != "enclosed" && (i.MailingMode != "direct" || !strings.Contains(i.Name, "明信片") && !strings.Contains(i.Name, "信封")) {
			return apiError(422, "仅明信片或信封可设为实寄。")
		}
		if i.Quantity < 1 || i.Quantity > 1000 {
			return apiError(422, "数量须为 1 到 1000 的整数。")
		}
		total += i.Quantity
		key := [4]string{i.StampName, i.StampNumber, i.Name, i.MailingMode}
		if seen[key] {
			return apiError(422, "同一邮戳和载体不能重复添加。")
		}
		seen[key] = true
		if prev, ok := stamps[i.StampName]; ok && prev != i.StampNumber {
			return apiError(422, "同一戳名请使用相同的戳号。")
		}
		stamps[i.StampName] = i.StampNumber
		if i.ID != 0 {
			x, ok := old[i.ID]
			if !ok {
				return apiError(422, "载体编号无效。")
			}
			if i.Name != x.Name || i.StampName != x.StampName || i.StampNumber != x.StampNumber || i.MailingMode != x.MailingMode {
				return apiError(409, "已生成的编码字段不可改名，请删除未寄出的该行后重新添加。")
			}
			if i.Quantity < x.Quantity && !c.Allow("remove_records") {
				return apiError(403, "没有删除逐件记录的权限。")
			}
			delete(old, i.ID)
		}
	}
	if len(old) > 0 && !c.Allow("remove_records") {
		return apiError(403, "没有删除明细的权限。")
	}
	if total > 1000 {
		return apiError(422, "每封求戳信最多 1000 件。")
	}
	if len(stamps) > 1 {
		numbers := map[string]bool{}
		for _, value := range stamps {
			key := strings.ToLower(value)
			if key == "" || numbers[key] {
				return apiError(422, "多个邮戳须为每个戳名填写不同的戳号。")
			}
			numbers[key] = true
		}
	}
	emails := map[string]bool{}
	languages := map[string]string{}
	for _, member := range p.Members {
		languages[member.Email] = member.MailLanguage
	}
	allocated := make([]int, len(m.Items))
	for j := range m.Members {
		member := &m.Members[j]
		member.Email = strings.ToLower(strings.TrimSpace(member.Email))
		if !letterEmail(member.Email) {
			return apiError(422, "请填写有效的参与人邮箱。")
		}
		if emails[member.Email] {
			return apiError(422, "同一封信不能重复添加同一邮箱。")
		}
		emails[member.Email] = true
		if err := letterText(&member.DisplayName, 128, "参与人姓名", true); err != nil {
			return err
		}
		if err := letterText(&member.ReturnAddress, 2000, "回信地址", true); err != nil {
			return err
		}
		if member.MailLanguage == "" {
			member.MailLanguage = languages[member.Email]
		}
		if member.MailLanguage == "" {
			member.MailLanguage = "zh"
		}
		if !letterLanguage(member.MailLanguage) {
			return apiError(422, "邮件语言无效。")
		}
		if len(member.Quantities) != len(m.Items) {
			return apiError(422, "分配数量与载体明细不一致。")
		}
		count := 0
		for k, n := range member.Quantities {
			if n < 0 || n > 1000 {
				return apiError(422, "分配数量须为 0 到 1000 的整数。")
			}
			count += n
			allocated[k] += n
			if allocated[k] > m.Items[k].Quantity {
				return apiError(422, "“"+m.Items[k].Name+"”分配超过总数量。")
			}
		}
		if count == 0 {
			return apiError(422, "每位参与人至少需要一件。")
		}
	}
	return nil
}

func (t *letterStore) writePool(p *letterPool, m letterPoolEdit) error {
	if err := m.validatePlan(p); err != nil {
		return err
	}
	if m.Items != nil || m.Members != nil {
		if err := m.validateContents(t.c, p); err != nil {
			return err
		}
		if err := t.replaceItems(p, m); err != nil {
			return err
		}
	}
	f := m.Plan
	if err := t.upsertPlan("pool_plans", p.Letter.ID, "expected_send_date,code_date,stamp_type,contact_enabled,contact_wechat,contact_phone,contact_address",
		f.ExpectedSendDate, f.CodeDate, f.StampType, f.ContactEnabled, f.ContactWechat, f.ContactPhone, f.ContactAddress); err != nil {
		return err
	}
	// 重新获取数据库生成的编号和归属，杜绝使用表单回传的状态、二维码和账号。
	fresh, err := t.postmark(p.Letter.ID)
	if err != nil {
		return err
	}
	*p = *fresh
	return t.touch(p)
}

func (i letterItem) prefix(plan letterPlan) string {
	prefix := strings.ReplaceAll(plan.CodeDate, "-", "") + "-" + plan.StampType
	if i.StampNumber != "" {
		prefix += "-" + i.StampNumber
	}
	return prefix + "-" + i.Name
}

func (t *letterStore) replaceItems(p *letterPool, m letterPoolEdit) error {
	id := p.Letter.ID
	if err := t.exec("DELETE FROM "+t.table("pool_members")+" WHERE letter_id=?", id); err != nil {
		return err
	}
	counts := map[int64]int{}
	for _, i := range m.Items {
		counts[i.ID] = i.Quantity
	}
	for _, i := range p.Items {
		if counts[i.ID] == 0 {
			if err := t.exec("DELETE FROM "+t.table("pool_items")+" WHERE letter_id=? AND id=?", id, i.ID); err != nil {
				return err
			}
		}
	}
	slots := map[int64][]int64{}
	for _, u := range p.Units {
		n := counts[u.ItemID]
		if n == 0 {
			continue
		}
		if len(slots[u.ItemID]) >= n {
			if err := t.exec("DELETE FROM "+t.table("units")+" WHERE id=? AND letter_id=?", u.ID, id); err != nil {
				return err
			}
		} else {
			slots[u.ItemID] = append(slots[u.ItemID], u.ID)
		}
	}
	for j := range m.Items {
		i := &m.Items[j]
		if i.ID == 0 {
			itemID, err := t.insert("INSERT INTO "+t.table("pool_items")+"(letter_id,name,stamp_name,stamp_number,mailing_mode,quantity) VALUES(?,?,?,?,?,?)", id, i.Name, i.StampName, i.StampNumber, i.MailingMode, i.Quantity)
			if err != nil {
				return err
			}
			i.ID = itemID
		} else {
			if err := t.exec("UPDATE "+t.table("pool_items")+" SET quantity=? WHERE id=? AND letter_id=?", i.Quantity, i.ID, id); err != nil {
				return err
			}
		}
		for len(slots[i.ID]) < i.Quantity {
			uid, err := t.insert("INSERT INTO "+t.table("units")+"(letter_id,item_id,code,public_token) VALUES(?,?,?,?)", id, i.ID, "temporary-"+letterRandom(16), letterRandom(16))
			if err != nil {
				return err
			}
			slots[i.ID] = append(slots[i.ID], uid)
		}
	}
	if err := t.assignCodes(p, m.Items, m.Plan, slots); err != nil {
		return err
	}
	return t.assignMembers(id, m, slots)
}

func (t *letterStore) assignCodes(p *letterPool, items []letterItem, plan letterPlan, slots map[int64][]int64) error {
	groups := map[string][]int64{}
	printed := map[int64]bool{}
	if p.Plan.CodesPrinted {
		for _, u := range p.Units {
			printed[u.ID] = true
		}
	}
	for _, i := range items {
		prefix := i.prefix(plan)
		for _, id := range slots[i.ID] {
			if !printed[id] {
				groups[prefix] = append(groups[prefix], id)
			}
		}
	}
	// 不重排已打印编码。未打印的保留原二维码，按前缀加锁后从全账号最小的空号开始补齐。
	prefixes := []string{}
	for prefix := range groups {
		prefixes = append(prefixes, prefix)
	}
	slices.Sort(prefixes)
	for _, prefix := range prefixes {
		if err := t.exec(t.c.Server.insertIgnore()+t.table("unit_sequences")+"(prefix,next_number) VALUES(?,1)", prefix); err != nil {
			return err
		}
		var n int
		if err := t.one("SELECT next_number FROM "+t.table("unit_sequences")+" WHERE prefix=?"+t.lock(), prefix).Scan(&n); err != nil {
			return err
		}
	}
	if !p.Plan.CodesPrinted && len(p.Units) > 0 {
		for _, u := range p.Units {
			if err := t.exec("UPDATE "+t.table("units")+" SET code=? WHERE id=? AND letter_id=?", "temporary-"+letterRandom(16), u.ID, p.Letter.ID); err != nil {
				return err
			}
		}
	}
	for _, prefix := range prefixes {
		used := map[int]bool{}
		err := t.each("SELECT code FROM "+t.table("units")+" WHERE code LIKE ? ESCAPE '!'", func(rows *sql.Rows) error {
			var code string
			if err := rows.Scan(&code); err != nil {
				return err
			}
			n, err := strconv.Atoi(code[strings.LastIndexByte(code, '-')+1:])
			if err == nil && strings.Count(code, "-") == strings.Count(prefix, "-")+1 {
				used[n] = true
			}
			return nil
		}, letterLike(prefix)+"-%")
		if err != nil {
			return err
		}
		ids := groups[prefix]
		slices.Sort(ids)
		next := 1
		for _, id := range ids {
			for used[next] {
				next++
			}
			if err := t.exec("UPDATE "+t.table("units")+" SET code=? WHERE id=? AND letter_id=?", prefix+"-"+strconv.Itoa(next), id, p.Letter.ID); err != nil {
				return err
			}
			next++
		}
		if err := t.exec("UPDATE "+t.table("unit_sequences")+" SET next_number=? WHERE prefix=?", next, prefix); err != nil {
			return err
		}
	}
	return nil
}

func (t *letterStore) assignMembers(letterID int64, m letterPoolEdit, slots map[int64][]int64) error {
	// 多封信共用参与人身份，按固定顺序获取唯一索引锁，避免反序合寄时相互等待。
	emails := []string{}
	for _, member := range m.Members {
		emails = append(emails, member.Email)
	}
	sort.Strings(emails)
	identities := map[string]string{}
	for _, email := range emails {
		table := t.shared("pool_identities")
		if err := t.exec(t.c.Server.insertIgnore()+table+"(id,email) VALUES(?,?)", letterRandom(16), email); err != nil {
			return err
		}
		var participant string
		if err := t.one("SELECT id FROM "+table+" WHERE LOWER(email)=LOWER(?)", email).Scan(&participant); err != nil {
			return err
		}
		identities[email] = participant
	}
	for _, member := range m.Members {
		memberID, err := t.insert("INSERT INTO "+t.table("pool_members")+"(letter_id,participant_id,email,display_name,return_address,mail_language) VALUES(?,?,?,?,?,?)",
			letterID, identities[member.Email], member.Email, member.DisplayName, member.ReturnAddress, member.MailLanguage)
		if err != nil {
			return err
		}
		for j, count := range member.Quantities {
			if count == 0 {
				continue
			}
			itemID := m.Items[j].ID
			ids := slots[itemID]
			if count > len(ids) {
				return letterConflict()
			}
			for _, unitID := range ids[:count] {
				if err = t.exec("UPDATE "+t.table("units")+" SET member_id=? WHERE id=? AND letter_id=?", memberID, unitID, letterID); err != nil {
					return err
				}
			}
			slots[itemID] = ids[count:]
			if err = t.exec("INSERT INTO "+t.table("pool_allocations")+"(member_id,item_id,quantity) VALUES(?,?,?)", memberID, itemID, count); err != nil {
				return err
			}
		}
	}
	return nil
}
