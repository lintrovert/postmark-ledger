package main

import (
	"context"
	"database/sql"
	"net/http"
	"sync"
	"time"
)

// 演示数据只存在于当前进程，每个账号有自己独立的内存库和事务锁。
type letterDemoDB struct {
	once sync.Once
	db   *sql.DB
	err  error
}

func (d *letterDemoDB) Close() error {
	if d.db != nil {
		return d.db.Close()
	}
	return nil
}

func demoLetters(c *RequestContext) (*sql.DB, error) {
	entry, _ := c.Server.State.LoadOrStore("letters."+c.User.ID, &letterDemoDB{})
	d := entry.(*letterDemoDB)
	d.once.Do(func() {
		d.db, d.err = sql.Open("sqlite", ":memory:")
		if d.err != nil {
			return
		}
		d.db.SetMaxOpenConns(1)
		if _, d.err = d.db.Exec(letterDemoSchema + libraryDemoSchema + ";" + journalPortable); d.err != nil {
			return
		}
		// 首次访问即使被浏览器取消，也不能留下半份演示数据。
		r, _ := http.NewRequestWithContext(context.Background(), "GET", "/api/letters", nil)
		local := &RequestContext{Server: c.Server, R: r, User: c.User}
		local.User.Permissions = allPermissions()
		tx, err := d.db.Begin()
		if err != nil {
			d.err = err
			return
		}
		defer tx.Rollback()
		t := &letterStore{local, tx, true}
		if d.err = t.seedLetters(); d.err == nil {
			d.err = tx.Commit()
		}
	})
	return d.db, d.err
}

func (t *letterStore) seedLetters() error {
	now := letterNow()
	samples := []struct {
		office, address, postal, stamp, alias string
		days                                  int
	}{
		{"杭州湖滨邮政所", "浙江省杭州市演示路 3 号（模拟）", "310000", "湖滨风景戳", "小禾", 24},
		{"北湖邮政所", "江西省南昌市北湖演示路 2 号（模拟）", "330000", "普通日戳", "小林", 8},
		{"南昌胜利路邮政所", "江西省南昌市东湖区胜利路 1 号（模拟）", "330000", "风景戳", "小雨", 0},
	}
	for j, s := range samples {
		day := now.AddDate(0, 0, -s.days)
		date := day.Format(time.DateOnly)
		fields := letterFields{
			RecordKind: "postmark", InstitutionName: s.office, Address: s.address, PostalCode: s.postal,
			RecipientName: "工作人员", RequestedPostmark: s.stamp, DestinationScope: "domestic", DestinationCountry: "中国大陆",
			MailLanguage: "zh", OutboundCarrier: "china-post", ReturnCarrier: "china-post", Notes: "合成示例，收回后与之前的物品合寄。",
		}
		p, err := t.create(fields, day.Format("20060102")+letterRandom(10))
		if err != nil {
			return err
		}
		edit := letterPoolEdit{
			Plan:    letterPlan{CodeDate: date, StampType: "求戳"},
			Items:   []letterItem{{Name: "明信片", StampName: s.stamp, Quantity: 2}},
			Members: []letterMember{{DisplayName: s.alias, Email: []string{"demo@example.invalid", "lin@example.invalid", "yu@example.invalid"}[j], ReturnAddress: "演示回邮地址", Quantities: []int{1}}},
		}
		if err = t.writePool(p, edit); err != nil {
			return err
		}
		if err = t.exec("UPDATE "+t.table("letters")+" SET created_at=? WHERE id=?", day.Format(time.DateTime), p.Letter.ID); err != nil {
			return err
		}
		if s.days > 0 {
			fields.SentDate = &date
			if j == 1 {
				fields.TrackingNumber = "DEMOOUTBOUND02"
				fields.ReturnTrackingNumber = "DEMORETURN02"
			}
			if err = t.edit(p, fields); err != nil {
				return err
			}
		}
		if j == 0 {
			receipt := letterReceipt{Package: true, Confirmed: true, Finish: true, ReceivedDate: day.AddDate(0, 0, 10).Format(time.DateOnly)}
			for _, u := range p.Units {
				receipt.UnitIDs = append(receipt.UnitIDs, u.ID)
			}
			if err = t.receive(p, receipt); err != nil {
				return err
			}
		}
	}
	return nil
}

const letterDemoSchema = `
PRAGMA foreign_keys=ON;
CREATE TABLE postmark_letters(
    id INTEGER PRIMARY KEY AUTOINCREMENT,letter_no TEXT UNIQUE,record_kind TEXT,institution_name TEXT,recipient_name TEXT,
    postal_code TEXT,address TEXT,requested_postmark TEXT,postcard_subject TEXT,tracking_number TEXT,return_tracking_number TEXT,return_address TEXT,
    notification_email TEXT,notes TEXT,mail_language TEXT,outbound_carrier TEXT,return_carrier TEXT,postmark_date TEXT,sent_date TEXT,
    delivered_date TEXT,returned_date TEXT,public_token TEXT UNIQUE,visitor_message TEXT,revision INTEGER DEFAULT 1,
    created_at TEXT DEFAULT CURRENT_TIMESTAMP,updated_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE postmark_destinations(letter_id INTEGER PRIMARY KEY REFERENCES postmark_letters ON DELETE CASCADE,scope TEXT,country TEXT);
CREATE TABLE postmark_notifications(letter_id INTEGER PRIMARY KEY REFERENCES postmark_letters ON DELETE CASCADE,status TEXT,last_error TEXT,language TEXT,sent_at TEXT,email TEXT,subject TEXT,body TEXT,attempts INT DEFAULT 0,attempted_at TEXT);
CREATE TABLE postmark_tracking_cache(letter_id INTEGER PRIMARY KEY REFERENCES postmark_letters ON DELETE CASCADE,fingerprint TEXT,attempted INTEGER,updated INTEGER DEFAULT 0,delivered INTEGER DEFAULT 0,result TEXT,last_error TEXT DEFAULT '');
CREATE TABLE postmark_return_tracking(letter_id INTEGER PRIMARY KEY REFERENCES postmark_letters ON DELETE CASCADE,fingerprint TEXT,attempted INTEGER,updated INTEGER DEFAULT 0,delivered INTEGER DEFAULT 0,result TEXT,last_error TEXT DEFAULT '');
CREATE TABLE postmark_pool_identities(id TEXT PRIMARY KEY,email TEXT UNIQUE COLLATE NOCASE,claimed_owner TEXT);
CREATE TABLE postmark_pool_shares(owner TEXT,letter_id INTEGER,participant_id TEXT REFERENCES postmark_pool_identities,payload TEXT,updated_at TEXT DEFAULT CURRENT_TIMESTAMP,PRIMARY KEY(owner,letter_id,participant_id));
CREATE TABLE postmark_pool_plans(letter_id INTEGER PRIMARY KEY REFERENCES postmark_letters ON DELETE CASCADE,expected_send_date TEXT,code_date TEXT,stamp_type TEXT DEFAULT '纪念',
    stamp_number TEXT DEFAULT '',contact_enabled INTEGER DEFAULT 0,contact_wechat TEXT DEFAULT '',contact_phone TEXT DEFAULT '',contact_address TEXT DEFAULT '',inventory_closed INTEGER DEFAULT 0,codes_printed INTEGER DEFAULT 0);
CREATE TABLE postmark_pool_items(id INTEGER PRIMARY KEY AUTOINCREMENT,letter_id INTEGER REFERENCES postmark_letters ON DELETE CASCADE,name TEXT,stamp_name TEXT,stamp_number TEXT,mailing_mode TEXT,quantity INTEGER);
CREATE TABLE postmark_pool_members(id INTEGER PRIMARY KEY AUTOINCREMENT,letter_id INTEGER REFERENCES postmark_letters ON DELETE CASCADE,participant_id TEXT,email TEXT,display_name TEXT,return_address TEXT,mail_language TEXT,UNIQUE(letter_id,participant_id));
CREATE TABLE postmark_pool_allocations(member_id INTEGER REFERENCES postmark_pool_members ON DELETE CASCADE,item_id INTEGER REFERENCES postmark_pool_items ON DELETE CASCADE,quantity INTEGER,PRIMARY KEY(member_id,item_id));
CREATE TABLE postmark_pool_notices(member_id INTEGER PRIMARY KEY REFERENCES postmark_pool_members ON DELETE CASCADE,status TEXT,last_error TEXT,sent_at TEXT,attempts INTEGER DEFAULT 0,attempted_at TEXT,email TEXT,subject TEXT,body TEXT,mail_language TEXT);
CREATE TABLE postmark_unit_sequences(prefix TEXT PRIMARY KEY,next_number INTEGER);
CREATE TABLE postmark_units(id INTEGER PRIMARY KEY AUTOINCREMENT,letter_id INTEGER REFERENCES postmark_letters ON DELETE CASCADE,item_id INTEGER REFERENCES postmark_pool_items ON DELETE CASCADE,
    member_id INTEGER REFERENCES postmark_pool_members ON DELETE SET NULL,code TEXT UNIQUE COLLATE NOCASE,public_token TEXT UNIQUE,received_date TEXT,delivered_date TEXT,origin_status TEXT DEFAULT 'pending',recipient_status TEXT DEFAULT 'pending');
CREATE TABLE postmark_unit_messages(id INTEGER PRIMARY KEY,letter_id INTEGER REFERENCES postmark_letters ON DELETE CASCADE,unit_id INTEGER REFERENCES postmark_units ON DELETE CASCADE,message TEXT,created_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE postmark_unit_events(id INTEGER PRIMARY KEY AUTOINCREMENT,unit_id INTEGER REFERENCES postmark_units ON DELETE CASCADE,stage TEXT,status TEXT,event_date TEXT,actor TEXT,deleted INTEGER DEFAULT 0,created_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE postmark_unit_event_audit(id INTEGER PRIMARY KEY AUTOINCREMENT,event_id INTEGER REFERENCES postmark_unit_events ON DELETE CASCADE,actor TEXT,action TEXT,old_value TEXT,new_value TEXT,created_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE postmark_dispatch_batches(id INTEGER PRIMARY KEY AUTOINCREMENT,batch_no TEXT UNIQUE,participant_id TEXT,display_name TEXT,email TEXT,return_address TEXT,carrier TEXT DEFAULT 'china-post',status TEXT DEFAULT 'draft',sent_date TEXT,tracking_number TEXT DEFAULT '',revision INTEGER DEFAULT 1,public_token TEXT UNIQUE,delivered_date TEXT,created_at TEXT DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE postmark_dispatch_entries(unit_id INTEGER PRIMARY KEY REFERENCES postmark_units,batch_id INTEGER REFERENCES postmark_dispatch_batches ON DELETE CASCADE);
CREATE TABLE postmark_batch_tracking(batch_id INTEGER PRIMARY KEY REFERENCES postmark_dispatch_batches ON DELETE CASCADE,fingerprint TEXT,attempted INTEGER,updated INTEGER DEFAULT 0,delivered INTEGER DEFAULT 0,result TEXT,last_error TEXT DEFAULT '');
`
