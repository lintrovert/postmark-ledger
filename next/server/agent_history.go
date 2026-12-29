package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/agent/history", agentHistory, "cards", "manage_records")
		s.Handle("DELETE /api/agent/history", agentHistory, "cards", "manage_records")
	})
}

type conversationTurn struct {
	ID      int64         `json:"id"`
	Created int64         `json:"created"`
	Message string        `json:"message"`
	Answer  agentResponse `json:"answer"`
}

const chatTable = "postmark_agent_history"

func historyStore(c *RequestContext) (*sql.DB, cipher.AEAD, error) {
	unavailable := apiError(503, "对话历史暂不可用，请检查站点加密配置和数据表。")
	if c.User.ID == "" || c.User.Demo {
		return nil, nil, apiError(403, "此账号不保存对话。")
	}
	var key cipher.AEAD
	db := c.Server.accounts
	if c.Server.Demo {
		v, ok := c.Server.State.Load("history.demo.master")
		if !ok {
			k := make([]byte, 32)
			if _, err := rand.Read(k); err != nil {
				return nil, nil, unavailable
			}
			block, err := aes.NewCipher(k)
			if err != nil {
				return nil, nil, unavailable
			}
			master, err := cipher.NewGCMWithRandomNonce(block)
			if err != nil {
				return nil, nil, unavailable
			}
			v, _ = c.Server.State.LoadOrStore("history.demo.master", master)
		}
		key = v.(cipher.AEAD)
	} else {
		master, err := agentMaster()
		if err != nil || master == nil {
			return nil, nil, unavailable
		}
		key = master
	}
	if _, ok := c.Server.State.Load("history.ready"); !ok && !c.Server.postgres() {
		q := "CREATE TABLE IF NOT EXISTS " + chatTable + " (id BIGINT PRIMARY KEY AUTO_INCREMENT,owner VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,install_version VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,conversation CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,created_at BIGINT NOT NULL,payload MEDIUMBLOB NOT NULL,KEY by_owner(owner,install_version,conversation,id)) ENGINE=InnoDB"
		if c.Server.Demo {
			q = "CREATE TABLE IF NOT EXISTS " + chatTable + " (id INTEGER PRIMARY KEY AUTOINCREMENT,owner TEXT NOT NULL,install_version TEXT NOT NULL,conversation TEXT NOT NULL,created_at INTEGER NOT NULL,payload BLOB NOT NULL)"
		}
		if _, err := db.ExecContext(c.Context(), q); err != nil {
			return nil, nil, unavailable
		}
		c.Server.State.Store("history.ready", true)
	}
	return db, key, nil
}

func historyScope(c *RequestContext, room string) []byte {
	return []byte("postmark:history:v1:" + c.User.ID + ":" + c.User.install + ":" + room)
}
func saveTurn(c *RequestContext, in agentInput, answer agentResponse) error {
	if in.Message == "" || in.Conversation == "" || in.Review != nil || c.User.Demo {
		return nil
	}
	db, key, err := historyStore(c)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(conversationTurn{Message: in.Message, Answer: answer})
	if err != nil {
		return err
	}
	encrypted := key.Seal(nil, nil, raw, historyScope(c, in.Conversation))
	_, err = db.ExecContext(c.Context(), "INSERT INTO "+chatTable+" (owner,install_version,conversation,created_at,payload) VALUES(?,?,?,?,?)", c.User.ID, c.User.install, in.Conversation, time.Now().Unix(), encrypted)
	return err
}

func agentHistory(c *RequestContext) error {
	q := c.R.URL.Query()
	room := q.Get("conversation")
	if room != "" && !letterTokenPattern.MatchString(room) || len(q["conversation"]) > 1 || len(q["before"]) > 1 {
		return apiError(422, "对话编号无效。")
	}
	db, key, err := historyStore(c)
	if err != nil {
		return err
	}
	scope := "owner=? AND install_version=?"
	args := []any{c.User.ID, c.User.install}
	if c.R.Method == "DELETE" {
		if room == "" {
			return apiError(422, "请指定一段对话。")
		}
		if _, err = db.ExecContext(c.Context(), "DELETE FROM "+chatTable+" WHERE "+scope+" AND conversation=?", append(args, room)...); err != nil {
			return err
		}
		return c.JSON(200, map[string]bool{"deleted": true})
	}
	before := int64(1<<63 - 1)
	if q.Get("before") != "" {
		before, err = strconv.ParseInt(q.Get("before"), 10, 64)
		if err != nil || before < 1 {
			return apiError(422, "历史记录页码无效。")
		}
	}
	var statement string
	if room == "" {
		statement = "SELECT h.id,h.conversation,h.created_at,h.payload FROM " + chatTable + " h JOIN (SELECT MAX(id) most_recent FROM " + chatTable + " WHERE " + scope + " GROUP BY conversation HAVING MAX(id)<? ORDER BY most_recent DESC LIMIT 31) recent ON h.id=recent.most_recent ORDER BY h.id DESC"
	} else {
		statement = "SELECT id,conversation,created_at,payload FROM " + chatTable + " WHERE " + scope + " AND conversation=? AND id<? ORDER BY id DESC LIMIT 31"
		args = append(args, room)
	}
	rows, err := db.QueryContext(c.Context(), statement, append(args, before)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []any{}
	next := int64(0)
	for rows.Next() {
		if len(items) == 30 {
			break
		}
		var id, created int64
		var session string
		var blob []byte
		if err = rows.Scan(&id, &session, &created, &blob); err != nil {
			return err
		}
		var turn conversationTurn
		raw, e := key.Open(nil, nil, blob, historyScope(c, session))
		if e != nil || json.Unmarshal(raw, &turn) != nil {
			return apiError(503, "历史对话解密失败，请检查原站加密主密钥。")
		}
		turn.ID, turn.Created = id, created
		if room == "" {
			title := []rune(strings.Join(strings.Fields(turn.Message), " "))
			if len(title) > 55 {
				title = append(title[:55], '…')
			}
			items = append(items, map[string]any{"conversation": session, "title": string(title), "created": created})
		} else {
			items = append(items, turn)
		}
		next = id
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(items) < 30 {
		next = 0
	}
	if room != "" {
		slices.Reverse(items)
	}
	return c.JSON(200, map[string]any{"items": items, "before": next})
}
