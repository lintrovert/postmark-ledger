package main

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/stamp-book", stampBook, "cards")
		s.Handle("POST /api/stamp-book", stampBook, "cards", "manage_records")
		s.Handle("DELETE /api/stamp-book", stampBook, "cards", "manage_records")
		s.Handle("POST /api/agent/import", importGuide, "cards", "manage_records")
	})
}

// 每条订阅只在当前账号及安装版本内生效。网页线索不写入共享图鉴。
type bookEntry struct {
	Online bool   `json:"online,omitempty"`
	Manual bool   `json:"manual_state,omitempty"`
	Type   string `json:"type"`
	Region string `json:"region"`
	Office string `json:"office"`
	Stamp  string `json:"stamp_name"`
	Kind   string `json:"stamp_kind"`
	Number string `json:"stamp_no"`
	State  string `json:"state"`
	From   string `json:"valid_from"`
	Until  string `json:"valid_until"`
	Source string `json:"source_url"`
	Note   string `json:"note"`
	Remind int    `json:"remind_days"`
}

func (b *bookEntry) validate() error {
	for _, p := range []*string{&b.Office, &b.Region, &b.Stamp, &b.Kind, &b.Number, &b.Source, &b.Note} {
		*p = strings.TrimSpace(*p)
	}
	if !agentText(b.Office, 100) || !agentText(b.Region, 80) || !agentText(b.Stamp, 160) || !agentText(b.Number, 60) || !agentText(b.Note, 600) || !slices.Contains([]string{"", "普通日戳", "风景日戳", "文化日戳"}, b.Kind) ||
		!slices.Contains([]string{"", "wanted", "sent", "got", "missing"}, b.State) || b.Remind < 0 || b.Remind > 180 {
		return apiError(422, "请检查收藏内容、戳种及提醒天数。")
	}
	if b.Online && b.words() == "" {
		return apiError(422, "联网订阅仅接受明确的公开地区、邮局或戳名，不可填写私人资料。")
	}
	if b.From != "" && !letterValidDate(b.From) || b.Until != "" && !letterValidDate(b.Until) || b.From != "" && b.Until != "" && b.From > b.Until {
		return apiError(422, "有效日期无效。")
	}
	if b.Source != "" {
		clean := referenceURL(b.Source)
		if clean == "" {
			return apiError(422, "请使用公开攻略的 HTTPS 原文链接。")
		}
		b.Source = clean
	}
	switch b.Type {
	case "wish", "note":
		if b.Stamp == "" && b.Office == "" && b.Source == "" {
			return apiError(422, "请填写戳名、邮局或公开资料链接。")
		}
	case "area":
		if b.Region == "" {
			return apiError(422, "请填写关注地区。")
		}
	case "branch":
		if b.Office == "" {
			return apiError(422, "请填写关注邮局。")
		}
	case "subject":
		if b.Stamp == "" && b.Kind == "" {
			return apiError(422, "请填写戳名或选择戳种。")
		}
	default:
		return apiError(422, "未知的收藏类型。")
	}
	return nil
}
func (b bookEntry) key() string {
	tag := []string{b.Type, b.Region, b.Office, b.Stamp, b.Kind, b.Number}
	if b.Type == "note" {
		tag = append(tag, b.Source)
	}
	return authDigest(strings.Join(tag, "\x00"))
}

type stampAlert struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

func stampBook(c *RequestContext) error {
	if c.User.Demo {
		return apiError(403, "访客无法保存个人收藏。")
	}
	if c.R.Method == "GET" {
		records, err := c.journalList("book")
		if err != nil {
			return err
		}
		if err := collectionProgress(c, records); err != nil {
			return err
		}
		alerts, err := stampAlerts(c, records)
		var policy dailySearch
		root := c.Server.backgroundContext(c.Context())
		_, _ = root.journalGet(c.Server.accounts, "policy", "web_watch", &policy)
		report, _ := c.journalList("watch_result")
		active := map[string]bool{}
		for _, r := range records {
			var item bookEntry
			if json.Unmarshal(r.Body, &item) == nil && item.Online {
				active[r.Key] = true
			}
		}
		report = slices.DeleteFunc(report, func(v journalRow) bool { return !active[v.Key] })
		return c.JSON(200, map[string]any{"records": records, "reports": report, "online_allowed": policy.On, "alerts": alerts, "unavailable": err != nil})
	}
	var input struct {
		Key      string    `json:"key"`
		Revision int64     `json:"revision"`
		Entry    bookEntry `json:"entry"`
	}
	if err := c.DecodeStrict(&input); err != nil {
		return err
	}
	if err := c.Server.ensureJournal(c.Context()); err != nil {
		return err
	}
	var value any
	if c.R.Method == "DELETE" {
		if !inviteHashRE.MatchString(input.Key) || input.Revision < 1 {
			return apiError(422, "请指定收藏记录。")
		}
	} else {
		if err := input.Entry.validate(); err != nil {
			return err
		}
		if input.Key == "" && input.Revision == 0 {
			input.Key = input.Entry.key()
		} else if input.Key != input.Entry.key() || input.Revision < 1 {
			return apiError(422, "收藏内容已变化，请重新打开。")
		}
		value = input.Entry
	}
	err := c.write(func(tx *sql.Tx) error {
		if input.Revision == 0 {
			var n int
			if err := tx.QueryRowContext(c.Context(), "SELECT COUNT(*) FROM postmark_journal WHERE owner=? AND install_version=? AND kind='book'", c.User.ID, c.User.install).Scan(&n); err != nil {
				return err
			}
			if n >= 2000 {
				return apiError(422, "已达收藏上限，请先整理。")
			}
		}
		if input.Entry.Online && value != nil {
			var policy dailySearch
			root := c.Server.backgroundContext(c.Context())
			if _, err := root.journalGet(tx, "policy", "web_watch", &policy); err != nil {
				return err
			}
			if !policy.On {
				return apiError(422, "管理员尚未允许定期联网检索，请改为站内提醒。")
			}
		} else {
			if _, err := tx.ExecContext(c.Context(), "DELETE FROM postmark_journal WHERE owner=? AND install_version=? AND kind='watch_result' AND item_key=?", c.User.ID, c.User.install, input.Key); err != nil {
				return err
			}
		}
		return c.journalPut(tx, "book", input.Key, input.Revision, value)
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"key": input.Key, "revision": input.Revision + 1})
}

func matchesWatch(w bookEntry, region, office, stamp, kind string) bool {
	if w.Region != "" && !strings.Contains(region, w.Region) {
		return false
	}
	if w.Office != "" && !strings.Contains(office, w.Office) {
		return false
	}
	if w.Kind != "" && atlasKind(kind) != w.Kind {
		return false
	}
	if w.Stamp != "" && !strings.Contains(stamp, w.Stamp) {
		return false
	}
	return true
}

func stampAlerts(c *RequestContext, records []journalRow) ([]stampAlert, error) {
	type watch struct {
		item  bookEntry
		since string
	}
	var watches []watch
	seen := map[string]bool{}
	alerts := []stampAlert{}
	add := func(id, title, msg string) {
		if !seen[id] && len(alerts) < 100 {
			alerts = append(alerts, stampAlert{id, title, msg})
			seen[id] = true
		}
	}
	now := letterNow()
	today := letterToday()
	earliest := ""
	for _, r := range records {
		var b bookEntry
		if err := json.Unmarshal(r.Body, &b); err != nil {
			return alerts, err
		}
		if b.Type == "wish" || b.Type == "note" {
			if b.State == "got" || r.Progress != nil && r.Progress.State == "got" {
				continue
			}
			edge := now.AddDate(0, 0, b.Remind).Format(time.DateOnly)
			title := strings.TrimSpace(b.Office + " " + b.Stamp)
			if b.From >= today && b.From <= edge {
				add("start:"+r.Key+":"+b.From, title, b.From+" 启用")
			}
			if b.Until >= today && b.Until <= edge {
				add("end:"+r.Key+":"+b.Until, title, b.Until+" 截止，请核对函寄期限")
			}
			continue
		}
		stamp := dbTime(time.Unix(r.Updated, 0))
		if earliest == "" || stamp < earliest {
			earliest = stamp
		}
		watches = append(watches, watch{b, stamp})
	}
	if len(watches) > 0 {
		for _, sig := range findSignals(c) {
			for _, w := range watches {
				if dbTime(time.Unix(sig.Verified, 0)) >= w.since && matchesWatch(w.item, sig.Region, sig.Office, sig.Mark.Name, sig.Mark.Kind) {
					add("source:"+signalKey(sig), sig.Office+" · "+sig.Mark.Name, "新增线索 · "+sig.Mark.Kind)
					break
				}
			}
		}
	}
	if len(watches) == 0 {
		return alerts, nil
	}
	db, err := atlasDB(c)
	if err != nil {
		return alerts, err
	}
	rows, err := db.QueryContext(c.Context(), `SELECT id,province,city,district,office_name,stamp_name,stamp_kind,updated_at FROM postmark_atlas_shared WHERE visibility='approved' AND updated_at>=? ORDER BY updated_at DESC,id DESC LIMIT 2000`, earliest)
	if err != nil {
		return alerts, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, prov, city, district, office, stamp, kind, updated string
		if err = rows.Scan(&id, &prov, &city, &district, &office, &stamp, &kind, &updated); err != nil {
			return alerts, err
		}
		for _, w := range watches {
			if updated >= w.since && matchesWatch(w.item, prov+city+district, office, stamp, kind) {
				add("atlas:"+id+":"+updated, office+" · "+stamp, atlasKind(kind)+" · 图鉴新增或修订 "+strings.Split(updated, " ")[0])
				break
			}
		}
	}
	if err = rows.Err(); err != nil {
		return alerts, err
	}
	for _, it := range recentStamps(c) {
		for _, w := range watches {
			if dbTime(it.at) >= w.since && matchesWatch(w.item, it.region, it.office, it.mark.Name, it.mark.Kind) {
				add("web:"+it.id+":"+it.mark.Kind+":"+it.mark.Name, it.office+" · "+it.mark.Name, "近期查询发现 · "+it.mark.Kind)
				break
			}
		}
	}
	return alerts, nil
}
