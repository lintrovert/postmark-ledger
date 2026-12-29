package main

import (
	"database/sql"
	"errors"
	"net"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

var usernameRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{2,63}$`)

type registrationInput struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Invite      string `json:"invite"`
}

func registerAccount(c *RequestContext) error {
	if c.R.Method == "GET" {
		var open bool
		err := c.Server.accounts.QueryRowContext(c.Context(), "SELECT registration_open FROM qsl_platform_settings WHERE id=1").Scan(&open)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		return c.JSON(200, map[string]bool{"registration_open": open})
	}
	var input registrationInput
	if err := c.DecodeStrict(&input); err != nil {
		return err
	}
	if err := c.publicLimit("platform-register"); err != nil {
		return err
	}
	return c.createMember(input, false)
}

func (c *RequestContext) publicLimit(scope string) error {
	ip, _, _ := net.SplitHostPort(c.R.RemoteAddr)
	key := authDigest(scope + ":POST:" + ip)
	ctx := c.Context()
	return c.write(func(tx *sql.Tx) error {
		now := time.Now().Unix()
		if _, err := tx.ExecContext(ctx, c.Server.insertIgnore()+"postmark_request_limits(client_hash,window_start,attempts) VALUES(?,?,0)", key, now); err != nil {
			return err
		}
		var start int64
		var attempts int
		if err := tx.QueryRowContext(ctx, "SELECT window_start,attempts FROM postmark_request_limits WHERE client_hash=?"+c.Server.lock(), key).Scan(&start, &attempts); err != nil {
			return err
		}
		if start+900 <= now {
			start, attempts = now, 0
		}
		if attempts >= 20 {
			c.W.Header().Set("Retry-After", "900")
			return apiError(429, "提交次数过多，请稍后重试。")
		}
		_, err := tx.ExecContext(ctx, "UPDATE postmark_request_limits SET window_start=?,attempts=? WHERE client_hash=?", start, attempts+1, key)
		return err
	})
}

func (c *RequestContext) createMember(input registrationInput, admin bool) error {
	if !usernameRE.MatchString(input.Username) || strings.EqualFold(input.Username, "demo") || strings.EqualFold(input.Username, c.Server.rootUsername) {
		return apiError(422, "账号不可用，请填写 3–64 个字母、数字、点、下划线或短横线。")
	}
	if !validPassword(input.Password) {
		return apiError(422, "密码至少 8 位，包含大小写字母、数字、符号中的任意两类，最多 72 字节。")
	}
	if input.DisplayName == "" {
		input.DisplayName = input.Username
	}
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if input.DisplayName == "" || utf8.RuneCountInString(input.DisplayName) > 32 || strings.IndexFunc(input.DisplayName, unicode.IsControl) != -1 {
		return apiError(422, "请填写 1–32 字的显示名称。")
	}
	if input.Email != "" {
		address, err := mail.ParseAddress(input.Email)
		if err != nil || len(input.Email) > 254 || address.Address != input.Email {
			return apiError(422, "邮箱格式不正确。")
		}
	}
	if len(input.Invite) > 128 {
		return apiError(422, "邀请码格式不正确。")
	}
	id := sessionToken()[:32]
	auto := admin || input.Invite != ""
	if auto {
		if _, err := c.Server.memberDDL(id); err != nil {
			return err
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	actor, method, action := id, "public", "register"
	if admin {
		actor, method, action = "root", "admin", "create"
	} else if auto {
		method = "invite"
	}
	ctx := c.Context()
	err = c.write(func(tx *sql.Tx) error {
		now := dbTime(time.Now())
		if !admin {
			var open, invites bool
			err := tx.QueryRowContext(ctx, "SELECT registration_open,invites_enabled FROM qsl_platform_settings WHERE id=1"+c.Server.lock()).Scan(&open, &invites)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if auto {
				if !invites {
					return apiError(422, "邀请码注册已暂停。")
				}
				if err := c.consumeInvite(tx, id, input.Invite); err != nil {
					return err
				}
			} else if !open {
				return apiError(422, "公开注册未开放。")
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO qsl_platform_users(id,username,password_hash,email,display_name,install_version,created_at)
            VALUES(?,?,?,?,?,?,?)`, id, input.Username, string(hash), input.Email, input.DisplayName, sessionToken(), now)
		if err != nil {
			var e *mysql.MySQLError
			if (errors.As(err, &e) && e.Number == 1062) || postgresError(err, "23505") || (c.Server.Demo && strings.Contains(err.Error(), "UNIQUE constraint failed")) {
				return apiError(422, "账号不可用。")
			}
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO qsl_platform_audit(actor,action,target,details,created_at) VALUES(?,?,?,?,?)", actor, action, id, `{"status":"pending","method":"`+method+`"}`, now)
		return err
	})
	if err != nil {
		return err
	}
	status := "pending"
	if auto {
		if !admin {
			actor = "system"
		}
		if err = c.provisionMember(id, actor); err != nil {
			return err
		}
		status = "active"
	}
	return c.JSON(201, map[string]string{"id": id, "status": status})
}
