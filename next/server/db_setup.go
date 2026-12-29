package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

type setupInput struct {
	Action     string         `json:"action"`
	Token      string         `json:"token"`
	Target     databaseTarget `json:"target"`
	AllowPlain bool           `json:"allow_plain"`
	Username   string         `json:"admin_user"`
	Password   string         `json:"admin_password"`
	Confirm    string         `json:"admin_confirm"`
	Email      string         `json:"admin_email"`
}

func databaseSetup(web, token string, vault databaseVault, complete chan struct{}) (*Server, func(), error) {
	if _, err := vault.load(); !errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.New("已有数据库配置或无法访问配置目录，不能重新安装")
	}
	if err := vault.preflight(); err != nil {
		return nil, nil, err
	}
	host, err := configuredSiteHost()
	if err != nil {
		return nil, nil, err
	}
	s := &Server{router: gin.New(), localOnly: true}
	s.router.SetTrustedProxies(nil)
	closeWeb, err := s.serveWeb(web)
	if err != nil {
		return nil, nil, err
	}
	var mu sync.Mutex
	s.Public("POST /api/setup", func(c *RequestContext) error {
		if !localAddress(c.R.RemoteAddr) || c.R.Header.Get("X-Forwarded-For") != "" || c.R.Header.Get("X-Forwarded-Host") != "" || c.R.Header.Get("Forwarded") != "" {
			return apiError(403, "仅允许本机安装。")
		}
		var in setupInput
		if err := c.DecodeStrict(&in); err != nil {
			return err
		}
		if token == "" || subtle.ConstantTimeCompare([]byte(in.Token), []byte(token)) != 1 {
			return apiError(403, "安装入口无效，请从本机控制台重新打开。")
		}
		mu.Lock()
		defer mu.Unlock()
		select {
		case <-complete:
			return apiError(409, "安装已完成。")
		default:
		}
		if in.Action != "test" && in.Action != "install" {
			return apiError(422, "未知的安装操作。")
		}
		if err := validateTarget(&in.Target, in.AllowPlain); err != nil {
			return err
		}
		if in.Action == "install" {
			if !usernameRE.MatchString(in.Username) || strings.EqualFold(in.Username, "demo") || !validPassword(in.Password) || in.Password != in.Confirm || in.Email != "" && !bareMailbox(in.Email) {
				return apiError(422, "请核对管理员账号、邮箱和两次填写的密码。")
			}
		}
		db, err := in.Target.open()
		if err != nil {
			return apiError(422, databaseMessage(err))
		}
		defer db.Close()
		if err = requireEmptyDatabase(c.Context(), db); err != nil {
			return apiError(422, databaseMessage(err))
		}
		if in.Action == "test" {
			return c.JSON(200, map[string]bool{"connected": true, "empty": true})
		}
		if _, err = vault.load(); !errors.Is(err, os.ErrNotExist) {
			return apiError(409, "已存在数据库配置，安装已停止。")
		}
		cfg := installOptions{username: in.Username, password: in.Password, email: in.Email, version: sessionToken()}
		if host != "" {
			cfg.origin = "https://" + host
		}
		if err = initializeDatabase(db, cfg); err != nil {
			return apiError(422, databaseMessage(err))
		}
		if err = vault.save(databaseProfile{Target: in.Target, Root: cfg.username, Version: cfg.version}, true); err != nil {
			return err
		}
		close(complete)
		return c.JSON(200, map[string]string{"url": cfg.origin + "/#home"})
	})
	return s, closeWeb, nil
}
func runSetup(listen *string, web string) error {
	addr := *listen
	if !localAddress(addr) {
		return errors.New("安装向导只能监听本机回环地址")
	}
	if os.Getenv("POSTMARK_ROOT_VERSION") != "" || os.Getenv("POSTMARK_MYSQL_DSN") != "" || os.Getenv("POSTMARK_POSTGRES_DSN") != "" {
		return errors.New("已有环境配置。已有站点请从系统管理迁移数据库")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	*listen = listener.Addr().String()
	token := sessionToken()
	completed := make(chan struct{})
	app, done, err := databaseSetup(web, token, environmentVault(web), completed)
	if err != nil {
		return err
	}
	defer done()
	server := &http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 150 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// 令牌仅在本机控制台显示，URL 片段不会作为请求路径交给 HTTP 服务。
	fmt.Printf("本机一次性安装地址 http://%s/setup#%s\n", listener.Addr(), token)
	outcome := make(chan error, 1)
	go func() { outcome <- server.Serve(listener) }()
	select {
	case <-completed:
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err = server.Shutdown(shutdown); err != nil {
			return err
		}
		log.Print("已完成初始化，正在启动邮迹。")
		return nil
	case <-ctx.Done():
		server.Close()
		return errors.New("已取消本机安装")
	case err := <-outcome:
		return err
	}
}
