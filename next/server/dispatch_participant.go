package main

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/my-pool", participantPool)
		s.Handle("PUT /api/my-pool", participantPool)
	})
}

// 仅用当前账号已验证的邮箱认领身份，拒绝通过请求参数指定身份。
func claimParticipant(c *RequestContext) (string, error) {
	status, err := c.emailStatus(nil)
	if err != nil || !status.Verified {
		return "", err
	}
	email := strings.ToLower(strings.TrimSpace(status.Email))
	if !letterEmail(email) {
		return "", apiError(422, "参与邮箱无效。")
	}
	return withLetters(c, true, func(t *letterStore) (string, error) {
		table := t.shared("pool_identities")
		if err := t.exec(c.Server.insertIgnore()+table+"(id,email) VALUES(?,?)", letterRandom(16), email); err != nil {
			return "", err
		}
		var id string
		var owner *string
		if err := t.one("SELECT id,claimed_owner FROM "+table+" WHERE LOWER(email)=LOWER(?)"+t.lock(), email).Scan(&id, &owner); err != nil {
			return "", err
		}
		if owner != nil && *owner != c.User.ID {
			return "", apiError(409, "此邮箱的合寄身份已关联其他账号，请联系管理员核查。")
		}
		if owner == nil {
			if err := t.exec("UPDATE "+table+" SET claimed_owner=? WHERE id=?", c.User.ID, id); err != nil {
				return "", err
			}
		}
		return id, nil
	})
}

// 只在确认参与身份或站点权限后切换到寄出者的数据表。保留原始会话作为事件操作者。
func (t *letterStore) ownerStore(owner string) (*letterStore, error) {
	if owner == t.c.User.ID {
		return t, nil
	}
	if t.c.Server.Demo || owner != "root" && !letterTokenPattern.MatchString(owner) {
		return nil, apiError(422, "来源账号无效。")
	}
	scoped := *t.c
	scoped.User = User{ID: owner, Root: owner == "root"}
	if !scoped.User.Root {
		err := t.one("SELECT database_name FROM "+t.sharedTableUsers()+" WHERE id=? AND status='active'", owner).Scan(&scoped.User.storage)
		if err == sql.ErrNoRows || err == nil && !scoped.User.validStorage() {
			return nil, apiError(422, "来源账号暂不可用。")
		}
		if err != nil {
			return nil, err
		}
	}
	return &letterStore{&scoped, t.tx, t.write}, nil
}

func (t *letterStore) sharedTableUsers() string { return t.c.SharedTable("qsl_platform_users") }

type participantEdit struct {
	Owner      string  `json:"owner"`
	LetterID   int64   `json:"letter_id"`
	Revision   int     `json:"revision"`
	Address    *string `json:"return_address"`
	Quantities []struct {
		ItemID   int64 `json:"item_id"`
		Quantity *int  `json:"quantity"`
	} `json:"quantities"`
}

func participantPool(c *RequestContext) error {
	q := c.R.URL.Query()
	page, err := dispatchPagination(q, 5, 20)
	if err != nil {
		return err
	}
	view := q.Get("view")
	if view == "" {
		view = "list"
	}
	write := c.R.Method == "PUT"
	if !slices.Contains([]string{"list", "detail", "batches", "batch_detail"}, view) {
		return apiError(422, "参与记录视图无效。")
	}
	identity, err := claimParticipant(c)
	if err != nil {
		return err
	}
	if identity == "" {
		if write || view != "list" {
			return apiError(403, "请先验证账号邮箱。")
		}
		return c.JSON(200, map[string]any{"verified": false, "rows": []any{}, "page": 1, "pages": 1, "total": 0, "unit_total": 0})
	}
	var edit participantEdit
	if write {
		if err = c.DecodeStrict(&edit); err != nil {
			return err
		}
		view = "detail"
	}
	data, err := withLetters(c, write, func(t *letterStore) (map[string]any, error) {
		if view == "detail" {
			if !write {
				id, err := letterID(c, "letter_id")
				if err != nil {
					return nil, err
				}
				edit.Owner, edit.LetterID = q.Get("owner"), id
			}
			if edit.LetterID <= 0 || edit.Owner != "root" && !letterTokenPattern.MatchString(edit.Owner) {
				return nil, apiError(422, "参与记录编号无效。")
			}
			unitPage := 1
			if q.Has("unit_page") {
				n, err := strconv.Atoi(q.Get("unit_page"))
				if err != nil || n < 1 || n > 999999 || strconv.Itoa(n) != q.Get("unit_page") {
					return nil, apiError(422, "实物页码无效。")
				}
				unitPage = n
			}
			if write {
				if err := t.editParticipant(identity, edit); err != nil {
					return nil, err
				}
			}
			var raw []byte
			err := t.one("SELECT payload FROM "+t.shared("pool_shares")+" WHERE participant_id=? AND owner=? AND letter_id=?", identity, edit.Owner, edit.LetterID).Scan(&raw)
			if err == sql.ErrNoRows {
				return nil, apiError(422, "没有此参与记录。")
			}
			if err != nil {
				return nil, err
			}
			item, err := participantSummary(raw, edit.Owner, edit.LetterID, unitPage)
			if err != nil {
				return nil, err
			}
			return map[string]any{"rows": []any{item}}, nil
		}
		if view == "list" {
			return t.participantList(identity, q, page)
		}
		return t.participantBatches(identity, q, page)
	})
	if err != nil {
		return err
	}
	data["verified"], data["user_id"] = true, "P-"+identity
	return c.JSON(200, data)
}

type participantUnit struct {
	ID              int64   `json:"unit_id"`
	Code            string  `json:"code"`
	ItemID          int64   `json:"item_id"`
	Name            string  `json:"name"`
	State           string  `json:"state"`
	ReceivedDate    *string `json:"received_date"`
	BatchNo         *string `json:"batch_no"`
	DispatchDate    *string `json:"dispatch_date"`
	TrackingNumber  *string `json:"tracking_number"`
	MailingMode     string  `json:"mailing_mode"`
	RecipientStatus string  `json:"recipient_status"`
}

func participantSummary(raw []byte, owner string, id int64, unitPage int) (map[string]any, error) {
	var payload struct {
		LetterNo         string  `json:"letter_no"`
		Stamp            string  `json:"requested_postmark"`
		SentDate         *string `json:"sent_date"`
		ReturnedDate     *string `json:"returned_date"`
		ExpectedSendDate *string `json:"expected_send_date"`
		Revision         int     `json:"revision"`
		CanAddress       bool    `json:"can_edit_address"`
		CanQuantity      bool    `json:"can_edit_quantity"`
		Name             string  `json:"display_name"`
		Email            string  `json:"email"`
		Address          string  `json:"return_address"`
		NoticeStatus     *string `json:"notice_status"`
		Items            []struct {
			ItemID   int64  `json:"item_id"`
			Name     string `json:"name"`
			Quantity int    `json:"quantity"`
		} `json:"items"`
		Units []participantUnit `json:"units"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, u := range payload.Units {
		counts[u.State]++
	}
	out := map[string]any{"owner": owner, "letter_id": id, "letter_no": payload.LetterNo, "requested_postmark": payload.Stamp,
		"sent_date": payload.SentDate, "returned_date": payload.ReturnedDate, "expected_send_date": payload.ExpectedSendDate,
		"revision": payload.Revision, "can_edit_address": payload.CanAddress, "can_edit_quantity": payload.CanQuantity,
		"unit_count": len(payload.Units), "missing_count": counts["missing"], "sent_count": counts["sent"], "delivered_count": counts["delivered"]}
	if unitPage > 0 {
		pages := max(1, (len(payload.Units)+24)/25)
		unitPage = min(unitPage, pages)
		start := (unitPage - 1) * 25
		out["unit_page"], out["unit_pages"] = unitPage, pages
		out["display_name"], out["email"], out["return_address"] = payload.Name, payload.Email, payload.Address
		out["notice_status"], out["items"] = payload.NoticeStatus, payload.Items
		out["units"] = payload.Units[start:min(len(payload.Units), start+25)]
	}
	return out, nil
}

func (t *letterStore) participantList(identity string, q url.Values, p dispatchPage) (map[string]any, error) {
	where := " FROM " + t.shared("pool_shares") + " WHERE participant_id=?"
	args := []any{identity}
	quantity := "JSON_LENGTH(JSON_EXTRACT(payload,'$.units'))"
	if t.c.Server.Demo {
		quantity = "json_array_length(payload,'$.units')"
	} else if t.c.Server.postgres() {
		quantity = "jsonb_array_length(payload::jsonb->'units')"
	}
	if text := strings.TrimSpace(q.Get("q")); text != "" {
		pattern := "%" + letterLike(text) + "%"
		if t.c.Server.Demo {
			where += " AND (json_extract(payload,'$.letter_no') LIKE ? ESCAPE '!' OR json_extract(payload,'$.requested_postmark') LIKE ? ESCAPE '!' OR EXISTS(SELECT 1 FROM json_each(payload,'$.units') WHERE json_extract(value,'$.code') LIKE ? ESCAPE '!'))"
		} else if t.c.Server.postgres() {
			where += " AND (payload::jsonb->>'letter_no' ILIKE ? ESCAPE '!' OR payload::jsonb->>'requested_postmark' ILIKE ? ESCAPE '!' OR EXISTS(SELECT 1 FROM jsonb_array_elements(payload::jsonb->'units') AS part WHERE part->>'code' ILIKE ? ESCAPE '!'))"
		} else {
			where += " AND (JSON_UNQUOTE(JSON_EXTRACT(payload,'$.letter_no')) LIKE ? ESCAPE '!' OR JSON_UNQUOTE(JSON_EXTRACT(payload,'$.requested_postmark')) LIKE ? ESCAPE '!' OR JSON_SEARCH(payload,'one',?,'!','$.units[*].code') IS NOT NULL)"
		}
		args = append(args, pattern, pattern, pattern)
	}
	if state := q.Get("state"); state != "" {
		if !slices.Contains([]string{"waiting", "missing", "received", "batched", "sent", "delivered", "direct", "lost", "damaged", "resend"}, state) {
			return nil, apiError(422, "参与实物状态无效。")
		}
		if t.c.Server.Demo {
			where += " AND EXISTS(SELECT 1 FROM json_each(payload,'$.units') WHERE json_extract(value,'$.state')=?)"
		} else if t.c.Server.postgres() {
			where += " AND EXISTS(SELECT 1 FROM jsonb_array_elements(payload::jsonb->'units') AS part WHERE part->>'state'=?)"
		} else {
			where += " AND JSON_SEARCH(payload,'one',?,NULL,'$.units[*].state') IS NOT NULL"
		}
		args = append(args, state)
	}
	var n int
	if err := t.one("SELECT COUNT(*),COALESCE(SUM("+quantity+"),0)"+where, args...).Scan(&p.Total, &n); err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	err := t.each("SELECT owner,letter_id,payload"+where+" ORDER BY updated_at DESC,letter_id DESC,owner LIMIT ? OFFSET ?", func(r *sql.Rows) error {
		var owner string
		var id int64
		var raw []byte
		if err := r.Scan(&owner, &id, &raw); err != nil {
			return err
		}
		item, err := participantSummary(raw, owner, id, 0)
		if err != nil {
			return err
		}
		rows = append(rows, item)
		return nil
	}, append(args, p.Size, p.offset())...)
	return map[string]any{"total": p.Total, "unit_total": n, "page": p.Page, "pages": p.Pages, "page_size": p.Size, "rows": rows}, err
}

func (t *letterStore) participantBatches(identity string, q url.Values, page dispatchPage) (map[string]any, error) {
	detail := q.Get("view") == "batch_detail"
	owner, batch := q.Get("owner"), q.Get("batch_no")
	if detail && (owner != "root" && !letterTokenPattern.MatchString(owner) || batch == "") {
		return nil, apiError(422, "请选择有效的寄回批次。")
	}
	type summary struct {
		Owner          string  `json:"owner"`
		BatchNo        string  `json:"batch_no"`
		UnitCount      int     `json:"unit_count"`
		SourceCount    int     `json:"source_count"`
		ReceivedCount  int     `json:"received_count"`
		DispatchDate   *string `json:"dispatch_date"`
		TrackingNumber *string `json:"tracking_number"`
	}
	rows := []*summary{}
	units := []map[string]any{}
	groups := map[[2]string]*summary{}
	query := "SELECT owner,payload FROM " + t.shared("pool_shares") + " WHERE participant_id=?"
	args := []any{identity}
	if detail {
		query += " AND owner=?"
		args = append(args, owner)
	}
	err := t.each(query+" ORDER BY letter_id", func(r *sql.Rows) error {
		var source string
		var raw []byte
		var data struct {
			LetterNo string            `json:"letter_no"`
			Units    []participantUnit `json:"units"`
		}
		if err := r.Scan(&source, &raw); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, u := range data.Units {
			no := letterValue(u.BatchNo)
			if no == "" {
				continue
			}
			if detail {
				if batch == no {
					units = append(units, map[string]any{"letter_no": data.LetterNo, "unit_id": u.ID, "code": u.Code, "name": u.Name, "state": u.State})
				}
				continue
			}
			key := [2]string{source, no}
			g := groups[key]
			if g == nil {
				g = &summary{Owner: source, BatchNo: no, DispatchDate: u.DispatchDate, TrackingNumber: u.TrackingNumber}
				groups[key] = g
				rows = append(rows, g)
			}
			g.UnitCount++
			if u.State == "delivered" {
				g.ReceivedCount++
			}
			if !seen[no] {
				g.SourceCount++
				seen[no] = true
			}
		}
		return nil
	}, args...)
	if err != nil {
		return nil, err
	}
	if detail {
		if len(units) == 0 {
			return nil, apiError(422, "没有此寄回批次。")
		}
		return map[string]any{"units": units}, nil
	}
	slices.SortFunc(rows, func(a, b *summary) int {
		if n := strings.Compare(letterValue(b.DispatchDate), letterValue(a.DispatchDate)); n != 0 {
			return n
		}
		if n := strings.Compare(b.BatchNo, a.BatchNo); n != 0 {
			return n
		}
		return strings.Compare(a.Owner, b.Owner)
	})
	page.Total = len(rows)
	start := page.offset()
	return map[string]any{"total": page.Total, "pages": page.Pages, "page": page.Page, "rows": rows[start:min(page.Total, start+page.Size)]}, nil
}
