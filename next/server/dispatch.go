package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/dispatch", getDispatch, "cards")
		s.Handle("POST /api/dispatch", createDispatch, "cards", "manage_records")
		s.Handle("PUT /api/dispatch", updateDispatch, "cards")
	})
}

type dispatchUnit struct {
	ID               int64   `json:"id"`
	Code             string  `json:"code"`
	PublicToken      string  `json:"public_token"`
	ReceivedDate     *string `json:"received_date"`
	OriginStatus     string  `json:"origin_status"`
	RecipientStatus  string  `json:"recipient_status"`
	LetterID         int64   `json:"letter_id"`
	ParticipantID    string  `json:"participant_id"`
	Email            string  `json:"email"`
	DisplayName      string  `json:"display_name"`
	ReturnAddress    string  `json:"return_address"`
	LetterNo         string  `json:"letter_no"`
	ReturnedDate     *string `json:"returned_date"`
	LetterRevision   int     `json:"letter_revision"`
	Name             string  `json:"name"`
	StampName        string  `json:"stamp_name"`
	StampNumber      string  `json:"stamp_number"`
	MailingMode      string  `json:"mailing_mode"`
	ExpectedSendDate *string `json:"expected_send_date"`
	InventoryClosed  bool    `json:"inventory_closed"`
	BatchID          *int64  `json:"batch_id"`
	BatchNo          *string `json:"batch_no"`
	BatchToken       *string `json:"batch_token"`
	BatchStatus      *string `json:"batch_status"`
	DispatchDate     *string `json:"dispatch_date"`
	BatchRevision    *int    `json:"batch_revision"`
	TrackingNumber   *string `json:"tracking_number"`
	BatchAddress     *string `json:"batch_address"`
	State            string  `json:"state"`
	UserID           string  `json:"user_id"`
	Owner            string  `json:"owner"`
	Quantity         int     `json:"quantity"`
	CanBatch         bool    `json:"can_batch"`
}

const dispatchState = `CASE WHEN i.mailing_mode='direct' THEN 'direct' WHEN b.status='sent' THEN 'sent'
    WHEN b.id IS NOT NULL THEN 'batched' WHEN u.origin_status='received' THEN 'ready'
    WHEN u.origin_status='pending' AND p.inventory_closed=1 THEN 'missing'
    WHEN u.origin_status='pending' THEN 'waiting' ELSE u.origin_status END`

func (t *letterStore) dispatchFrom() string {
	return " FROM " + t.table("units") + " u JOIN " + t.table("pool_members") + " m ON m.id=u.member_id AND m.letter_id=u.letter_id JOIN " +
		t.table("pool_items") + " i ON i.id=u.item_id AND i.letter_id=u.letter_id JOIN " + t.table("letters") + " l ON l.id=u.letter_id LEFT JOIN " +
		t.table("pool_plans") + " p ON p.letter_id=l.id LEFT JOIN " + t.table("dispatch_entries") + " e ON e.unit_id=u.id LEFT JOIN " + t.table("dispatch_batches") + " b ON b.id=e.batch_id"
}

func (t *letterStore) dispatchRows(filter string, args ...any) ([]dispatchUnit, error) {
	columns := `SELECT u.id,u.code,u.public_token,u.received_date,u.origin_status,u.recipient_status,u.letter_id,
        m.participant_id,m.email,m.display_name,m.return_address,l.letter_no,l.returned_date,l.revision,
        i.name,i.stamp_name,i.stamp_number,i.mailing_mode,p.expected_send_date,COALESCE(p.inventory_closed,0),
        b.id,b.batch_no,b.public_token,b.status,b.sent_date,b.revision,b.tracking_number,b.return_address,`
	units := []dispatchUnit{}
	err := t.each(columns+dispatchState+t.dispatchFrom()+filter, func(rows *sql.Rows) error {
		var u dispatchUnit
		if err := rows.Scan(&u.ID, &u.Code, &u.PublicToken, &u.ReceivedDate, &u.OriginStatus, &u.RecipientStatus, &u.LetterID,
			&u.ParticipantID, &u.Email, &u.DisplayName, &u.ReturnAddress, &u.LetterNo, &u.ReturnedDate, &u.LetterRevision,
			&u.Name, &u.StampName, &u.StampNumber, &u.MailingMode, &u.ExpectedSendDate, &u.InventoryClosed, &u.BatchID,
			&u.BatchNo, &u.BatchToken, &u.BatchStatus, &u.DispatchDate, &u.BatchRevision, &u.TrackingNumber, &u.BatchAddress, &u.State); err != nil {
			return err
		}
		u.UserID = "P-" + u.ParticipantID
		u.Owner = t.c.User.ID
		u.Quantity = 1
		u.CanBatch = u.State == "ready" && u.MailingMode == "enclosed" && u.ReceivedDate != nil
		units = append(units, u)
		return nil
	}, args...)
	return units, err
}

type dispatchPlan struct {
	Total     int      `json:"total"`
	Batches   int      `json:"batches"`
	Addresses []string `json:"addresses"`
	Digest    string   `json:"digest"`
}

func dispatchPreview(rows []dispatchUnit) dispatchPlan {
	plan := dispatchPlan{Total: len(rows), Batches: (len(rows) + 99) / 100, Addresses: []string{}}
	seen := map[string]bool{}
	digest := sha256.New()
	enc := json.NewEncoder(digest)
	for _, u := range rows {
		if !seen[u.ReturnAddress] {
			plan.Addresses = append(plan.Addresses, u.ReturnAddress)
			seen[u.ReturnAddress] = true
		}
		_ = enc.Encode([]any{u.ID, u.LetterID, u.LetterRevision, u.ParticipantID, u.DisplayName, u.Email, u.ReturnAddress})
	}
	plan.Digest = hex.EncodeToString(digest.Sum(nil))
	return plan
}

type dispatchEdit struct {
	Action        string `json:"action"`
	Participant   string `json:"participant"`
	ReturnAddress string `json:"return_address"`
	Digest        string `json:"digest"`
	Units         []struct {
		ID       int64 `json:"id"`
		Revision int   `json:"revision"`
	} `json:"units"`
	Revision       int    `json:"revision"`
	SentDate       string `json:"sent_date"`
	Carrier        string `json:"carrier"`
	TrackingNumber string `json:"tracking_number"`
}

func (t *letterStore) dispatchReady(participant string, limit bool) ([]dispatchUnit, error) {
	if !letterTokenPattern.MatchString(participant) {
		return nil, apiError(422, "请选择参与人。")
	}
	filter := " WHERE m.participant_id=? AND (" + dispatchState + ")='ready' ORDER BY u.letter_id,u.id"
	if limit {
		filter += " LIMIT 101"
	}
	return t.dispatchRows(filter, participant)
}

func (t *letterStore) lockDispatchSources(rows []dispatchUnit) ([]int64, error) {
	if len(rows) == 0 {
		return nil, apiError(409, "待寄件已变更，请刷新核对。")
	}
	ids := []int64{}
	for _, u := range rows {
		ids = append(ids, u.LetterID)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, id := range ids {
		var found int64
		err := t.one("SELECT id FROM "+t.table("letters")+" WHERE id=? AND record_kind='postmark'"+t.lock(), id).Scan(&found)
		if err == sql.ErrNoRows {
			return nil, letterConflict()
		}
		if err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func (t *letterStore) touchDispatchSources(ids []int64) error {
	for _, id := range ids {
		p, err := t.postmark(id)
		if err != nil {
			return err
		}
		if err = t.touch(p); err != nil {
			return err
		}
	}
	return nil
}

func createDispatch(c *RequestContext) error {
	var in dispatchEdit
	if err := c.Decode(&in); err != nil {
		return err
	}
	if err := letterText(&in.ReturnAddress, 2000, "本批回信地址", true); err != nil {
		return err
	}
	data, err := withLetters(c, true, func(t *letterStore) (map[string]any, error) {
		multi := in.Action == "pack_all"
		if in.Action != "" && !multi && in.Action != "create" {
			return nil, apiError(422, "装包操作无效。")
		}
		ids := []any{}
		revisions := map[int64]int{}
		if !multi {
			if len(in.Units) < 1 || len(in.Units) > 100 {
				return nil, apiError(422, "每批请选择同一用户的 1 至 100 件待寄物品。")
			}
			for _, u := range in.Units {
				if u.ID <= 0 || u.Revision <= 0 || revisions[u.ID] != 0 {
					return nil, apiError(422, "明细编号或版本无效。")
				}
				ids = append(ids, u.ID)
				revisions[u.ID] = u.Revision
			}
		} else if len(in.Digest) != 64 {
			return nil, apiError(422, "请重新核对待寄件。")
		}
		load := func() ([]dispatchUnit, error) {
			if multi {
				return t.dispatchReady(in.Participant, false)
			}
			return t.dispatchRows(" WHERE u.id IN (?"+strings.Repeat(",?", len(ids)-1)+") ORDER BY u.letter_id,u.id", ids...)
		}
		first, err := load()
		if err != nil {
			return nil, err
		}
		sources, err := t.lockDispatchSources(first)
		if err != nil {
			return nil, err
		}
		// 所有来源按主键顺序加锁后重新查验，避免新到的待寄物品被混入用户已确认的清单。
		rows, err := load()
		if err != nil {
			return nil, err
		}
		preview := dispatchPreview(rows)
		if len(rows) == 0 || preview.Digest != dispatchPreview(first).Digest || multi && preview.Digest != in.Digest || !multi && len(rows) != len(ids) {
			return nil, letterConflict()
		}
		for _, u := range rows {
			if u.ParticipantID != rows[0].ParticipantID {
				return nil, apiError(422, "只能把同一参与人的物品合并寄出。")
			}
			if !multi && u.LetterRevision != revisions[u.ID] {
				return nil, letterConflict()
			}
			if !u.CanBatch {
				return nil, apiError(409, "只能安排已核收且未装入其他批次的实物。")
			}
		}
		result := map[string]any{"count": len(rows), "batch_count": preview.Batches}
		for chunk := range slices.Chunk(rows, 100) {
			no := "RT-" + letterNow().Format("20060102") + "-" + strings.ToUpper(letterRandom(4))
			u := chunk[0]
			id, err := t.insert("INSERT INTO "+t.table("dispatch_batches")+"(batch_no,participant_id,display_name,email,return_address,public_token) VALUES(?,?,?,?,?,?)", no, u.ParticipantID, u.DisplayName, u.Email, in.ReturnAddress, letterRandom(16))
			if err != nil {
				return nil, err
			}
			for _, row := range chunk {
				if err = t.exec("INSERT INTO "+t.table("dispatch_entries")+"(unit_id,batch_id) VALUES(?,?)", row.ID, id); err != nil {
					return nil, err
				}
			}
			if !multi {
				result["id"], result["batch_no"] = id, no
			}
		}
		if err = t.touchDispatchSources(sources); err != nil {
			return nil, err
		}
		return result, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(201, data)
}

func updateDispatch(c *RequestContext) error {
	id, err := letterID(c, "id")
	if err != nil {
		return err
	}
	var in dispatchEdit
	if err = c.Decode(&in); err != nil {
		return err
	}
	if in.Action != "cancel" && in.Action != "send" {
		return apiError(422, "批次操作无效。")
	}
	if in.Action == "send" && !c.Allow("send_parcels") || in.Action == "cancel" && !c.Allow("remove_records") {
		return apiError(403, "没有此批次的操作权限。")
	}
	if in.Action == "cancel" && !c.Server.Demo {
		if err = c.Server.ensureJournal(c.Context()); err != nil {
			return err
		}
	}
	_, err = withLetters(c, true, func(t *letterStore) (bool, error) {
		rows, err := t.dispatchRows(" WHERE b.id=? ORDER BY u.letter_id,u.id", id)
		if err != nil {
			return false, err
		}
		sources, err := t.lockDispatchSources(rows)
		if err != nil {
			return false, err
		}
		var revision int
		var status string
		err = t.one("SELECT revision,status FROM "+t.table("dispatch_batches")+" WHERE id=?"+t.lock(), id).Scan(&revision, &status)
		if err == sql.ErrNoRows || err == nil && (in.Revision != revision || status != "draft") {
			return false, apiError(409, "批次已更新或已寄出，请重新核对。")
		}
		if err != nil {
			return false, err
		}
		if in.Action == "cancel" {
			if err = t.exec("DELETE FROM postmark_journal WHERE owner=? AND install_version=? AND kind='batch_cost' AND item_key=(SELECT batch_no FROM "+t.table("dispatch_batches")+" WHERE id=?)", c.User.ID, c.User.install, id); err != nil {
				return false, err
			}
			err = t.exec("DELETE FROM "+t.table("dispatch_batches")+" WHERE id=?", id)
		} else {
			if !letterValidDate(in.SentDate) || in.SentDate > letterToday() {
				return false, apiError(422, "请填写不晚于今天的实际寄出日期。")
			}
			if in.Carrier == "" {
				in.Carrier = "china-post"
			}
			if err := letterText(&in.TrackingNumber, 128, "寄回单号", false); err != nil {
				return false, err
			}
			if !letterCarrier(in.Carrier) || in.Carrier != "china-post" && in.TrackingNumber == "" {
				return false, apiError(422, "请核对物流公司和寄回单号。")
			}
			current, err := t.dispatchRows(" WHERE b.id=? ORDER BY u.letter_id,u.id", id)
			if err != nil {
				return false, err
			}
			if len(current) != len(rows) {
				return false, letterConflict()
			}
			for j, u := range current {
				if u.ID != rows[j].ID || u.MailingMode != "enclosed" || u.OriginStatus != "received" || u.ReceivedDate == nil {
					return false, apiError(409, "批次内物品核收状态已变化，请取消批次重新核对。")
				}
				if *u.ReceivedDate > in.SentDate {
					return false, apiError(422, "寄回日期不能早于实物核收日期。")
				}
			}
			if err = t.exec("DELETE FROM "+t.table("batch_tracking")+" WHERE batch_id=?", id); err != nil {
				return false, err
			}
			if err = t.exec("UPDATE "+t.table("dispatch_batches")+" SET status='sent',sent_date=?,tracking_number=?,carrier=?,revision=revision+1 WHERE id=?", in.SentDate, in.TrackingNumber, in.Carrier, id); err != nil {
				return false, err
			}
		}
		if err != nil {
			return false, err
		}
		return true, t.touchDispatchSources(sources)
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]bool{"updated": true})
}
