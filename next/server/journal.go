package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const journalMySQL = `CREATE TABLE IF NOT EXISTS postmark_journal (
 owner VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 kind VARCHAR(24) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 item_key VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 revision BIGINT NOT NULL, updated BIGINT NOT NULL,
 body MEDIUMTEXT NOT NULL, PRIMARY KEY(owner,install_version,kind,item_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`
const journalPortable = `CREATE TABLE IF NOT EXISTS postmark_journal (
    owner VARCHAR(32) NOT NULL,
    install_version VARCHAR(64) NOT NULL,
    kind VARCHAR(24) NOT NULL,
    item_key VARCHAR(64) NOT NULL,
    revision BIGINT NOT NULL,
    updated BIGINT NOT NULL,
    body TEXT NOT NULL,
    PRIMARY KEY (owner,install_version,kind,item_key)
)`

// 仅存储个人工作记录和独立的站点策略。旧站按需创建，不改动原业务表。
func (s *Server) ensureJournal(ctx context.Context) error {
	if v, _ := s.State.Load("journal.ready"); v == s.accounts {
		return nil
	}
	ddl := journalMySQL
	if s.postgres() || s.Demo {
		ddl = journalPortable
	}
	var one int
	if err := s.accounts.QueryRowContext(ctx, "SELECT 1 FROM postmark_journal LIMIT 1").Scan(&one); err != nil && err != sql.ErrNoRows {
		if _, err = s.accounts.ExecContext(ctx, ddl); err != nil {
			return apiError(503, "工作记录不可用，请核对数据库建表权限。")
		}
	}
	s.State.Store("journal.ready", s.accounts)
	return nil
}

type journalRow struct {
	Progress *collectionMatch `json:"progress,omitempty"`
	Key      string           `json:"key"`
	Revision int64            `json:"revision"`
	Updated  int64            `json:"updated"`
	Body     json.RawMessage  `json:"body"`
}

func (c *RequestContext) journalList(kind string) ([]journalRow, error) {
	if err := c.Server.ensureJournal(c.Context()); err != nil {
		return nil, err
	}
	rows, err := c.Server.accounts.QueryContext(c.Context(), `SELECT item_key,revision,updated,body FROM postmark_journal WHERE owner=? AND install_version=? AND kind=? ORDER BY updated DESC,item_key`, c.User.ID, c.User.install, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []journalRow{}
	for rows.Next() {
		var r journalRow
		var body string
		if err = rows.Scan(&r.Key, &r.Revision, &r.Updated, &body); err != nil {
			return nil, err
		}
		if !json.Valid([]byte(body)) {
			return nil, errors.New("工作记录格式有误")
		}
		r.Body = json.RawMessage(body)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (c *RequestContext) journalGet(db schemaReader, kind, key string, dest any) (int64, error) {
	var raw string
	var revision int64
	err := db.QueryRowContext(c.Context(), `SELECT revision,body FROM postmark_journal WHERE owner=? AND install_version=? AND kind=? AND item_key=?`, c.User.ID, c.User.install, kind, key).Scan(&revision, &raw)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return revision, json.Unmarshal([]byte(raw), dest)
}

func (c *RequestContext) journalPut(tx *sql.Tx, kind, key string, version int64, v any) error {
	if c.User.ID == "" || c.User.install == "" || c.User.Demo {
		return apiError(403, "请使用可写账号。")
	}
	if len(key) > 64 || key == "" || version < 0 {
		return apiError(422, "记录标识无效。")
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(raw) > 65536 {
		return apiError(422, "记录过长，请缩短内容。")
	}
	now := time.Now().Unix()
	var res sql.Result
	if v == nil {
		res, err = tx.ExecContext(c.Context(), `DELETE FROM postmark_journal WHERE owner=? AND install_version=? AND kind=? AND item_key=? AND revision=?`, c.User.ID, c.User.install, kind, key, version)
	} else if version == 0 {
		res, err = tx.ExecContext(c.Context(), c.Server.insertIgnore()+`postmark_journal(owner,install_version,kind,item_key,revision,updated,body) VALUES(?,?,?,?,1,?,?)`, c.User.ID, c.User.install, kind, key, now, string(raw))
	} else {
		res, err = tx.ExecContext(c.Context(), `UPDATE postmark_journal SET body=?,updated=?,revision=revision+1 WHERE owner=? AND install_version=? AND kind=? AND item_key=? AND revision=?`, string(raw), now, c.User.ID, c.User.install, kind, key, version)
	}
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return apiError(409, "记录已变化，请刷新后再试。")
	}
	return nil
}
