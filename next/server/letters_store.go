package main

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type letterStore struct {
	c     *RequestContext
	tx    *sql.Tx
	write bool
}

// 普通建单与草稿建单共用事务。读取分页、统计、归属也在同一快照内完成。
func withLetters[T any](c *RequestContext, write bool, work func(*letterStore) (T, error)) (T, error) {
	var zero T
	db := c.DB
	var err error
	if c.Server.Demo {
		db, err = demoLetters(c)
		if err != nil {
			return zero, err
		}
	}
	if db == nil {
		return zero, apiError(503, "信件数据库未配置。")
	}
	var opts *sql.TxOptions
	if !c.Server.Demo {
		opts = &sql.TxOptions{ReadOnly: !write, Isolation: sql.LevelRepeatableRead}
		// 写入时先锁父单，再读取明细和编码序列的最新值。
		if write {
			opts.Isolation = sql.LevelReadCommitted
		}
	}
	tx, err := db.BeginTx(c.Context(), opts)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	v, err := work(&letterStore{c, tx, write})
	if err != nil {
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		return zero, err
	}
	return v, nil
}

func (t *letterStore) table(name string) string {
	if t.c.Server.Demo {
		return quoteTable("postmark_" + name)
	}
	return t.c.Table("postmark_" + name)
}

func (t *letterStore) shared(name string) string {
	return t.c.SharedTable("postmark_" + name)
}

func (t *letterStore) lock() string {
	if t.write {
		return t.c.Server.lock()
	}
	return ""
}

func (t *letterStore) exec(q string, args ...any) error {
	_, err := t.tx.ExecContext(t.c.Context(), q, args...)
	return err
}

func (t *letterStore) insert(q string, args ...any) (int64, error) {
	return insertRecordID(t.c, t.tx, q, args...)
}

func (t *letterStore) one(q string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(t.c.Context(), q, args...)
}

func (t *letterStore) each(q string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := t.tx.QueryContext(t.c.Context(), q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err = scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// 仅接收代码内固定的表名、列名，所有请求值都通过占位符传递。
func (t *letterStore) upsertPlan(table string, id int64, columns string, values ...any) error {
	updates := []string{}
	for _, col := range strings.Split(columns, ",") {
		if t.c.Server.Demo || t.c.Server.postgres() {
			updates = append(updates, col+"=excluded."+col)
		} else {
			updates = append(updates, col+"=VALUES("+col+")")
		}
	}
	action := " ON DUPLICATE KEY UPDATE "
	if t.c.Server.Demo || t.c.Server.postgres() {
		action = " ON CONFLICT(letter_id) DO UPDATE SET "
	}
	return t.exec("INSERT INTO "+t.table(table)+"(letter_id,"+columns+") VALUES(?"+strings.Repeat(",?", len(values))+")"+action+strings.Join(updates, ","), append([]any{id}, values...)...)
}

const letterColumns = "record_kind,institution_name,recipient_name,postal_code,address,requested_postmark,postcard_subject,tracking_number,return_tracking_number,return_address,notification_email,notes,mail_language,outbound_carrier,return_carrier,postmark_date,sent_date,delivered_date,returned_date"

func (f letterFields) values() []any {
	return []any{f.RecordKind, f.InstitutionName, f.RecipientName, f.PostalCode, f.Address, f.RequestedPostmark, f.PostcardSubject, f.TrackingNumber, f.ReturnTrackingNumber, f.ReturnAddress, f.NotificationEmail, f.Notes, f.MailLanguage, f.OutboundCarrier, f.ReturnCarrier, f.PostmarkDate, f.SentDate, f.DeliveredDate, f.ReturnedDate}
}

func (t *letterStore) destination(id int64, f letterFields) error {
	if f.RecordKind != "postmark" || f.DestinationScope == "" {
		return nil
	}
	return t.upsertPlan("destinations", id, "scope,country", f.DestinationScope, f.DestinationCountry)
}

func (t *letterStore) create(f letterFields, requestID string) (*letterPool, error) {
	prefix := "PM-"
	if f.RecordKind == "postcard" {
		prefix = "PC-"
	}
	no := prefix + letterNow().Format("20060102") + "-" + strings.ToUpper(letterRandom(4))
	if requestID != "" {
		// 唯一索引负责拦截并发重试，日期取自同一个草稿编号，跨午夜也不变。
		no = prefix + requestID[:8] + "-" + strings.ToUpper(requestID[8:])
	}
	values := append(f.values(), no, letterRandom(16), "")
	id, err := t.insert("INSERT INTO "+t.table("letters")+"("+letterColumns+",letter_no,public_token,visitor_message) VALUES(?"+strings.Repeat(",?", len(values)-1)+")", values...)
	if err != nil {
		var e *mysql.MySQLError
		if requestID != "" && (errors.As(err, &e) && e.Number == 1062 || postgresError(err, "23505") || t.c.Server.Demo && strings.Contains(err.Error(), "UNIQUE constraint failed: postmark_letters.letter_no")) {
			return nil, apiCode(409, "duplicate_letter", "此请求已建单 "+no+"，请在原单上继续修改。")
		}
		return nil, err
	}
	if err = t.destination(id, f); err != nil {
		return nil, err
	}
	return t.load(id)
}

func (t *letterStore) edit(p *letterPool, f letterFields) error {
	old := p.Letter
	if f.RecordKind == "postmark" {
		if old.TrackingNumber != f.TrackingNumber || old.OutboundCarrier != f.OutboundCarrier || f.SentDate == nil {
			if err := t.exec("DELETE FROM "+t.table("tracking_cache")+" WHERE letter_id=?", old.ID); err != nil {
				return err
			}
		}
		if old.ReturnTrackingNumber != f.ReturnTrackingNumber || old.ReturnCarrier != f.ReturnCarrier || f.SentDate == nil {
			if err := t.exec("DELETE FROM "+t.table("return_tracking")+" WHERE letter_id=?", old.ID); err != nil {
				return err
			}
		}
	}
	set := strings.ReplaceAll(letterColumns, ",", "=?,") + "=?"
	if err := t.exec("UPDATE "+t.table("letters")+" SET "+set+" WHERE id=?", append(f.values(), old.ID)...); err != nil {
		return err
	}
	if err := t.destination(old.ID, f); err != nil {
		return err
	}
	p.Letter.letterFields = f
	return t.touch(p)
}

func (t *letterStore) touch(p *letterPool) error {
	r := &p.Letter
	result, err := t.tx.ExecContext(t.c.Context(), "UPDATE "+t.table("letters")+" SET returned_date=?,revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE id=? AND revision=?", r.ReturnedDate, r.ID, r.Revision)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return letterConflict()
	}
	r.Revision++
	if err = t.one("SELECT updated_at FROM "+t.table("letters")+" WHERE id=?", r.ID).Scan(&r.UpdatedAt); err != nil {
		return err
	}
	p.derive()
	if r.RecordKind == "postmark" {
		return t.syncShares(p)
	}
	return nil
}

func (t *letterStore) remove(p *letterPool) error {
	for _, u := range p.Units {
		if u.BatchNo != nil {
			return apiError(409, "此信件已有寄回批次，请先核对批次。")
		}
	}
	for _, m := range p.Members {
		if letterValue(m.NoticeStatus) == "sending" {
			return apiError(409, "合寄通知仍在发送，请稍后核查。")
		}
	}
	if err := t.forgetShares(p.Letter.ID); err != nil {
		return err
	}
	return t.exec("DELETE FROM "+t.table("letters")+" WHERE id=?", p.Letter.ID)
}

func (t *letterStore) load(id int64) (*letterPool, error) {
	// 整封信是修改的锁定边界，先锁父记录再锁物品或身份。
	if t.write && !t.c.Server.Demo {
		var found int64
		if err := t.one("SELECT id FROM "+t.table("letters")+" WHERE id=? FOR UPDATE", id).Scan(&found); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, apiError(422, "求戳信记录不存在。")
			}
			return nil, err
		}
	}
	p := &letterPool{Items: []letterItem{}, Members: []letterMember{}, Units: []letterUnit{}, Messages: []letterMessage{}}
	record, err := t.scanRecord(t.one(t.listSQL()+" WHERE l.id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apiError(422, "求戳信记录不存在。")
	}
	if err != nil {
		return nil, err
	}
	p.Letter = record
	if record.RecordKind != "postmark" {
		return p, nil
	}
	plan := &p.Plan
	plan.LetterID = id
	plan.StampType = "纪念"
	err = t.one("SELECT expected_send_date,COALESCE(code_date,''),stamp_type,stamp_number,contact_enabled,contact_wechat,contact_phone,contact_address,inventory_closed,codes_printed FROM "+t.table("pool_plans")+" WHERE letter_id=?", id).
		Scan(&plan.ExpectedSendDate, &plan.CodeDate, &plan.StampType, &plan.StampNumber, &plan.ContactEnabled, &plan.ContactWechat, &plan.ContactPhone, &plan.ContactAddress, &plan.InventoryClosed, &plan.CodesPrinted)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if plan.CodeDate == "" {
		plan.CodeDate = letterValue(record.PostmarkDate)
	}
	if plan.CodeDate == "" && len(record.CreatedAt) >= 10 {
		plan.CodeDate = record.CreatedAt[:10]
	}
	if plan.CodeDate == "" {
		plan.CodeDate = letterToday()
	}

	err = t.each("SELECT id,name,stamp_name,stamp_number,mailing_mode,quantity FROM "+t.table("pool_items")+" WHERE letter_id=? ORDER BY id", func(rows *sql.Rows) error {
		i := letterItem{LetterID: id}
		if err := rows.Scan(&i.ID, &i.Name, &i.StampName, &i.StampNumber, &i.MailingMode, &i.Quantity); err != nil {
			return err
		}
		p.Items = append(p.Items, i)
		return nil
	}, id)
	if err != nil {
		return nil, err
	}
	err = t.each("SELECT m.id,m.participant_id,m.email,m.display_name,m.return_address,m.mail_language,n.status,n.last_error,n.sent_at,n.attempts,n.attempted_at FROM "+t.table("pool_members")+" m LEFT JOIN "+t.table("pool_notices")+" n ON n.member_id=m.id WHERE m.letter_id=? ORDER BY m.id", func(rows *sql.Rows) error {
		m := letterMember{LetterID: id}
		var attempted *string
		if err := rows.Scan(&m.ID, &m.ParticipantID, &m.Email, &m.DisplayName, &m.ReturnAddress, &m.MailLanguage, &m.NoticeStatus, &m.LastError, &m.SentAt, &m.Attempts, &attempted); err != nil {
			return err
		}
		m.Stale = letterValue(m.NoticeStatus) == "sending" && attempted != nil && *attempted < time.Now().UTC().Add(-5*time.Minute).Format(time.DateTime)
		p.Members = append(p.Members, m)
		return nil
	}, id)
	if err != nil {
		return nil, err
	}
	err = t.each("SELECT u.id,u.item_id,u.member_id,u.code,u.public_token,u.received_date,u.origin_status,u.recipient_status,u.delivered_date,i.mailing_mode,i.name,b.batch_no,b.status,b.sent_date,b.tracking_number FROM "+
		t.table("units")+" u JOIN "+t.table("pool_items")+" i ON i.id=u.item_id AND i.letter_id=u.letter_id LEFT JOIN "+t.table("dispatch_entries")+" e ON e.unit_id=u.id LEFT JOIN "+t.table("dispatch_batches")+" b ON b.id=e.batch_id WHERE u.letter_id=? ORDER BY u.id", func(rows *sql.Rows) error {
		u := letterUnit{LetterID: id}
		if err := rows.Scan(&u.ID, &u.ItemID, &u.MemberID, &u.Code, &u.PublicToken, &u.ReceivedDate, &u.OriginStatus, &u.RecipientStatus, &u.DeliveredDate, &u.MailingMode, &u.Carrier, &u.BatchNo, &u.DispatchStatus, &u.DispatchDate, &u.TrackingNumber); err != nil {
			return err
		}
		p.Units = append(p.Units, u)
		return nil
	}, id)
	if err != nil {
		return nil, err
	}
	err = t.each("SELECT m.message,m.created_at,u.code FROM "+t.table("unit_messages")+" m LEFT JOIN "+t.table("units")+" u ON u.id=m.unit_id WHERE m.letter_id=? ORDER BY m.id DESC LIMIT 100", func(rows *sql.Rows) error {
		var m letterMessage
		if err := rows.Scan(&m.Message, &m.CreatedAt, &m.Code); err != nil {
			return err
		}
		p.Messages = append(p.Messages, m)
		return nil
	}, id)
	if err != nil {
		return nil, err
	}
	p.derive()
	return p, nil
}

func (t *letterStore) postmark(id int64) (*letterPool, error) {
	p, err := t.load(id)
	if err != nil {
		return nil, err
	}
	if p.Letter.RecordKind != "postmark" {
		return nil, apiError(422, "此功能仅适用于求戳信。")
	}
	return p, nil
}
