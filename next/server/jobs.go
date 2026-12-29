package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

type trackHealth struct {
	Last       int64  `json:"last"`
	Success    int    `json:"success"`
	Failed     int    `json:"failed"`
	Note       string `json:"note"`
	Resume     int64  `json:"resume"`
	owner, leg int
	after      int64
}

func (s *Server) trackingHealth() trackHealth {
	v, _ := s.State.Load("tracking.health")
	health, _ := v.(trackHealth)
	return health
}

type jobSink struct{ header http.Header }

func (j jobSink) Header() http.Header         { return j.header }
func (j jobSink) Write(p []byte) (int, error) { return len(p), nil }
func (j jobSink) WriteHeader(int)             {}
func (s *Server) backgroundContext(ctx context.Context) *RequestContext {
	req, _ := http.NewRequestWithContext(ctx, "POST", "http://localhost/", nil)
	return &RequestContext{R: req, Server: s, DB: s.accounts, W: jobSink{make(http.Header)}, User: User{ID: "root", Root: true, install: s.rootVersion, Username: s.rootUsername, Permissions: allPermissions()}}
}

// 页面与内置调度共享查件时隙。管理员明确选择内置方式后才会出站。
func (s *Server) scheduledOptions(c *RequestContext) (trackingOptions, bool, error) {
	var cfg trackingOptions
	err := s.accounts.QueryRowContext(c.Context(), `SELECT provider,auto_enabled,participant_refresh,interval_minutes,plain_prefixes FROM postmark_tracking_settings WHERE id=1`).Scan(&cfg.Provider, &cfg.AutoEnabled, &cfg.ParticipantRefresh, &cfg.Interval, &cfg.Prefixes)
	if err != nil || !cfg.AutoEnabled {
		return cfg, false, err
	}
	if err = cfg.validate(); err != nil {
		return cfg, false, err
	}
	if err = s.ensureJournal(c.Context()); err != nil {
		return cfg, false, err
	}
	var internal bool
	_, err = c.journalGet(s.accounts, "policy", "tracking", &internal)
	return cfg, internal, err
}

func (s *Server) trackingCycle(ctx context.Context) error {
	c := s.backgroundContext(ctx)
	opt, on, err := s.scheduledOptions(c)
	if err != nil || !on {
		return err
	}
	h := s.trackingHealth()
	now := time.Now().Unix()
	if h.Resume > now {
		return nil
	}
	h.Last, h.Success, h.Failed, h.Resume = now, 0, 0, 0
	h.Note = "已检查到期运单"
	defer func() { s.State.Store("tracking.health", h) }()
	secret, configured := trackingCredentials(opt.Provider)
	if !s.Demo && !configured {
		h.Note = "服务商凭据不可用"
		return nil
	}
	owners := []string{"root"}
	if !s.Demo {
		rows, e := s.accounts.QueryContext(ctx, "SELECT id FROM qsl_platform_users WHERE status='active' AND database_name IS NOT NULL AND LOWER(username)<>'demo' ORDER BY id")
		if e != nil {
			return e
		}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			if userIDPattern.MatchString(id) {
				owners = append(owners, id)
			}
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			return e
		}
	}
	legs := []string{"outbound", "return", "batch"}
	// 分账号、分行程轮转，单次最多发送 12 个请求，避免大量历史单据同时占用资源。
	for visit := 0; visit < min(len(owners)*3, 24) && h.Success+h.Failed < 12; visit++ {
		if ctx.Err() != nil || s.data.busy.Load() {
			return ctx.Err()
		}
		h.owner %= len(owners)
		owner, leg := owners[h.owner], legs[h.leg]
		spec := trackingLegs[leg]
		type todo struct {
			id    int64
			batch string
		}
		todoList, e := withLetters(c, false, func(t *letterStore) ([]todo, error) {
			store, e := t.ownerStore(owner)
			if e != nil {
				return nil, e
			}
			extra := "''"
			where := " AND l.record_kind='postmark'"
			if leg == "batch" {
				extra = "l.batch_no"
				where = " AND l.status='sent'"
			}
			if leg == "outbound" {
				where += " AND l.delivered_date IS NULL"
			}
			query := "SELECT l.id," + extra + " FROM " + store.table(spec.table) + " l LEFT JOIN " + store.table(spec.cache) + " t ON l.id=t." + spec.key + " WHERE l.id>? AND l.sent_date IS NOT NULL AND l." + spec.finished + " IS NULL AND l." + spec.number + "<>'' AND (t.attempted IS NULL OR (t.delivered=0 AND t.attempted<=?))" + where + " ORDER BY l.id LIMIT 40"
			list := []todo{}
			e = store.each(query, func(rows *sql.Rows) error {
				var row todo
				if err := rows.Scan(&row.id, &row.batch); err != nil {
					return err
				}
				list = append(list, row)
				return nil
			}, h.after, now-int64(opt.Interval)*60)
			return list, e
		})
		if e != nil {
			h.Note = "部分账号读取失败，稍后重查"
			h.Failed++
		}
		for _, row := range todoList {
			if ctx.Err() != nil || s.data.busy.Load() || h.Success+h.Failed >= 12 {
				return ctx.Err()
			}
			latest, enabled, e := s.scheduledOptions(c)
			if e != nil || !enabled || latest != opt {
				return e
			}
			h.after = row.id
			q := trackingQuery{owner: owner, leg: leg, batch: row.batch, id: row.id, allow: true, admin: true, scheduled: true, configured: true, options: opt}
			if e = q.refresh(c, secret); e == nil {
				h.Success++
				continue
			}
			var issue *httpError
			if errors.As(e, &issue) && (issue.status == 422 || issue.status == 409 || issue.status == 429) {
				continue
			}
			h.Failed++
			h.Note = "查件失败，保留原轨迹。按间隔重试"
			if h.Failed >= 3 {
				h.Resume = now + int64(opt.Interval)*60
				h.Note = "多次查询失败，已暂停至下个查询间隔"
				return nil
			}
		}
		if len(todoList) == 40 {
			return nil
		}
		h.after = 0
		h.leg = (h.leg + 1) % 3
		if h.leg == 0 {
			h.owner++
		}
	}
	return nil
}

func (s *Server) runBackground(ctx context.Context, interval time.Duration, job func(context.Context) error) func() {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTicker(interval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if s.data.busy.Load() || !s.data.gate.TryRLock() {
					continue
				}
				func() {
					defer s.data.gate.RUnlock()
					task, cancel := context.WithTimeout(ctx, 45*time.Second)
					defer cancel()
					if err := job(task); err != nil && interval == time.Minute {
						h := s.trackingHealth()
						h.Last = time.Now().Unix()
						h.Note = "本轮未完成，稍后再次检查"
						s.State.Store("tracking.health", h)
					}
				}()
			}
		}
	}()
	return func() { stop(); <-done }
}
