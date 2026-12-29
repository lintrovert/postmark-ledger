package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/search-schedule", searchSchedule, "root")
		s.Handle("PUT /api/search-schedule", searchSchedule, "root")
	})
}

type dailySearch struct {
	On       bool `json:"enabled"`
	Hour     int  `json:"hour"`
	Cap      int  `json:"daily_limit"`
	Interval int  `json:"interval_days"`
}
type searchMeter struct {
	Date   string `json:"date"`
	Used   int    `json:"used"`
	Last   string `json:"last"`
	Result string `json:"result"`
}
type watchReport struct {
	Time  int64         `json:"time"`
	State string        `json:"state"`
	Hits  []guideSource `json:"hits"`
}

func defaultSearch() dailySearch { return dailySearch{Hour: 8, Cap: 5, Interval: 1} }
func (v dailySearch) valid() bool {
	return v.Cap >= 1 && v.Cap <= 100 && v.Hour >= 0 && v.Hour < 24 && v.Interval >= 1 && v.Interval <= 30
}
func (b bookEntry) words() string {
	if !b.Online || !slices.Contains([]string{"branch", "area", "subject"}, b.Type) || !guideCityRE.MatchString(b.Region) || guideSensitiveRE.MatchString(b.Region) {
		return ""
	}
	if b.Office != "" && (!officeText.MatchString(b.Office) || !officeSuffix.MatchString(b.Office) || guideSensitiveRE.MatchString(b.Office)) {
		return ""
	}
	if b.Stamp != "" && !guidePublicPlace(b.Region, b.Stamp) {
		return ""
	}
	if b.Kind != "" && !slices.Contains([]string{"普通日戳", "风景日戳", "文化日戳"}, b.Kind) {
		return ""
	}
	text := strings.Join(strings.Fields(strings.Join([]string{b.Region, b.Office, b.Stamp, b.Kind}, " ")), " ")
	if agentPrivacy(text, nil) != nil || !agentText(text, 125) {
		return ""
	}
	return text + " 邮政局所 邮政日戳 启用 停用 受理函寄 公告"
}
func searchSchedule(c *RequestContext) error {
	if c.User.Demo {
		return apiError(403, "演示访客不可修改。")
	}
	if e := c.Server.ensureJournal(c.Context()); e != nil {
		return e
	}
	if c.R.Method == "PUT" {
		var in struct {
			dailySearch
			Rev      int64  `json:"revision"`
			Consent  bool   `json:"consent"`
			Password string `json:"current_password"`
		}
		if e := c.DecodeStrict(&in); e != nil {
			return e
		}
		if !in.valid() || in.On && !in.Consent {
			return apiError(422, "请核对查询频率、每日上限并确认费用。")
		}
		if e := c.confirmSystemChange(in.Password, "search_schedule", "settings"); e != nil {
			return e
		}
		if in.On && !c.Server.Demo {
			cfg, e := agentReadConfig(c)
			if e != nil {
				return e
			}
			if _, ok := guideProvider(cfg); !ok {
				return apiError(422, "请先保存有效的百炼联网搜索配置。")
			}
		}
		if e := c.write(func(tx *sql.Tx) error { return c.journalPut(tx, "policy", "web_watch", in.Rev, in.dailySearch) }); e != nil {
			return e
		}
	}
	policy := defaultSearch()
	rev, e := c.journalGet(c.Server.accounts, "policy", "web_watch", &policy)
	if e != nil {
		return e
	}
	var meter searchMeter
	if _, e = c.journalGet(c.Server.accounts, "policy", "web_usage", &meter); e != nil {
		return e
	}
	if meter.Date != letterToday() {
		meter.Used = 0
	}
	return c.JSON(200, map[string]any{"policy": policy, "usage": meter, "revision": rev, "demo": c.Server.Demo})
}

type watchJob struct {
	Owner, Install, Key string
	Entry               bookEntry
	Rev                 int64
}

func (s *Server) nextWatch(c *RequestContext, policy dailySearch) (watchJob, bool, error) {
	var found watchJob
	q := `SELECT b.owner,b.install_version,b.item_key,b.body,b.revision FROM postmark_journal b LEFT JOIN postmark_journal r ON r.owner=b.owner AND r.install_version=b.install_version AND r.kind='watch_result' AND r.item_key=b.item_key WHERE b.kind='book' AND b.body LIKE ? AND (r.updated IS NULL OR r.updated<?) ORDER BY COALESCE(r.updated,0),b.updated,b.item_key LIMIT 100`
	now := letterNow()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, letterZone)
	cut := start.AddDate(0, 0, 1-policy.Interval).Unix()
	rows, err := s.accounts.QueryContext(c.Context(), q, `%"online":true%`, cut)
	if err != nil {
		return found, false, err
	}
	var jobs []watchJob
	for rows.Next() {
		var j watchJob
		var raw string
		if e := rows.Scan(&j.Owner, &j.Install, &j.Key, &raw, &j.Rev); e != nil {
			rows.Close()
			return found, false, e
		}
		if json.Unmarshal([]byte(raw), &j.Entry) == nil && j.Entry.words() != "" {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	if e := rows.Err(); e != nil {
		return found, false, e
	}
	for _, j := range jobs {
		var user User
		e := c.write(func(tx *sql.Tx) error {
			var err error
			user, err = c.loadUser(tx, j.Owner, false)
			return err
		})
		if e == nil && user.install == j.Install && !user.Demo && user.Permissions["cards"] && user.Permissions["manage_records"] {
			return j, true, nil
		}
	}
	return found, false, nil
}

type watchFetch func(*RequestContext, agentConfig, string, string) (guideNative, error)

func (s *Server) searchCycle(ctx context.Context) error {
	if s.Demo {
		return nil
	}
	return s.runWatch(ctx, guideNativeSearch)
}
func (s *Server) runWatch(ctx context.Context, fetch watchFetch) error {
	root := s.backgroundContext(ctx)
	var policy dailySearch
	if _, e := root.journalGet(s.accounts, "policy", "web_watch", &policy); e != nil || !policy.On || !policy.valid() || letterNow().Hour() < policy.Hour {
		return nil
	}
	cfg, e := agentReadConfig(root)
	if e != nil {
		return e
	}
	provider, ok := guideProvider(cfg)
	if !ok && !s.Demo {
		return nil
	}
	job, ok, e := s.nextWatch(root, policy)
	if !ok || e != nil {
		return e
	}
	subscriber := *root
	subscriber.User = User{ID: job.Owner, install: job.Install, Root: job.Owner == "root"}
	var receipt watchReport
	var version int64
	var meter searchMeter
	var paid bool
	// 在数据库事务中先占用站点额度和订阅时隙，多进程、重启或超时不能重复计费。
	e = root.write(func(tx *sql.Tx) error {
		var active string
		if err := tx.QueryRowContext(ctx, "SELECT body FROM postmark_journal WHERE owner='root' AND install_version=? AND kind='policy' AND item_key='web_watch'"+s.lock(), root.User.install).Scan(&active); err != nil {
			return err
		}
		var live dailySearch
		if json.Unmarshal([]byte(active), &live) != nil || live != policy {
			return nil
		}
		actual, err := root.loadUser(tx, job.Owner, false)
		if err != nil || actual.Demo || actual.install != job.Install || !actual.Permissions["cards"] || !actual.Permissions["manage_records"] {
			return nil
		}
		subscriber.User = actual
		var entry bookEntry
		current, err := subscriber.journalGet(tx, "book", job.Key, &entry)
		if err != nil || current != job.Rev || entry.words() == "" {
			return err
		}
		daily, err := root.journalGet(tx, "policy", "web_usage", &meter)
		if err != nil {
			return err
		}
		if meter.Date != letterToday() {
			meter = searchMeter{Date: letterToday()}
		}
		if meter.Used >= live.Cap {
			return nil
		}
		rev, err := subscriber.journalGet(tx, "watch_result", job.Key, &receipt)
		if err != nil {
			return err
		}
		if rev > 0 && time.Unix(receipt.Time, 0).In(letterZone).Format(time.DateOnly) >= shiftDate(letterToday(), 1-policy.Interval) {
			return nil
		}
		if e := agentLimit(&subscriber, "guide", 8); e != nil {
			return nil
		}
		meter.Used++
		meter.Last = letterNow().Format(time.DateTime)
		meter.Result = "查询中"
		if e := root.journalPut(tx, "policy", "web_usage", daily, meter); e != nil {
			return e
		}
		receipt.Time = time.Now().Unix()
		receipt.State = "running"
		version = rev + 1
		if e := subscriber.journalPut(tx, "watch_result", job.Key, rev, receipt); e != nil {
			return e
		}
		paid = true
		return nil
	})
	if e != nil || !paid {
		return e
	}
	data, err := fetch(&subscriber, provider, officeListPrompt, job.Entry.words())
	if err != nil {
		receipt.State = "failed"
		meter.Result = "查询失败，保留上次线索"
	} else {
		receipt.State = "done"
		meter.Result = "已完成"
		var hits []guideSource
		for _, src := range sourceIndex(data) {
			text := src.Title + " " + data.articles[src.Index]
			entry := job.Entry
			if !agentHas(text, "日戳", "风景戳", "邮戳", "盖戳", "文化戳") || !agentHas(text, entry.Region, strings.TrimSuffix(entry.Region, "市")) || addressListing(src) {
				continue
			}
			if entry.Office != "" && !strings.Contains(text, entry.Office) || entry.Stamp != "" && !strings.Contains(text, entry.Stamp) || entry.Kind != "" && !hasMarkKind(text, entry.Kind) {
				continue
			}
			hits = append(hits, src)
			if len(hits) >= 6 {
				break
			}
		}
		receipt.Hits = hits
	}
	post, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	independent := s.backgroundContext(post)
	subscriber.R = independent.R
	return independent.write(func(tx *sql.Tx) error {
		var saved searchMeter
		n, err := independent.journalGet(tx, "policy", "web_usage", &saved)
		if err != nil {
			return err
		}
		if saved.Date == meter.Date && saved.Used == meter.Used {
			if err = independent.journalPut(tx, "policy", "web_usage", n, meter); err != nil {
				return err
			}
		}
		var original bookEntry
		current, err := subscriber.journalGet(tx, "book", job.Key, &original)
		if err != nil || current != job.Rev || !original.Online {
			return err
		}
		return subscriber.journalPut(tx, "watch_result", job.Key, version, receipt)
	})
}
