// Package hota 管理邮迹在线更新。只读固定来源，不接受来自网页的下载地址或公钥。
package hota

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	Source = "https://" + Domain
	// 协议和程序标记只使用三段数字及通道，页面由同一版本生成展示名称。
	Version     = "0.1.91.beta"
	ReleaseName = "V." + Version
	Product     = "postmark-ledger"
	Platform    = runtime.GOOS + "-" + runtime.GOARCH
	maxBundle   = 64 << 20
	maxManifest = 64 << 10
)
const CurrentNotes = ReleaseName + " · 简化系统更新\n系统更新页只保留更新设置和安装操作。新增「接受更新」开关，关闭后不检查、不提醒，也不安装更新。出错提示更容易看懂。\n升级后默认接受更新，原有的更新通道和更新方式不变。"

type Config struct {
	Dir, Edition string
	key          *rsa.PublicKey
	transport    http.RoundTripper
}

func Environment(edition string) Config {
	cfg := Config{Dir: strings.TrimSpace(os.Getenv("POSTMARK_HOTA_DIR")), Edition: edition}
	if edition != Edition {
		return cfg
	}
	cfg.key = parsePublisherKey([]byte(publisherPEM))

	return cfg
}
func (c Config) Problem() string {
	if c.key == nil || c.key.N.BitLen() < 2048 {
		return "当前程序不支持在线更新，请使用官方安装包。"
	}
	if !filepath.IsAbs(c.Dir) || filepath.Dir(filepath.Clean(c.Dir)) == filepath.Clean(c.Dir) {
		return "服务器尚未设置更新目录，暂时不能在线更新。"
	}
	if c.Edition != Edition {
		return "当前程序不支持在线更新，请使用官方安装包。"
	}
	if Platform != "linux-amd64" && Platform != "windows-amd64" {
		return "当前系统还没有可用的在线更新包。"
	}
	return ""
}
func (c Config) Prepare(web string) error {
	if problem := c.Problem(); problem != "" {
		return errors.New(problem)
	}
	return c.prepareDir(web)
}
func (c Config) prepareDir(web string) error {
	if !filepath.IsAbs(c.Dir) || filepath.Dir(filepath.Clean(c.Dir)) == filepath.Clean(c.Dir) {
		return errors.New("请指定独立更新目录")
	}
	if err := os.MkdirAll(c.Dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(c.Dir)
	if err != nil || !info.IsDir() || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return errors.New("更新目录应仅允许服务账号访问")
	}
	if web != "" {
		abs, err := filepath.Abs(web)
		if err != nil {
			return err
		}
		root, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return err
		}
		dir, err := filepath.EvalSymlinks(c.Dir)
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(root, dir); err == nil && filepath.IsLocal(rel) {
			return errors.New("更新目录不能放在网页目录内")
		}
	}
	return nil
}

type Manifest struct {
	Format   int    `json:"format"`
	App      string `json:"app"`
	Domain   string `json:"domain"`
	Edition  string `json:"edition"`
	Platform string `json:"platform"`
	Channel  string `json:"channel"`
	Version  string `json:"version"`

	Published int64  `json:"published"`
	Expires   int64  `json:"expires"`
	Notes     string `json:"notes"`
	Bytes     int64  `json:"bytes"`
	Hash      string `json:"sha256"`
}
type envelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}
type release struct {
	Manifest
	Signed envelope
}

var hashPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validChannel(ch string) bool { return ch == "release" || ch == "beta" }
func strict(data []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if !utf8.Valid(data) || d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return errors.New("更新信息格式不正确")
	}
	return nil
}
func (c Config) verify(e envelope, channel string, fresh bool) (release, error) {
	var m Manifest
	invalid := errors.New("更新未通过安全校验，已停止")
	if c.key == nil || c.key.N.BitLen() < 2048 || len(e.Payload) == 0 || len(e.Payload) > maxManifest || len(e.Signature) != c.key.Size() {
		return release{}, invalid
	}
	digest := sha256.Sum256(e.Payload)
	if rsa.VerifyPKCS1v15(c.key, crypto.SHA256, digest[:], e.Signature) != nil {
		return release{}, invalid
	}
	if decodeObject(e.Payload, &m, "format app domain edition channel version published expires notes bytes sha256 platform") != nil ||
		m.Format != 1 || m.App != Product || m.Domain != Domain || m.Edition != c.Edition || m.Platform != Platform || !validVersion(m.Version, m.Channel) || channel != "" && m.Channel != channel {
		return release{}, errors.New("此更新不适用于当前程序，已停止")
	}
	if !hashPattern.MatchString(m.Hash) || m.Bytes < 1 || m.Bytes > maxBundle ||
		utf8.RuneCountInString(m.Notes) > 6000 || strings.TrimSpace(m.Notes) == "" || strings.IndexFunc(m.Notes, func(r rune) bool { return unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t' }) >= 0 {
		return release{}, errors.New("更新信息不完整，请稍后重试")
	}
	now := time.Now().Unix()
	if m.Published < 1 || m.Published > now+300 || m.Expires <= m.Published || fresh && m.Expires <= now {
		return release{}, errors.New("更新信息已过期或时间异常，请检查服务器时间")
	}
	return release{m, e}, nil
}

// 按收到的原始字节验签。
func (c Config) parse(raw []byte, channel string) (release, error) {
	if len(raw) == 0 || len(raw) > maxManifest {
		return release{}, errors.New("更新信息格式不正确")
	}
	var wrapper struct {
		Payload   string `json:"payload"`
		Signature string `json:"signature"`
	}
	if err := decodeObject(raw, &wrapper, "payload signature"); err != nil {
		return release{}, err
	}
	payload, err := base64.StdEncoding.Strict().DecodeString(wrapper.Payload)
	if err != nil || base64.StdEncoding.EncodeToString(payload) != wrapper.Payload {
		return release{}, errors.New("更新信息格式不正确")
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(wrapper.Signature)
	if err != nil || base64.StdEncoding.EncodeToString(signature) != wrapper.Signature {
		return release{}, errors.New("更新信息格式不正确")
	}
	return c.verify(envelope{Payload: payload, Signature: signature}, channel, true)
}
func (c Config) get(ctx context.Context, channel, file string, limit int64) ([]byte, error) {
	if !validChannel(channel) || c.Problem() != "" {
		return nil, errors.New("在线更新尚未配置")
	}
	address := strings.Join([]string{Source, Product, "v1", c.Edition, channel, Platform, file}, "/")
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, errors.New("无法生成更新请求")
	}
	req.Header.Set("User-Agent", "Postmark-Ledger-HOTA/1")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Cache-Control", "no-cache")
	client := http.Client{Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接更新服务，请检查服务器网络后重试")
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil, errors.New("此通道暂无可用更新")
	}
	if res.StatusCode != 200 || res.ContentLength > limit {
		return nil, errors.New("更新服务暂时不可用，请稍后重试")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("下载中断或文件超出大小限制")
	}
	return data, nil
}
func (c Config) latest(ctx context.Context, channel string) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := c.get(ctx, channel, "latest.json", maxManifest)
	if err != nil {
		return release{}, err
	}
	return c.parse(raw, channel)
}
func (r release) filename() string { return r.Hash + ".zip" }
func (r release) matches(b []byte) bool {
	if int64(len(b)) != r.Bytes {
		return false
	}
	hash := sha256.Sum256(b)
	return hex.EncodeToString(hash[:]) == r.Hash
}

func writeAtomic(dir, file string, b []byte) error {
	f, err := os.CreateTemp(dir, ".hota-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, file))
}
func saveJSON(dir, file string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeAtomic(dir, file, data)
}
func readFile(dir, file string, limit int64) ([]byte, error) {
	f, err := os.Open(filepath.Join(dir, file))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("本地更新文件无效")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("读取更新文件失败")
	}
	return data, nil
}
func loadJSON(dir, file string, dest any) error {
	b, err := readFile(dir, file, 4*maxManifest)
	if err != nil {
		return err
	}
	return strict(b, dest)
}
