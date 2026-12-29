package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

// 每个进程实例各自持有模块状态。演示数据不得与正式业务库连接共存。
type Server struct {
	Demo  bool
	DB    *sql.DB
	State sync.Map

	router                    *gin.Engine
	accounts                  *sql.DB
	data                      databaseControl
	sender                    accountSender
	siteHost                  string
	siteEdit                  sync.Mutex
	direct                    *siteTLS
	updates                   *hota.Manager
	localOnly                 bool
	rootUsername, rootVersion string
}

type User struct {
	ID                        string          `json:"id"`
	Username                  string          `json:"username"`
	Email                     string          `json:"email"`
	DisplayName               string          `json:"display_name"`
	Root                      bool            `json:"is_admin"`
	Demo                      bool            `json:"read_only_demo"`
	CanInvite                 bool            `json:"can_invite"`
	Permissions               map[string]bool `json:"permissions"`
	storage, install, version string
}

type RequestContext struct {
	Server  *Server
	W       http.ResponseWriter
	R       *http.Request
	User    User
	DB      *sql.DB
	session loginSession
}

type apiHandler func(*RequestContext) error

var modules []func(*Server)

func registerModule(register func(*Server)) { modules = append(modules, register) }

func init() { gin.SetMode(gin.ReleaseMode) }

func newServer(accounts *sql.DB, demo bool, rootUsername, rootVersion string) *Server {
	s := &Server{Demo: demo, accounts: accounts, rootUsername: rootUsername, rootVersion: rootVersion, router: gin.New()}
	if !demo {
		s.DB = accounts
	}
	s.router.SetTrustedProxies(nil)
	s.router.RedirectTrailingSlash = false
	s.router.HandleMethodNotAllowed = true
	s.router.NoMethod(func(g *gin.Context) { g.JSON(405, gin.H{"error": "不支持的请求方法。"}) })
	s.router.NoRoute(func(g *gin.Context) { g.JSON(404, gin.H{"error": "没有找到该接口。"}) })
	s.Public("GET /api/health", health)
	s.registerUpdates()
	s.Public("POST /api/auth", auth)
	s.Public("GET /api/site", site)
	registerSettings(s)
	s.registerDatabase()
	for _, register := range modules {
		register(s)
	}
	return s
}

func (s *Server) Close() error {
	s.data.stop()
	if s.updates != nil {
		s.updates.Close()
	}
	if s.direct != nil {
		s.direct.shutdown()
	}
	var err error
	s.State.Range(func(_, v any) bool {
		if closer, ok := v.(io.Closer); ok {
			err = errors.Join(err, closer.Close())
		}
		return true
	})
	return errors.Join(err, s.accounts.Close())
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	if !s.validateSource(r) || len(r.Header.Values("Origin")) > 1 {
		writeAPIError(w, apiError(403, "请从本站访问。"))
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		scheme := "http"
		if r.TLS != nil || s.siteHost != "" {
			scheme = "https"
		}
		if !strings.EqualFold(origin, scheme+"://"+r.Host) {
			writeAPIError(w, apiError(403, "请从本站访问。"))
			return
		}
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" && strings.HasPrefix(r.URL.Path, "/api/") {
		writeAPIError(w, apiError(403, "请从本站访问。"))
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/api/database/progress" {
		s.databaseProgress(w, r)
		return
	}
	if s.data.busy.Load() {
		w.Header().Set("Retry-After", "3")
		writeAPIError(w, apiError(503, "站点正在迁移业务库，请稍后再试。"))
		return
	}
	s.data.gate.RLock()
	defer s.data.gate.RUnlock()
	s.router.ServeHTTP(w, r)
}

func (s *Server) Handle(pattern string, handler apiHandler, permissions ...string) {
	s.route(pattern, func(c *RequestContext) error {
		if err := c.authenticate(); err != nil {
			return err
		}
		for _, permission := range permissions {
			if !c.Allow(permission) {
				return apiError(403, "此账号没有所需操作权限。")
			}
		}
		return handler(c)
	})
}
func (s *Server) Public(pattern string, handler apiHandler) { s.route(pattern, handler) }

var paramRE = regexp.MustCompile(`\{([a-zA-Z][a-zA-Z0-9_]*)\}`)

func (s *Server) route(pattern string, handler apiHandler) {
	method, path, ok := strings.Cut(pattern, " ")
	if !ok || !strings.HasPrefix(path, "/api/") {
		panic("接口路径必须包含请求方法与 /api/ 前缀")
	}
	s.router.Handle(method, paramRE.ReplaceAllString(path, ":$1"), func(g *gin.Context) {
		defer func() {
			// 禁止在错误页或访问日志中打印包含登录信息的请求。
			if recover() != nil && !g.Writer.Written() {
				writeAPIError(g.Writer, apiError(500, "请求处理失败。"))
			}
		}()
		for _, v := range g.Params {
			g.Request.SetPathValue(v.Key, v.Value)
		}
		limit := int64(2 << 20)
		if g.Request.URL.Path == "/api/letter-images" {
			limit = 9 << 20
		}
		g.Request.Body = http.MaxBytesReader(g.Writer, g.Request.Body, limit)
		c := &RequestContext{Server: s, W: g.Writer, R: g.Request, DB: s.DB}
		if err := handler(c); err != nil && !g.Writer.Written() {
			writeAPIError(g.Writer, err)
		}
	})
}

func (c *RequestContext) Context() context.Context { return c.R.Context() }

func (c *RequestContext) Allow(permission string) bool {
	if permission == "root" {
		return c.User.Root
	}
	return c.User.Permissions[permission]
}

func (c *RequestContext) Decode(dest any) error       { return c.decode(dest, false) }
func (c *RequestContext) DecodeStrict(dest any) error { return c.decode(dest, true) }
func (c *RequestContext) decode(dest any, strict bool) error {
	kind, _, _ := mime.ParseMediaType(c.R.Header.Get("Content-Type"))
	if kind != "application/json" {
		return apiError(415, "请使用 application/json 提交请求。")
	}
	body, err := io.ReadAll(c.R.Body)
	if err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			return apiError(413, "请求内容过长。")
		}
		return apiError(400, "读取请求失败。")
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 || !utf8.Valid(body) || bytes.Equal(body, []byte("null")) {
		return apiError(400, "请提交有效的 JSON 数据。")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if strict {
		dec.DisallowUnknownFields()
	}
	if dec.Decode(dest) != nil || dec.Decode(new(any)) != io.EOF {
		return apiError(400, "请求格式或字段无效。")
	}
	return nil
}

func (c *RequestContext) JSON(status int, data any) error { return c.Raw(status, gin.H{"data": data}) }
func (c *RequestContext) Raw(status int, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.W.WriteHeader(status)
	_, err = c.W.Write(b)
	return err
}

type httpError struct {
	status        int
	code, message string
}

func (err *httpError) Error() string                 { return err.message }
func apiError(status int, message string) error      { return apiCode(status, "", message) }
func apiCode(status int, code, message string) error { return &httpError{status, code, message} }
func writeAPIError(w http.ResponseWriter, err error) {
	var e *httpError
	if !errors.As(err, &e) {
		e = &httpError{status: 503, message: "服务暂时不可用，请检查配置和数据库连接。"}
	}
	body := gin.H{"error": e.message}
	if e.code != "" {
		body["code"] = e.code
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(e.status)
	_ = json.NewEncoder(w).Encode(body)
}
