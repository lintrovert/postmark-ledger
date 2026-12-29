package main

import (
	"database/sql"
	"encoding/json"
	"slices"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/unit-events", letterEvents)
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			s.Handle(method+" /api/unit-events", letterEvents, "receive_units")
		}
		s.Handle("POST /api/participant-receive", participantReceive)
	})
}

type letterEventInput struct {
	Owner    string `json:"owner"`
	UnitID   int64  `json:"unit_id"`
	EventID  int64  `json:"event_id"`
	Stage    string `json:"stage"`
	Status   string `json:"status"`
	Date     string `json:"event_date"`
	Revision *int   `json:"revision"`
}

type letterEvent struct {
	ID        int64  `json:"id"`
	UnitID    int64  `json:"unit_id"`
	Stage     string `json:"stage"`
	Status    string `json:"status"`
	Date      string `json:"event_date"`
	Actor     string `json:"actor"`
	Deleted   int    `json:"deleted"`
	CreatedAt string `json:"created_at"`
	CanEdit   bool   `json:"can_edit"`
}

type letterAudit struct {
	ID        int64  `json:"id"`
	EventID   int64  `json:"event_id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	OldValue  string `json:"old_value"`
	NewValue  string `json:"new_value"`
	CreatedAt string `json:"created_at"`
}

func letterEvents(c *RequestContext) error {
	method := c.R.Method
	var in letterEventInput
	if method == "GET" {
		id, err := letterID(c, "unit_id")
		if err != nil {
			return err
		}
		in.UnitID, in.Owner = id, c.R.URL.Query().Get("owner")
	} else if err := c.Decode(&in); err != nil {
		return err
	}
	if in.UnitID <= 0 {
		return apiError(422, "请选择实物编码。")
	}
	if in.Owner == "" {
		in.Owner = c.User.ID
	}
	if in.Owner == c.User.ID && !c.Allow("cards") {
		return apiError(403, "没有管理逐件状态的权限。")
	}
	identity := ""
	if in.Owner != c.User.ID && !c.User.Root {
		id, err := claimParticipant(c)
		if err != nil {
			return err
		}
		if id == "" {
			return apiError(403, "请先验证参与邮箱。")
		}
		identity = id
	}
	data, err := withLetters(c, method != "GET", func(base *letterStore) (map[string]any, error) {
		t, err := base.ownerStore(in.Owner)
		if err != nil {
			return nil, err
		}
		if identity != "" {
			var found int
			err = t.one("SELECT 1 FROM "+t.table("units")+" u JOIN "+t.table("pool_members")+" m ON m.id=u.member_id WHERE u.id=? AND m.participant_id=?", in.UnitID, identity).Scan(&found)
			if err == sql.ErrNoRows {
				return nil, apiError(422, "无权读取此件状态。")
			}
			if err != nil {
				return nil, err
			}
		}
		p, _, err := t.byUnit("", "", in.UnitID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(p.Units, func(u letterUnit) bool { return u.ID == in.UnitID })
		if i < 0 {
			return nil, letterConflict()
		}
		u := p.Units[i]
		if identity != "" && (u.MemberID == nil || !slices.ContainsFunc(p.Members, func(m letterMember) bool { return m.ID == *u.MemberID && m.ParticipantID == identity })) {
			return nil, apiError(422, "无权读取此件状态。")
		}
		if method == "GET" {
			return t.eventHistory(c.User, in.UnitID)
		}
		if in.Revision != nil && *in.Revision != p.Letter.Revision {
			return nil, letterConflict()
		}
		if err = t.changeEvent(c.User, method, in, p, u); err != nil {
			return nil, err
		}
		return map[string]any{"updated": true}, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, data)
}

func (t *letterStore) eventHistory(actor User, uid int64) (map[string]any, error) {
	events := []letterEvent{}
	audit := []letterAudit{}
	err := t.each("SELECT id,unit_id,stage,status,event_date,actor,deleted,created_at FROM "+t.table("unit_events")+" WHERE unit_id=? ORDER BY id DESC", func(r *sql.Rows) error {
		var e letterEvent
		if err := r.Scan(&e.ID, &e.UnitID, &e.Stage, &e.Status, &e.Date, &e.Actor, &e.Deleted, &e.CreatedAt); err != nil {
			return err
		}
		e.CanEdit = actor.Root || e.Actor == actor.ID
		events = append(events, e)
		return nil
	}, uid)
	if err != nil {
		return nil, err
	}
	err = t.each("SELECT a.id,a.event_id,a.actor,a.action,a.old_value,a.new_value,a.created_at FROM "+t.table("unit_event_audit")+" a JOIN "+t.table("unit_events")+" e ON a.event_id=e.id WHERE e.unit_id=? ORDER BY a.id DESC", func(r *sql.Rows) error {
		var a letterAudit
		if err := r.Scan(&a.ID, &a.EventID, &a.Actor, &a.Action, &a.OldValue, &a.NewValue, &a.CreatedAt); err != nil {
			return err
		}
		audit = append(audit, a)
		return nil
	}, uid)
	return map[string]any{"events": events, "audit": audit}, err
}

func (t *letterStore) changeEvent(actor User, method string, in letterEventInput, p *letterPool, u letterUnit) error {
	var old letterEvent
	if method == "POST" {
		if in.Stage == "" {
			in.Stage = "origin"
		}
		if in.Date == "" {
			in.Date = letterToday()
		}
	} else {
		err := t.one("SELECT id,unit_id,stage,status,event_date,actor,deleted,created_at FROM "+t.table("unit_events")+" WHERE id=? AND unit_id=?"+t.lock(), in.EventID, in.UnitID).
			Scan(&old.ID, &old.UnitID, &old.Stage, &old.Status, &old.Date, &old.Actor, &old.Deleted, &old.CreatedAt)
		if err == sql.ErrNoRows || err == nil && !actor.Root && old.Actor != actor.ID {
			return apiError(422, "仅状态登记人或系统管理员可修改和撤销。")
		}
		if err != nil {
			return err
		}
		in.Stage = old.Stage
		if in.Date == "" {
			in.Date = old.Date
		}
	}
	if in.Stage != "origin" && in.Stage != "recipient" {
		return apiError(422, "状态阶段无效。")
	}
	if in.Stage == "origin" && actor.ID != t.c.User.ID && !actor.Root {
		return apiError(403, "参与人不能更改原总包核收状态。")
	}
	if method != "DELETE" {
		if !slices.Contains([]string{"received", "lost", "damaged", "resend"}, in.Status) {
			return apiError(422, "状态无效。")
		}
		sent := p.Letter.SentDate
		if in.Stage == "origin" {
			if u.MailingMode == "direct" {
				return apiError(422, "实寄件跳过原总包核收。")
			}
		} else if u.MailingMode != "direct" {
			if letterValue(u.DispatchStatus) != "sent" {
				return apiError(422, "此件尚未寄给参与人。")
			}
			sent = u.DispatchDate
		}
		if !letterValidDate(in.Date) || in.Date > letterToday() || sent == nil || in.Date < *sent {
			return apiError(422, "请先登记寄出，状态日期不能早于寄出或晚于今天。")
		}
	}
	if method == "POST" {
		var previous, day string
		err := t.one("SELECT status,event_date FROM "+t.table("unit_events")+" WHERE unit_id=? AND stage=? AND deleted=0 ORDER BY id DESC LIMIT 1", u.ID, in.Stage).Scan(&previous, &day)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if previous == in.Status && day == in.Date {
			return nil
		}
		if err = t.addEvent(u.ID, in.Stage, in.Status, in.Date, actor.ID); err != nil {
			return err
		}
		if in.Stage == "origin" && p.Letter.ReturnedDate == nil {
			if err = t.exec("UPDATE "+t.table("letters")+" SET returned_date=? WHERE id=?", in.Date, p.Letter.ID); err != nil {
				return err
			}
		}
	} else {
		next := old
		action := "edit"
		if method == "DELETE" {
			next.Deleted = 1
			action = "revoke"
		} else {
			next.Status, next.Date, next.Deleted = in.Status, in.Date, 0
		}
		if next == old {
			return nil
		}
		if err := t.exec("UPDATE "+t.table("unit_events")+" SET status=?,event_date=?,deleted=? WHERE id=?", next.Status, next.Date, next.Deleted, next.ID); err != nil {
			return err
		}
		before, err := json.Marshal(old)
		if err != nil {
			return err
		}
		after, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err = t.exec("INSERT INTO "+t.table("unit_event_audit")+"(event_id,actor,action,old_value,new_value) VALUES(?,?,?,?,?)", old.ID, actor.ID, action, string(before), string(after)); err != nil {
			return err
		}
		if err = t.effectiveEvent(u.ID, in.Stage); err != nil {
			return err
		}
	}
	return t.touchDispatchSources([]int64{p.Letter.ID})
}

func (t *letterStore) addEvent(id int64, stage, status, date, actor string) error {
	eventID, err := t.insert("INSERT INTO "+t.table("unit_events")+"(unit_id,stage,status,event_date,actor) VALUES(?,?,?,?,?)", id, stage, status, date, actor)
	if err != nil {
		return err
	}
	value, err := json.Marshal(map[string]string{"status": status, "date": date})
	if err != nil {
		return err
	}
	if err = t.exec("INSERT INTO "+t.table("unit_event_audit")+"(event_id,actor,action,old_value,new_value) VALUES(?,?,'create','',?)", eventID, actor, string(value)); err != nil {
		return err
	}
	return t.effectiveEvent(id, stage)
}

// 保留历史与审计链，撤销后恢复同一阶段最后一条有效登记。
func (t *letterStore) effectiveEvent(id int64, stage string) error {
	var status, date string
	err := t.one("SELECT status,event_date FROM "+t.table("unit_events")+" WHERE unit_id=? AND stage=? AND deleted=0 ORDER BY id DESC LIMIT 1", id, stage).Scan(&status, &date)
	if err == sql.ErrNoRows {
		status = "pending"
	} else if err != nil {
		return err
	}
	var when *string
	if status == "received" {
		when = &date
	}
	if stage == "origin" {
		return t.exec("UPDATE "+t.table("units")+" SET origin_status=?,received_date=? WHERE id=?", status, when, id)
	}
	if err = t.exec("UPDATE "+t.table("units")+" SET recipient_status=?,delivered_date=? WHERE id=?", status, when, id); err != nil {
		return err
	}
	var batch int64
	err = t.one("SELECT batch_id FROM "+t.table("dispatch_entries")+" WHERE unit_id=?", id).Scan(&batch)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	// 合并总包可能来自多封信，在汇总全部签收状态前串行锁定同一个批次。
	if err = t.one("SELECT id FROM "+t.table("dispatch_batches")+" WHERE id=?"+t.lock(), batch).Scan(&batch); err != nil {
		return err
	}
	var delivered *string
	if err = t.one("SELECT CASE WHEN SUM(CASE WHEN u.recipient_status<>'received' THEN 1 ELSE 0 END)=0 THEN MAX(u.delivered_date) END FROM "+t.table("units")+" u JOIN "+t.table("dispatch_entries")+" e ON e.unit_id=u.id WHERE e.batch_id=?", batch).Scan(&delivered); err != nil {
		return err
	}
	return t.exec("UPDATE "+t.table("dispatch_batches")+" SET delivered_date=? WHERE id=?", delivered, batch)
}
