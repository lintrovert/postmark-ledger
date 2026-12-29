package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

// 仅接受结构化连接信息。浏览器不能指定驱动参数、本机套接字或证书文件路径。
type databaseTarget struct {
	Driver   string `json:"driver"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Name     string `json:"database"`
	Username string `json:"username"`
	Password string `json:"password"`
	TLS      bool   `json:"tls"`
}
type databaseProfile struct {
	Target  databaseTarget `json:"target"`
	Root    string         `json:"root"`
	Version string         `json:"version"`
}
type databaseAddress struct {
	Driver  string `json:"driver"`
	Host    string `json:"host,omitempty"`
	Port    int    `json:"port,omitempty"`
	Name    string `json:"database,omitempty"`
	TLS     bool   `json:"tls"`
	Managed bool   `json:"managed"`
}

func (t databaseTarget) address() databaseAddress {
	return databaseAddress{Driver: t.Driver, Host: t.Host, Port: t.Port, Name: t.Name, TLS: t.TLS, Managed: true}
}

var validBusinessName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,62}$`)

func (t *databaseTarget) validate() error {
	t.Driver = strings.ToLower(strings.TrimSpace(t.Driver))
	switch t.Driver {
	case "postgres", "postgresql":
		t.Driver = "postgresql"
		if t.Port == 0 {
			t.Port = 5432
		}
	case "mysql", "mariadb":
		if t.Port == 0 {
			t.Port = 3306
		}
	default:
		return apiError(422, "请选择 MySQL、MariaDB 或 PostgreSQL。")
	}
	t.Name = strings.TrimSpace(t.Name)
	t.Host = strings.TrimSpace(t.Host)
	t.Username = strings.TrimSpace(t.Username)
	if !validBusinessName.MatchString(t.Name) || reservedDatabase(t.Name) {
		return apiError(422, "请填写独立业务库的名称，仅使用字母、数字、连字符或下划线。")
	}
	if t.Port < 1 || t.Port > 65535 {
		return apiError(422, "数据库端口超出范围。")
	}
	if strings.HasPrefix(t.Host, "[") && strings.HasSuffix(t.Host, "]") {
		t.Host = t.Host[1 : len(t.Host)-1]
	}
	invalid := apiError(422, "主机请填写单个域名或 IP，端口单独填写。")
	if t.Host == "" || len(t.Host) > 253 || strings.ContainsAny(t.Host, "/\\?@#,%\x00 \t\r\n") {
		return invalid
	}
	if ip := net.ParseIP(t.Host); ip != nil {
		if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
			return invalid
		}
		t.Host = ip.String()
	} else {
		if strings.Contains(t.Host, ":") {
			return invalid
		}
		origin, err := normalizeSiteURL("https://" + t.Host)
		if err != nil {
			return invalid
		}
		t.Host = strings.TrimPrefix(origin, "https://")
	}
	if t.Username == "" || len(t.Username) > 128 || t.Password == "" || len(t.Password) > 1024 || strings.ContainsAny(t.Username+t.Password, "\x00\r\n") {
		return apiError(422, "请填写数据库用户名和密码，不能包含换行。")
	}
	return nil
}
func (t databaseTarget) open() (*sql.DB, error) {
	if err := t.validate(); err != nil {
		return nil, err
	}
	address := net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	ca := strings.TrimSpace(os.Getenv("POSTMARK_DB_CA_FILE"))
	if t.Driver == "postgresql" {
		u := url.URL{Scheme: "postgresql", Host: address, Path: "/" + t.Name, User: url.UserPassword(t.Username, t.Password)}
		values := url.Values{}
		values.Set("sslmode", "disable")
		if t.TLS {
			values.Set("sslmode", "verify-full")
			if ca != "" {
				values.Set("sslrootcert", ca)
			}
		}
		u.RawQuery = values.Encode()
		return openPostgres(u.String())
	}
	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = address
	cfg.User = t.Username
	cfg.Passwd = t.Password
	cfg.DBName = t.Name
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return nil, err
	}
	cfg.Params = map[string]string{"time_zone": "'+00:00'"}
	if t.TLS {
		cfg.TLS = &tls.Config{ServerName: t.Host, MinVersion: tls.VersionTLS12}
		if ca != "" {
			data, err := os.ReadFile(ca)
			roots := x509.NewCertPool()
			if err != nil || !roots.AppendCertsFromPEM(data) {
				return nil, errors.New("数据库 CA 文件无效")
			}
			cfg.TLS.RootCAs = roots
		}
	}
	return openMySQLConfig(cfg)
}

type databaseVault struct{ dir, web string }

func environmentVault(web string) databaseVault {
	dir := strings.TrimSpace(os.Getenv("POSTMARK_DB_DIR"))
	if dir == "" {
		if root, err := os.UserConfigDir(); err == nil {
			scope := "standalone"
			if version := os.Getenv("POSTMARK_ROOT_VERSION"); version != "" {
				scope = authDigest(version)[:20]
			}
			dir = filepath.Join(root, "postmark-ledger", hota.Edition, scope, "database")
		}
	}
	return databaseVault{dir: dir, web: web}
}

var dbStorageError = apiError(503, "无法安全读写数据库配置，请检查 POSTMARK_DB_DIR、密钥和运行账号权限。")

func (v databaseVault) check(create bool) error {
	if !filepath.IsAbs(v.dir) || filepath.Dir(v.dir) == v.dir {
		return dbStorageError
	}
	if create {
		if err := os.MkdirAll(v.dir, 0700); err != nil {
			return dbStorageError
		}
	}
	st, err := os.Lstat(v.dir)
	if !create && os.IsNotExist(err) {
		return os.ErrNotExist
	}
	if err != nil || !st.IsDir() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return dbStorageError
	}
	if v.web != "" {
		root, err := filepath.Abs(v.web)
		if err != nil {
			return dbStorageError
		}
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			return dbStorageError
		}
		dir, err := filepath.EvalSymlinks(v.dir)
		if err != nil {
			return dbStorageError
		}
		if rel, e := filepath.Rel(root, dir); e == nil && filepath.IsLocal(rel) {
			return dbStorageError
		}
	}
	return nil
}
func (v databaseVault) read(name string) ([]byte, error) {
	f := filepath.Join(v.dir, name)
	st, err := os.Lstat(f)
	if os.IsNotExist(err) {
		return nil, os.ErrNotExist
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > 32768 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, dbStorageError
	}
	data, err := os.ReadFile(f)
	if err != nil {
		return nil, dbStorageError
	}
	return data, nil
}
func (v databaseVault) aead(create bool) (cipher.AEAD, error) {
	key, err := v.read("database.key")
	if errors.Is(err, os.ErrNotExist) && create {
		if _, old := v.read("active.bin"); !errors.Is(old, os.ErrNotExist) {
			return nil, dbStorageError
		}
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, dbStorageError
		}
		f, err := os.OpenFile(filepath.Join(v.dir, "database.key"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, dbStorageError
		}
		if _, err = f.Write(key); err == nil {
			err = f.Sync()
		}
		if end := f.Close(); err != nil || end != nil {
			return nil, dbStorageError
		}
	} else if err != nil || len(key) != 32 {
		return nil, dbStorageError
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, dbStorageError
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (v databaseVault) load() (databaseProfile, error) {
	var data databaseProfile
	if err := v.check(false); err != nil {
		return data, err
	}
	b, err := v.read("active.bin")
	if errors.Is(err, os.ErrNotExist) {
		if _, e := v.read("previous.bin"); !os.IsNotExist(e) {
			return data, dbStorageError
		}
	}
	if err != nil {
		return data, err
	}
	a, err := v.aead(false)
	if err != nil || len(b) < a.Overhead() {
		return data, dbStorageError
	}
	raw, err := a.Open(nil, nil, b, []byte("postmark/database/v1/"+hota.Edition))
	if err != nil || json.Unmarshal(raw, &data) != nil || data.Target.validate() != nil || data.Root == "" || len(data.Version) > 64 || data.Version == "" {
		return databaseProfile{}, dbStorageError
	}
	if source := os.Getenv("POSTMARK_ROOT_VERSION"); source != "" && source != data.Version {
		return databaseProfile{}, dbStorageError
	}
	return data, nil
}
func (v databaseVault) writeFile(name string, b []byte) error {
	f, err := os.CreateTemp(v.dir, ".database-")
	if err != nil {
		return dbStorageError
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if end := f.Close(); err != nil || end != nil {
		return dbStorageError
	}
	if os.Rename(f.Name(), filepath.Join(v.dir, name)) != nil {
		return dbStorageError
	}
	return nil
}
func (v databaseVault) save(profile databaseProfile, initial bool) error {
	if err := v.check(true); err != nil {
		return err
	}
	old, e := v.read("active.bin")
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if initial && e == nil {
		return apiError(409, "已有安装配置，不能覆盖。")
	}
	a, err := v.aead(true)
	if err != nil {
		return err
	}
	body, err := json.Marshal(profile)
	if err != nil {
		return dbStorageError
	}
	blob := a.Seal(nil, nil, body, []byte("postmark/database/v1/"+hota.Edition))
	test, err := a.Open(nil, nil, blob, []byte("postmark/database/v1/"+hota.Edition))
	if err != nil || !bytes.Equal(test, body) {
		return dbStorageError
	}
	if len(old) > 0 {
		if err := v.writeFile("previous.bin", old); err != nil {
			return err
		}
	}
	return v.writeFile("active.bin", blob)
}
func (v databaseVault) preflight() error {
	if err := v.check(true); err != nil {
		return err
	}
	if _, err := v.aead(true); err != nil {
		return err
	}
	f, err := os.CreateTemp(v.dir, ".probe-")
	if err != nil {
		return dbStorageError
	}
	if f.Close() != nil || os.Remove(f.Name()) != nil {
		return dbStorageError
	}
	return nil
}

func environmentAddress() databaseAddress {
	engine := strings.ToLower(os.Getenv("POSTMARK_DB_DRIVER"))
	a := databaseAddress{Driver: "mysql"}
	var addr string
	if engine == "postgres" || engine == "postgresql" {
		a.Driver = "postgresql"
		if u, err := url.Parse(os.Getenv("POSTMARK_POSTGRES_DSN")); err == nil {
			addr = u.Host
			a.Name = strings.TrimPrefix(u.Path, "/")
			a.TLS = u.Query().Get("sslmode") != "disable"
			if u.Port() == "" {
				addr = net.JoinHostPort(u.Hostname(), "5432")
			}
		}
	} else if cfg, err := mysql.ParseDSN(os.Getenv("POSTMARK_MYSQL_DSN")); err == nil {
		if engine == "mariadb" {
			a.Driver = engine
		}
		a.Name = cfg.DBName
		a.TLS = cfg.TLS != nil || cfg.TLSConfig != "" && cfg.TLSConfig != "false"
		if cfg.Net == "tcp" {
			addr = cfg.Addr
		}
	}
	if host, p, err := net.SplitHostPort(addr); err == nil {
		a.Host = host
		a.Port, _ = strconv.Atoi(p)
	}
	return a
}
