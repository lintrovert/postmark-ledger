package main

import (
	"database/sql"
	"regexp"
	"time"
)

var inviteHashRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

// 邀请码只在签发时显示一次。管理页只显示状态、有效期和编号。
func (c *RequestContext) consumeInvite(tx *sql.Tx, id, code string) error {
	ctx := c.Context()
	hash := authDigest(code)
	var issuer string
	err := tx.QueryRowContext(ctx, `SELECT issuer FROM qsl_platform_invites WHERE token_hash=? AND used_by IS NULL AND revoked=0 AND banned=0 AND deleted=0 AND expires_at>?`+c.Server.lock(), hash, dbTime(time.Now())).Scan(&issuer)
	if err == sql.ErrNoRows {
		return apiError(422, "邀请码无效、已使用或已过期。")
	}
	if err != nil {
		return err
	}
	if issuer != "root" {
		if err = canIssueInvite(c, tx, issuer); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_invites SET used_by=? WHERE token_hash=?", id, hash); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO qsl_platform_audit(actor,action,target,details,created_at) VALUES(?,'use_invite',?,'{}',?)", id, hash, dbTime(time.Now()))
	return err
}

func canIssueInvite(c *RequestContext, tx *sql.Tx, issuer string) error {
	var enabled bool
	err := tx.QueryRowContext(c.Context(), "SELECT can_invite FROM qsl_platform_users WHERE id=? AND status='active'"+c.Server.lock(), issuer).Scan(&enabled)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if !enabled {
		return apiError(403, "成员邀请权限未开通或已失效。")
	}
	return nil
}

func (c *RequestContext) issueInvite() error {
	ctx := c.Context()
	var days int
	code := sessionToken()[:24]
	hash := authDigest(code)
	err := c.write(func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, c.Server.insertIgnore()+"qsl_platform_settings(id) VALUES(1)"); err != nil {
			return err
		}
		var enabled bool
		if err := tx.QueryRowContext(ctx, "SELECT invites_enabled,invite_days FROM qsl_platform_settings WHERE id=1"+c.Server.lock()).Scan(&enabled, &days); err != nil {
			return err
		}
		if !enabled || days < 1 || days > 3650 {
			return apiError(422, "管理员已停用邀请码注册。")
		}
		if !c.User.Root {
			if err := canIssueInvite(c, tx, c.User.ID); err != nil {
				return err
			}
		}
		now := time.Now()
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM qsl_platform_invites WHERE issuer=? AND created_at>?", c.User.ID, dbTime(now.Add(-24*time.Hour))).Scan(&count); err != nil {
			return err
		}
		if count >= 20 {
			return apiError(429, "每个账号每天最多创建 20 个邀请码。")
		}
		expires := dbTime(now.Add(time.Duration(days) * 24 * time.Hour))
		if _, err := tx.ExecContext(ctx, "INSERT INTO qsl_platform_invites(token_hash,issuer,expires_at,created_at) VALUES(?,?,?,?)", hash, c.User.ID, expires, dbTime(now)); err != nil {
			return err
		}
		return c.audit(tx, "invite", hash, map[string]string{"expires_at": expires})
	})
	if err != nil {
		return err
	}
	return c.JSON(201, map[string]any{"code": code, "expires_in_days": days})
}

func (c *RequestContext) updateInvite(action, hash, expires string) error {
	if !inviteHashRE.MatchString(hash) {
		return apiError(422, "邀请码编号无效。")
	}
	ctx := c.Context()
	err := c.write(func(tx *sql.Tx) error {
		var issuer string
		var deleted, used bool
		err := tx.QueryRowContext(ctx, "SELECT issuer,deleted,(used_by IS NOT NULL) FROM qsl_platform_invites WHERE token_hash=?"+c.Server.lock(), hash).Scan(&issuer, &deleted, &used)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if deleted || err == sql.ErrNoRows || (!c.User.Root && (issuer != c.User.ID || action != "delete_invite" && action != "revoke_invite")) {
			return apiError(403, "无权操作该邀请码。")
		}
		details := map[string]string{}
		if action == "invite_expiry" {
			t, err := time.Parse("2006-01-02T15:04", expires)
			if err != nil || used || !t.After(time.Now()) {
				return apiError(422, "未使用的邀请码可延期至未来的 UTC 时间。")
			}
			if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_invites SET expires_at=? WHERE token_hash=?", dbTime(t), hash); err != nil {
				return err
			}
			details["expires_at"] = dbTime(t)
		} else {
			change := map[string]string{"revoke_invite": "revoked=1", "delete_invite": "deleted=1,revoked=1", "ban_invite": "banned=1", "unban_invite": "banned=0"}[action]
			if change == "" {
				return apiError(422, "邀请码操作无效。")
			}
			if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_invites SET "+change+" WHERE token_hash=?", hash); err != nil {
				return err
			}
		}
		return c.audit(tx, action, hash, details)
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]bool{"ok": true})
}

func invites(c *RequestContext) error {
	if c.R.Method == "POST" {
		var input struct {
			Action  string `json:"action"`
			Hash    string `json:"token_hash"`
			Expires string `json:"expires_at"`
		}
		if err := c.DecodeStrict(&input); err != nil {
			return err
		}
		if input.Action == "invite" {
			return c.issueInvite()
		}
		return c.updateInvite(input.Action, input.Hash, input.Expires)
	}
	query := "SELECT token_hash,issuer,expires_at,COALESCE(used_by,''),revoked,banned,created_at FROM qsl_platform_invites WHERE deleted=0"
	var args []any
	if !c.User.Root {
		query += " AND issuer=?"
		args = append(args, c.User.ID)
	}
	rows, err := c.Server.accounts.QueryContext(c.Context(), query+" ORDER BY created_at DESC LIMIT 100", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var hash, issuer, expiry, used, created string
		var revoked, banned bool
		if err = rows.Scan(&hash, &issuer, &expiry, &used, &revoked, &banned, &created); err != nil {
			return err
		}
		items = append(items, map[string]any{"token_hash": hash, "issuer": issuer, "expires_at": apiTime(expiry), "used_by": used, "revoked": revoked, "banned": banned, "created_at": apiTime(created)})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"invites": items})
}
