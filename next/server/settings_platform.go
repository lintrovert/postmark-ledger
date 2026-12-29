package main

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"time"
)

var auditActions = map[string]string{
	"site_database":     "数据库连接与迁移",
	"site_hota":         "管理程序更新",
	"site_tls":          "管理网站 HTTPS 证书",
	"tracking_settings": "更新物流设置",
	"register":          "注册账号", "create": "管理员创建账号", "approve": "开通账号", "disable": "停用账号", "enable": "解除封禁", "ban": "封禁账号", "ban_expired": "临时封禁到期", "delete_user": "删除账号", "permissions": "修改功能权限", "grant_invite": "修改邀请权限",
	"invite": "生成邀请码", "use_invite": "使用邀请码", "revoke_invite": "废弃邀请码", "delete_invite": "删除邀请码", "ban_invite": "封禁邀请码", "unban_invite": "解封邀请码", "invite_expiry": "修改邀请码有效期", "invite_policy": "修改邀请策略", "registration": "修改注册开关", "appearance": "更新站点设置",
}

func (c *RequestContext) audit(tx *sql.Tx, action, target string, details any) error {
	data, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(c.Context(), "INSERT INTO qsl_platform_audit(actor,action,target,details,created_at) VALUES(?,?,?,?,?)", c.User.ID, action, target, string(data), dbTime(time.Now()))
	return err
}

func platform(c *RequestContext) error {
	if c.R.Method == "POST" {
		return updatePlatform(c)
	}
	ctx := c.Context()
	db := c.Server.accounts
	var registration, invites bool
	days := 7
	err := db.QueryRowContext(ctx, "SELECT registration_open,invites_enabled,invite_days FROM qsl_platform_settings WHERE id=1").Scan(&registration, &invites, &days)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	rows, err := db.QueryContext(ctx, "SELECT id,username,display_name,email,status,can_invite,COALESCE(ban_until,''),COALESCE(permissions,''),created_at FROM qsl_platform_users ORDER BY created_at DESC")
	if err != nil {
		return err
	}
	defer rows.Close()
	users := make([]map[string]any, 0)
	for rows.Next() {
		var id, username, name, email, status, until, raw, created string
		var invite bool
		if err = rows.Scan(&id, &username, &name, &email, &status, &invite, &until, &raw, &created); err != nil {
			return err
		}
		perms, err := parsePermissions(raw)
		if err != nil {
			return err
		}
		users = append(users, map[string]any{"id": id, "username": username, "display_name": name, "email": email, "status": status, "can_invite": invite, "ban_until": apiTime(until), "permissions": perms, "created_at": apiTime(created), "role": "member"})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"users": users, "features": permissionLabels, "is_admin": true, "registration_open": registration, "invites_enabled": invites, "invite_days": days})
}

func updatePlatform(c *RequestContext) error {
	var in struct {
		registrationInput
		Hash        string           `json:"token_hash"`
		Expires     string           `json:"expires_at"`
		Action      string           `json:"action"`
		ID          string           `json:"id"`
		Permissions map[string]*bool `json:"permissions"`
		Enabled     *bool            `json:"enabled"`
		Until       string           `json:"until"`
		Days        int              `json:"days"`
	}
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	switch in.Action {
	case "create":
		return c.createMember(in.registrationInput, true)
	case "approve":
		if err := c.provisionMember(in.ID, "root"); err != nil {
			return err
		}
		return c.JSON(200, map[string]bool{"ok": true})
	case "invite":
		return c.issueInvite()
	case "revoke_invite", "delete_invite", "ban_invite", "unban_invite", "invite_expiry":
		return c.updateInvite(in.Action, in.Hash, in.Expires)
	}
	ctx := c.Context()
	err := c.write(func(tx *sql.Tx) error {
		details := make(map[string]any)
		if in.Action == "registration" || in.Action == "invite_policy" {
			if in.Enabled == nil {
				return apiError(422, "开关格式不正确。")
			}
			details["enabled"] = *in.Enabled
			if in.Action == "registration" {
				if err := c.upsert(tx, "qsl_platform_settings", "id", "registration_open", 1, *in.Enabled); err != nil {
					return err
				}
			} else {
				if in.Days < 1 || in.Days > 3650 {
					return apiError(422, "邀请码有效期须为 1–3650 天。")
				}
				details["days"] = in.Days
				if err := c.upsert(tx, "qsl_platform_settings", "id", "invites_enabled,invite_days", 1, *in.Enabled, in.Days); err != nil {
					return err
				}
			}
			return c.audit(tx, in.Action, "platform", details)
		}
		if !userIDPattern.MatchString(in.ID) {
			return apiError(422, "成员编号无效。")
		}
		var status, raw string
		u := User{ID: in.ID}
		err := tx.QueryRowContext(ctx, "SELECT status,COALESCE(database_name,''),COALESCE(permissions,'') FROM qsl_platform_users WHERE id=?"+c.Server.lock(), u.ID).Scan(&status, &u.storage, &raw)
		if err == sql.ErrNoRows {
			return apiError(404, "账号不存在。")
		}
		if err != nil {
			return err
		}
		if status == "deleted" || !u.validStorage() {
			return apiError(409, "账号已删除或尚未开通。")
		}
		revoke := false
		switch in.Action {
		case "permissions":
			if len(in.Permissions) == 0 {
				return apiError(422, "请指定需要修改的权限。")
			}
			perms, err := parsePermissions(raw)
			if err != nil {
				return err
			}
			for k, v := range in.Permissions {
				if v == nil || permissionLabels[k] == "" {
					return apiError(422, "权限名称或开关无效。")
				}
				perms[k] = *v
			}
			encoded, _ := json.Marshal(perms)
			if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_users SET permissions=? WHERE id=?", string(encoded), u.ID); err != nil {
				return err
			}
			details["permissions"] = perms
		case "grant_invite":
			if in.Enabled == nil {
				return apiError(422, "开关格式不正确。")
			}
			if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_users SET can_invite=? WHERE id=?", *in.Enabled, u.ID); err != nil {
				return err
			}
			details["enabled"] = *in.Enabled
			revoke = !*in.Enabled
		case "disable", "ban", "enable":
			state := "banned"
			var until any
			if in.Action == "enable" {
				state = "active"
			}
			if in.Action == "ban" && in.Until != "" {
				t, err := time.Parse("2006-01-02T15:04", in.Until)
				if err != nil || !t.After(time.Now()) {
					return apiError(422, "请填写未来的 UTC 时间。")
				}
				until = dbTime(t)
			}
			if _, err = tx.ExecContext(ctx, "DELETE FROM "+u.table("admin_sessions")); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_users SET status=?,ban_until=? WHERE id=?", state, until, u.ID); err != nil {
				return err
			}
			details["status"], details["until"] = state, until
			revoke = state != "active"
		default:
			return apiError(422, "不支持的成员操作。")
		}
		if revoke {
			if _, err = tx.ExecContext(ctx, "UPDATE qsl_platform_invites SET revoked=1 WHERE issuer=? AND used_by IS NULL", u.ID); err != nil {
				return err
			}
		}
		return c.audit(tx, in.Action, u.ID, details)
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]bool{"ok": true})
}

func beforeID(c *RequestContext) (int64, error) {
	raw := c.R.URL.Query().Get("before")
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return 0, apiError(422, "分页参数无效。")
	}
	return id, nil
}

func platformAudit(c *RequestContext) error {
	before, err := beforeID(c)
	if err != nil {
		return err
	}
	user, action := c.R.URL.Query().Get("user"), c.R.URL.Query().Get("action")
	query := `SELECT a.id,a.actor,a.action,a.target,a.details,a.created_at,COALESCE(u.username,''),COALESCE(u.display_name,''),COALESCE(t.username,''),COALESCE(t.display_name,'')
    FROM qsl_platform_audit a LEFT JOIN qsl_platform_users u ON u.id=a.actor LEFT JOIN qsl_platform_users t ON t.id=a.target WHERE 1=1`
	var args []any
	if before > 0 {
		query += " AND a.id<?"
		args = append(args, before)
	}
	if user != "" {
		if user != "root" && user != "system" && !userIDPattern.MatchString(user) {
			return apiError(422, "成员编号无效。")
		}
		query += " AND (a.actor=? OR a.target=?)"
		args = append(args, user, user)
	}
	if action != "" {
		if auditActions[action] == "" {
			return apiError(422, "操作类型无效。")
		}
		query += " AND a.action=?"
		args = append(args, action)
	}
	rows, err := c.Server.accounts.QueryContext(c.Context(), query+" ORDER BY a.id DESC LIMIT 51", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	var next any
	for rows.Next() {
		if len(items) == 50 {
			next = items[49]["id"]
			break
		}
		var id, actor, name, target, details, created, actorName, actorDisplay, targetName, targetDisplay string
		if err = rows.Scan(&id, &actor, &name, &target, &details, &created, &actorName, &actorDisplay, &targetName, &targetDisplay); err != nil {
			return err
		}
		items = append(items, map[string]any{"id": id, "actor": actor, "action": name, "target": target, "details": json.RawMessage(details), "created_at": apiTime(created), "actor_name": actorName, "actor_display_name": actorDisplay, "target_name": targetName, "target_display_name": targetDisplay})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"items": items, "actions": auditActions, "next_before": next})
}
