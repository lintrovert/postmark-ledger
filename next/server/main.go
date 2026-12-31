package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lintrovert/postrace/server/internal/envname"
	"github.com/lintrovert/postrace/server/internal/hota"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8091", "本机监听地址")
	demo := flag.Bool("demo", false, "启用隔离的演示数据，退出后清空")
	web := flag.String("web", "", "Vue 构建目录，留空仅启用接口")
	install := flag.Bool("init", false, "在显式指定的 MySQL、MariaDB 或 PostgreSQL 空库中安装后退出")
	setup := flag.Bool("setup", false, "仅在本机启动一次性数据库安装向导")
	archives := archiveFlags()
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("存在无法识别的参数，请使用 -help 查看用法。")
	}
	if os.Getenv("POSTRACE_SCHEMA_DIR") == "" {
		if bin, e := os.Executable(); e == nil {
			dir := filepath.Join(filepath.Dir(bin), "database")
			if _, e = os.Stat(filepath.Join(dir, "auth.sql")); e == nil {
				_ = os.Setenv("POSTRACE_SCHEMA_DIR", dir)
			}
		}
	}
	if archives.Action != "" {
		if *demo || *install || *setup || *web != "" {
			log.Fatal("备份与恢复工具必须单独运行。")
		}
		if err := archives.run(); err != nil {
			switch {
			case errors.Is(err, installNotEmpty):
				log.Fatal("目标不是空库，已拒绝恢复。")
			case errors.Is(err, os.ErrExist):
				log.Fatal("目标已存在，请使用新路径。")
			default:
				log.Fatal("操作失败，请检查密钥、空库、归档完整性和私有目录权限。未切换站点。")
			}
		}
		return
	}
	if *setup {
		if *demo || *install || *web == "" {
			log.Fatal("-setup 需要 -web 网页目录，不能与 -demo 或 -init 同时使用。")
		}
		if err := runSetup(addr, *web); err != nil {
			log.Fatal(err)
		}
	}
	if *install {
		if *demo || *web != "" {
			log.Fatal("-init 不能与 -demo 或 -web 同时使用。")
		}
		if err := initializeFromEnvironment(); err != nil {
			log.Fatal(err)
		}
		log.Print("独立版安装完成，请移除 POSTRACE_ROOT_PASSWORD 后启动服务。")
		return
	}
	cfg := hota.Environment(hota.Edition)
	if !*demo && *web != "" && !hota.IsWorker() && cfg.Problem() == "" {
		if !localAddress(*addr) {
			log.Fatal("更新启动器仅允许本机监听地址。")
		}
		host, err := configuredSiteHost()
		if err != nil {
			log.Fatal(err)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err = cfg.Supervise(ctx, *addr, host, *web); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := runServer(*addr, *demo, *web); err != nil {
		if errors.Is(err, errUpdateReady) {
			os.Exit(hota.RestartCode)
		}
		log.Fatal(err)
	}
}

var errUpdateReady = errors.New("更新包已验证，准备重启")

func runServer(addr string, demo bool, web string) error {
	if !localAddress(addr) {
		return errors.New("独立版仅允许监听本机回环地址")
	}
	var s *Server
	if demo {
		s = newDemoServer()
	} else {
		var err error
		s, err = openBusiness(web)
		if err != nil {
			return err
		}
	}
	defer s.Close()
	if !demo {
		s.updates.Close()
		s.updates = hota.New(hota.Environment(hota.Edition), hota.IsWorker(), false, web)
	}
	s.localOnly = true
	if web != "" {
		closeWeb, err := s.serveWeb(web)
		if err != nil {
			return err
		}
		defer closeWeb()
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	if !demo && s.siteHost == "" {
		s.direct = newSiteTLS(s, web)
		s.direct.start()
	}
	server := &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 2 * time.Minute, IdleTimeout: 75 * time.Second, MaxHeaderBytes: 64 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !demo {
		defer s.runBackground(ctx, time.Minute, s.trackingCycle)()
		defer s.runBackground(ctx, 2*time.Minute, s.searchCycle)()
		if s.sender != nil {
			defer s.runBackground(ctx, 30*time.Second, s.recoveryCycle)()
		}
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("求戳信独立版 http://%s  演示模式 %t", listener.Addr(), demo)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	case <-s.updates.Restart():
		// 先等当前请求结束，返回给启动器的退出码只用于通过校验的切换。
		shutdown, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return err
		}
		return errUpdateReady
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}

func localAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = host[1 : len(host)-1]
		}
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

// 只开放前端构建目录的入口文件与 assets。未知接口不得回退到页面。
func publicAsset(file string) bool {
	switch path.Ext(file) {
	case ".js", ".css", ".woff", ".woff2", ".ttf", ".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico", ".svg", ".avif":
		return true
	}
	return false
}
func (s *Server) serveWeb(dir string) (func(), error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	index, err := root.ReadFile("index.html")
	if err != nil {
		return nil, errors.New("请指定包含 index.html 的前端构建目录")
	}
	assets, err := root.OpenRoot("assets")
	if err != nil {
		return nil, errors.New("前端构建目录缺少 assets")
	}
	s.router.NoRoute(func(g *gin.Context) {
		name := g.Request.URL.Path
		if (g.Request.Method != "GET" && g.Request.Method != "HEAD") || name == "/api" || strings.HasPrefix(name, "/api/") || strings.ContainsAny(name, `\:`) || strings.HasPrefix(name, "//") || path.Clean(name) != strings.TrimSuffix(name, "/") && name != "/" {
			g.JSON(404, gin.H{"error": "没有找到该资源。"})
			return
		}
		if name == "/apple-touch-icon.png" || name == "/apple-touch-icon-precomposed.png" {
			name = "/assets/apple-touch-icon.png"
		}
		if after, ok := strings.CutPrefix(name, "/assets/"); ok {
			if publicAsset(after) && fs.ValidPath(after) && !strings.HasPrefix(after, ".") && !strings.Contains(after, "/.") {
				if f, err := assets.Open(after); err == nil {
					defer f.Close()
					if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
						http.ServeContent(g.Writer, g.Request, info.Name(), info.ModTime(), f)
						return
					}
				}
			}
			g.Status(404)
			return
		}
		if name == "/assets" || (path.Ext(name) != "" && name != "/index.html") {
			g.Status(404)
			return
		}
		g.Data(200, "text/html; charset=utf-8", index)
	})
	return func() { assets.Close() }, nil
}
