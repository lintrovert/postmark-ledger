package main

import (
	"encoding/json"
	"strings"
)

type letterPlan struct {
	LetterID         int64   `json:"letter_id"`
	ExpectedSendDate *string `json:"expected_send_date"`
	CodeDate         string  `json:"code_date"`
	StampType        string  `json:"stamp_type"`
	StampNumber      string  `json:"stamp_number"`
	ContactEnabled   bool    `json:"contact_enabled"`
	ContactWechat    string  `json:"contact_wechat"`
	ContactPhone     string  `json:"contact_phone"`
	ContactAddress   string  `json:"contact_address"`
	InventoryClosed  bool    `json:"inventory_closed"`
	CodesPrinted     bool    `json:"codes_printed"`
}

type letterItem struct {
	ID               int64  `json:"id"`
	LetterID         int64  `json:"letter_id"`
	Name             string `json:"name"`
	StampName        string `json:"stamp_name"`
	StampNumber      string `json:"stamp_number"`
	MailingMode      string `json:"mailing_mode"`
	Quantity         int    `json:"quantity"`
	ReceivedQuantity int    `json:"received_quantity"`
	Allocated        int    `json:"allocated"`
	Retained         int    `json:"retained"`
}

type letterAllocation struct {
	ItemID   int64 `json:"item_id"`
	Quantity int   `json:"quantity"`
}

type letterMember struct {
	ID            int64              `json:"id"`
	LetterID      int64              `json:"letter_id"`
	ParticipantID string             `json:"participant_id"`
	UserID        string             `json:"user_id"`
	Email         string             `json:"email"`
	DisplayName   string             `json:"display_name"`
	ReturnAddress string             `json:"return_address"`
	MailLanguage  string             `json:"mail_language"`
	Quantities    []int              `json:"quantities,omitempty"`
	Allocations   []letterAllocation `json:"allocations"`
	NoticeStatus  *string            `json:"notice_status"`
	LastError     *string            `json:"last_error"`
	SentAt        *string            `json:"sent_at"`
	Attempts      *int               `json:"attempts"`
	Stale         bool               `json:"stale"`
}

type letterUnit struct {
	ID              int64   `json:"id"`
	LetterID        int64   `json:"letter_id"`
	ItemID          int64   `json:"item_id"`
	MemberID        *int64  `json:"member_id"`
	Code            string  `json:"code"`
	PublicToken     string  `json:"public_token"`
	ReceivedDate    *string `json:"received_date"`
	DeliveredDate   *string `json:"delivered_date"`
	OriginStatus    string  `json:"origin_status"`
	RecipientStatus string  `json:"recipient_status"`
	MailingMode     string  `json:"mailing_mode"`
	Carrier         string  `json:"carrier"`
	BatchNo         *string `json:"batch_no"`
	DispatchStatus  *string `json:"dispatch_status"`
	DispatchDate    *string `json:"dispatch_date"`
	TrackingNumber  *string `json:"tracking_number"`
	State           string  `json:"state"`
}

type letterMessage struct {
	Message   string  `json:"message"`
	CreatedAt string  `json:"created_at"`
	Code      *string `json:"code"`
}

type letterPool struct {
	Letter           letterRecord    `json:"letter"`
	Plan             letterPlan      `json:"plan"`
	Items            []letterItem    `json:"items"`
	Members          []letterMember  `json:"members"`
	Units            []letterUnit    `json:"units"`
	Messages         []letterMessage `json:"messages"`
	ExpectedSendDate *string         `json:"expected_send_date"`
	Locked           bool            `json:"locked"`
	NoticeLocked     bool            `json:"notice_locked"`
	MailEnabled      bool            `json:"mail_enabled"`
	MemberCount      int             `json:"member_count"`
	MissingCount     int             `json:"missing_count"`
	ManagedCount     int             `json:"managed_count"`
	DirectCount      int             `json:"direct_count"`
	WaitingCount     int             `json:"waiting_count"`
}

type letterPoolEdit struct {
	Revision int            `json:"revision"`
	Plan     letterPlan     `json:"plan"`
	Items    []letterItem   `json:"items"`
	Members  []letterMember `json:"members"`
}

func (u letterUnit) state(closed bool) string {
	switch {
	case u.RecipientStatus == "received":
		return "delivered"
	case u.RecipientStatus != "pending":
		return u.RecipientStatus
	case letterValue(u.DispatchStatus) == "sent":
		return "sent"
	case u.BatchNo != nil:
		return "batched"
	case u.OriginStatus != "pending":
		return u.OriginStatus
	case u.MailingMode == "direct":
		return "direct"
	case closed:
		return "missing"
	default:
		return "waiting"
	}
}

func (p *letterPool) hasReceipt() bool {
	for _, u := range p.Units {
		if u.OriginStatus != "pending" || u.RecipientStatus != "pending" || u.BatchNo != nil {
			return true
		}
	}
	return false
}

// 与旧版一致，参与人归属和核收数量都以单件实际状态为准。
func (p *letterPool) derive() {
	p.Letter.setStatus()
	p.Letter.UnitCount = len(p.Units)
	p.ExpectedSendDate = p.Plan.ExpectedSendDate
	p.MemberCount = len(p.Members)
	p.MissingCount, p.ManagedCount, p.DirectCount, p.WaitingCount = 0, 0, 0, 0
	p.NoticeLocked = false
	items := map[int64]*letterItem{}
	for i := range p.Items {
		item := &p.Items[i]
		item.Allocated, item.ReceivedQuantity = 0, 0
		item.Retained = item.Quantity
		items[item.ID] = item
	}
	allocated := map[[2]int64]int{}
	for i := range p.Units {
		u := &p.Units[i]
		u.State = u.state(p.Plan.InventoryClosed)
		if u.MailingMode == "direct" {
			p.DirectCount++
		} else {
			p.ManagedCount++
			if u.OriginStatus != "received" {
				p.WaitingCount++
			}
			if u.OriginStatus == "lost" || u.OriginStatus == "pending" && p.Plan.InventoryClosed {
				p.MissingCount++
			}
		}
		if item := items[u.ItemID]; item != nil {
			if u.ReceivedDate != nil {
				item.ReceivedQuantity++
			}
			if u.MemberID != nil {
				item.Allocated++
				item.Retained--
				allocated[[2]int64{*u.MemberID, u.ItemID}]++
			}
		}
	}
	for i := range p.Members {
		m := &p.Members[i]
		m.UserID = "P-" + m.ParticipantID
		m.Allocations = []letterAllocation{}
		m.Quantities = make([]int, len(p.Items))
		if m.NoticeStatus != nil {
			p.NoticeLocked = true
		}
		for j, item := range p.Items {
			n := allocated[[2]int64{m.ID, item.ID}]
			m.Quantities[j] = n
			if n > 0 {
				m.Allocations = append(m.Allocations, letterAllocation{item.ID, n})
			}
		}
	}
	p.Letter.MissingCount, p.Letter.UnreceivedCount = p.MissingCount, p.WaitingCount
	p.Locked = p.NoticeLocked || p.Letter.SentDate != nil || p.hasReceipt()
}

func getLetterPool(c *RequestContext) error {
	id, err := letterID(c, "letter_id")
	if err != nil {
		return err
	}
	if c.R.URL.Query().Get("preview") == "1" {
		return apiError(501, "暂未启用邮件通知预览。")
	}
	p, err := withLetters(c, false, func(t *letterStore) (*letterPool, error) { return t.postmark(id) })
	if err != nil {
		return err
	}
	return c.JSON(200, p)
}

func changeLetterPool(c *RequestContext) error {
	id, err := letterID(c, "letter_id")
	if err != nil {
		return err
	}
	var edit letterPoolEdit
	if err = c.Decode(&edit); err != nil {
		return err
	}
	p, err := withLetters(c, true, func(t *letterStore) (*letterPool, error) {
		p, err := t.postmark(id)
		if err != nil {
			return nil, err
		}
		if edit.Revision != p.Letter.Revision {
			return nil, letterConflict()
		}
		if err = t.writePool(p, edit); err != nil {
			return nil, err
		}
		return p, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, p)
}

func (t *letterStore) forgetShares(id int64) error {
	return t.exec("DELETE FROM "+t.shared("pool_shares")+" WHERE owner=? AND letter_id=?", t.c.User.ID, id)
}

func (t *letterStore) syncShares(p *letterPool) error {
	if err := t.forgetShares(p.Letter.ID); err != nil {
		return err
	}
	for _, member := range p.Members {
		payload, err := json.Marshal(p.participantView(member))
		if err != nil {
			return err
		}
		if err = t.exec("INSERT INTO "+t.shared("pool_shares")+"(owner,letter_id,participant_id,payload) VALUES(?,?,?,?)", t.c.User.ID, p.Letter.ID, member.ParticipantID, string(payload)); err != nil {
			return err
		}
	}
	return nil
}

// 参与人只能看到本人的物品、回邮地址和公共寄送进度，排除二维码、内部备注和他人信息。
func (p *letterPool) participantView(m letterMember) map[string]any {
	units := []map[string]any{}
	items := []map[string]any{}
	names := map[int64]string{}
	sent := false
	for j, item := range p.Items {
		stamp := item.StampName
		if stamp == "" {
			stamp = p.Letter.RequestedPostmark
		}
		names[item.ID] = strings.TrimSpace(stamp + " / " + item.Name)
		items = append(items, map[string]any{"item_id": item.ID, "name": names[item.ID], "quantity": m.Quantities[j]})
	}
	for _, u := range p.Units {
		if u.MemberID == nil || *u.MemberID != m.ID {
			continue
		}
		units = append(units, map[string]any{
			"unit_id": u.ID, "code": u.Code, "item_id": u.ItemID, "name": names[u.ItemID], "state": u.State,
			"received_date": u.ReceivedDate, "batch_no": u.BatchNo, "dispatch_date": u.DispatchDate,
			"tracking_number": u.TrackingNumber, "mailing_mode": u.MailingMode, "recipient_status": u.RecipientStatus,
		})
		if letterValue(u.DispatchStatus) == "sent" || u.MailingMode == "direct" && p.Letter.SentDate != nil {
			sent = true
		}
	}
	return map[string]any{
		"letter_no": p.Letter.LetterNo, "requested_postmark": p.Letter.RequestedPostmark,
		"sent_date": p.Letter.SentDate, "returned_date": p.Letter.ReturnedDate, "expected_send_date": p.ExpectedSendDate,
		"display_name": m.DisplayName, "email": m.Email, "return_address": m.ReturnAddress, "units": units, "items": items,
		"notice_status": m.NoticeStatus, "revision": p.Letter.Revision,
		"can_edit_address": !sent, "can_edit_quantity": !sent && !p.Locked,
	}
}
