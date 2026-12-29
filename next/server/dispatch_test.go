package main

import (
	"database/sql"
	"fmt"
	"testing"
)

func testDispatchFlow(t *testing.T, a letterClient, db *sql.DB) {
	t.Helper()
	email := "demo@example.invalid"
	owner := demoUserID
	if !a.server.Demo {
		owner = "root"
		a.call("GET", "my-pool?view=detail&owner=root&letter_id=1", nil, 403, nil)
		if _, err := db.Exec("UPDATE qsl_admin_accounts SET email=? WHERE install_version=?", email, a.server.rootVersion); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO admin_email_verifications(install_version,verified_email_hash,verified_at) VALUES(?,?,CURRENT_TIMESTAMP)", a.server.rootVersion, authDigest(email)); err != nil {
			t.Fatal(err)
		}
	}
	body := letterSample()
	draft := body["ai_draft"].(letterBody)
	draft["members"].([]letterBody)[0]["email"] = email
	var r letterRecord
	a.call("POST", "letters", body, 201, &r)
	poolPath := fmt.Sprintf("letter-pool?letter_id=%d", r.ID)
	path := fmt.Sprintf("letters?id=%d", r.ID)
	var p letterPool
	a.call("GET", poolPath, nil, 200, &p)
	first := p.Units[0]
	participant := p.Members[0].ParticipantID
	var mine struct {
		Verified  bool `json:"verified"`
		Total     int  `json:"total"`
		UnitTotal int  `json:"unit_total"`
		Rows      []struct {
			LetterID int64             `json:"letter_id"`
			Address  string            `json:"return_address"`
			Revision int               `json:"revision"`
			Units    []participantUnit `json:"units"`
		} `json:"rows"`
	}
	a.call("GET", "my-pool?state=waiting&q="+r.LetterNo, nil, 200, &mine)
	if !mine.Verified || mine.Total != 1 || mine.UnitTotal != 2 || len(mine.Rows[0].Units) != 0 || mine.Rows[0].Address != "" {
		t.Fatal("参与列表应只返回本人摘要")
	}
	detail := fmt.Sprintf("my-pool?view=detail&owner=%s&letter_id=%d", owner, r.ID)
	a.call("GET", detail, nil, 200, &mine)
	if len(mine.Rows[0].Units) != 2 || mine.Rows[0].Address != "模拟回邮甲" {
		t.Fatal("参与明细与分配不符")
	}
	edit := letterBody{"owner": owner, "letter_id": r.ID, "revision": r.Revision, "return_address": "模拟回邮新地址", "quantities": []letterBody{{"item_id": p.Items[1].ID, "quantity": 1}}}
	a.call("PUT", "my-pool", edit, 422, nil)
	edit["quantities"] = []letterBody{{"item_id": p.Items[0].ID, "quantity": 3}}
	a.call("PUT", "my-pool", edit, 200, &mine)
	if len(mine.Rows[0].Units) != 3 || mine.Rows[0].Address != "模拟回邮新地址" {
		t.Fatal("修改参与明细失败")
	}
	a.call("PUT", "my-pool", edit, 409, nil)
	a.call("PUT", path, letterBody{"revision": mine.Rows[0].Revision, "action": "send", "sent_date": letterToday()}, 200, &r)
	a.call("POST", "unit-receive", letterBody{"token": first.PublicToken, "confirmed": true}, 200, &p)
	eventPath := fmt.Sprintf("unit-events?unit_id=%d", first.ID)
	event := letterBody{"unit_id": first.ID, "status": "damaged", "stage": "origin"}
	a.call("POST", "unit-events", event, 200, nil)
	var history struct {
		Events []letterEvent `json:"events"`
		Audit  []letterAudit `json:"audit"`
	}
	a.call("GET", eventPath, nil, 200, &history)
	if len(history.Events) != 2 || !history.Events[0].CanEdit {
		t.Fatal("丢失逐件登记")
	}
	event["event_id"] = history.Events[0].ID
	event["status"] = "resend"
	a.call("PUT", "unit-events", event, 200, nil)
	a.call("DELETE", "unit-events", event, 200, nil)
	a.call("GET", eventPath, nil, 200, &history)
	if history.Events[0].Deleted != 1 || len(history.Audit) != 4 {
		t.Fatal("撤销须保留登记与审计链")
	}
	var lookup dispatchUnit
	a.call("GET", "dispatch?view=unit&token="+first.PublicToken, nil, 200, &lookup)
	if lookup.State != "ready" || !lookup.CanBatch {
		t.Fatal("撤销后应恢复可装包状态")
	}
	a.call("GET", "dispatch?view=users&q=P-"+participant, nil, 200, nil)
	a.call("GET", "dispatch?view=ready_users&q=demo", nil, 200, nil)
	a.call("GET", "dispatch?view=ready&participant="+participant, nil, 200, nil)
	a.call("GET", "dispatch?view=unit&code=x&token="+first.PublicToken, nil, 422, nil)
	a.call("GET", "dispatch?view=users&page_size=26", nil, 422, nil)
	a.call("GET", "dispatch?view=batches&page_size=11", nil, 422, nil)
	a.call("GET", "dispatch?state=ready&q="+r.LetterNo, nil, 200, nil)
	a.call("POST", "participant-receive", letterBody{"confirmed": true, "token": first.PublicToken}, 422, nil)
	pack := letterBody{"return_address": "模拟核对地址", "units": []letterBody{{"id": first.ID, "revision": lookup.LetterRevision}}}
	var batch struct {
		ID int64  `json:"id"`
		No string `json:"batch_no"`
	}
	a.call("POST", "dispatch", pack, 201, &batch)
	a.call("POST", "dispatch", pack, 409, nil)
	a.call("GET", "dispatch?view=batch_users&q=demo", nil, 200, nil)
	a.call("GET", "dispatch?view=batches&participant="+participant, nil, 200, nil)
	a.call("GET", "dispatch?view=unit&token="+first.PublicToken, nil, 200, &lookup)
	if lookup.BatchID == nil || *lookup.BatchID != batch.ID || lookup.BatchToken == nil {
		t.Fatal("装包未生成批次")
	}
	a.call("DELETE", path, letterBody{"revision": lookup.LetterRevision}, 409, nil)
	batchPath := fmt.Sprintf("dispatch?id=%d", batch.ID)
	testPublicBatch(t, a, batch.ID, batch.No)
	a.call("PUT", batchPath, letterBody{"action": "cancel", "revision": 1}, 200, nil)
	a.call("GET", "dispatch?view=unit&token="+first.PublicToken, nil, 200, &lookup)
	pack["units"] = []letterBody{{"id": first.ID, "revision": lookup.LetterRevision}}
	a.call("POST", "dispatch", pack, 201, &batch)
	batchPath = fmt.Sprintf("dispatch?id=%d", batch.ID)
	a.call("GET", "dispatch?view=unit&token="+first.PublicToken, nil, 200, &lookup)
	a.call("PUT", batchPath, letterBody{"action": "send", "revision": 1, "sent_date": "2020-01-01"}, 422, nil)
	send := letterBody{"action": "send", "revision": 1, "sent_date": letterToday(), "carrier": "sf", "tracking_number": "RT-TEST"}
	a.call("PUT", batchPath, send, 200, nil)
	a.call("PUT", batchPath, send, 409, nil)
	a.call("GET", "my-pool?view=batches", nil, 200, nil)
	a.call("GET", "my-pool?view=batch_detail&owner="+owner+"&batch_no="+batch.No, nil, 200, nil)
	receipt := letterBody{"confirmed": true, "batch": true, "token": lookup.BatchToken, "expected_batch_no": "错包"}
	a.call("POST", "participant-receive", receipt, 422, nil)
	receipt["expected_batch_no"] = batch.No
	var received struct {
		Received int `json:"received"`
	}
	a.call("POST", "participant-receive", receipt, 200, &received)
	if received.Received != 1 {
		t.Fatal("整包签收件数错误")
	}
	a.call("POST", "participant-receive", receipt, 200, &received)
	if received.Received != 0 {
		t.Fatal("重复签收不能新增事件")
	}
	a.call("GET", detail, nil, 200, &mine)
	if mine.Rows[0].Units[0].State != "delivered" {
		t.Fatal("参与快照未同步签收状态")
	}
	edit["revision"] = mine.Rows[0].Revision
	a.call("PUT", "my-pool", edit, 409, nil)
	testPublicLetters(t, a)
}
