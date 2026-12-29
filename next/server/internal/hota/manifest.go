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
	"fmt"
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
	// 产品版本用于界面、下载文件和发布页。HOTA v1 协议版本独立递增，兼容已安装的 2.x 客户端。
	ReleaseName        = "V.0.1.83.beta"
	Version            = "2.0.0-beta.84"
	Build        int64 = 20804
	Product            = "postmark-ledger"
	Platform           = runtime.GOOS + "-" + runtime.GOARCH
	maxBundle          = 64 << 20
	maxManifest        = 64 << 10
	MinimumBuild int64 = 20801
)
const CurrentNotes = ReleaseName + " · 函寄日历和寄信提醒\n寄达时间会与戳期、指定日期及收件条件分别核对。可保存交寄计划、复核函寄地址、批量整理攻略，跟踪收藏与邮局反馈。新增合寄建议、跨信邮费和可选的定期查戳。"

// 在原有 HOTA v1 标记之外，供发行工具独立核对数字构建号。
const BuildStamp = Stamp + "/build/20804/end"

type Config struct {
	Dir, Edition string
	key          *rsa.PublicKey
	token        string
	transport    http.RoundTripper
}

func Environment(edition string) Config {
	// 安装授权只来自服务器显式指定的 RSA 发布公钥。
	key := readPublisherKey(strings.TrimSpace(os.Getenv("POSTMARK_HOTA_PUBLIC_KEY")))
	return Config{Dir: strings.TrimSpace(os.Getenv("POSTMARK_HOTA_DIR")), Edition: edition, key: key, token: strings.TrimSpace(os.Getenv("POSTMARK_HOTA_TOKEN"))}
}
func (c Config) Problem() string {
	if c.key == nil || c.key.N.BitLen() < 2048 {
		return "更新源已预留。请先在服务器配置验签公钥。"
	}
	if !filepath.IsAbs(c.Dir) || filepath.Dir(filepath.Clean(c.Dir)) == filepath.Clean(c.Dir) {
		return "请指定独立的更新目录 POSTMARK_HOTA_DIR。"
	}
	if c.Edition != "community" && c.Edition != "personal" {
		return "未识别当前发行版本。"
	}
	if c.Edition == "personal" && c.token == "" {
		return "此发行版本需要独立的更新授权。"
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
	Format    int    `json:"format"`
	App       string `json:"app"`
	Domain    string `json:"domain"`
	Edition   string `json:"edition"`
	Platform  string `json:"platform"`
	Channel   string `json:"channel"`
	Version   string `json:"version"`
	Build     int64  `json:"build"`
	Minimum   int64  `json:"minimum_build"`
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
	invalid := errors.New("更新签名无效，已停止处理")
	if c.key == nil || c.key.N.BitLen() < 2048 || len(e.Payload) == 0 || len(e.Payload) > maxManifest || len(e.Signature) != c.key.Size() {
		return release{}, invalid
	}
	digest := sha256.Sum256(e.Payload)
	if rsa.VerifyPKCS1v15(c.key, crypto.SHA256, digest[:], e.Signature) != nil {
		return release{}, invalid
	}
	if decodeObject(e.Payload, &m, "format app domain edition channel version published expires notes bytes sha256 platform build minimum_build") != nil ||
		m.Format != 1 || m.App != Product || m.Domain != Domain || m.Edition != c.Edition || m.Platform != Platform || !validVersion(m.Version, m.Channel) || channel != "" && m.Channel != channel {
		return release{}, errors.New("更新清单与程序、域名、发行版、平台或通道不匹配")
	}
	if m.Build <= 0 || m.Build > 9007199254740991 || m.Minimum < 1 || m.Minimum > m.Build || !hashPattern.MatchString(m.Hash) || m.Bytes < 1 || m.Bytes > maxBundle ||
		utf8.RuneCountInString(m.Notes) > 6000 || strings.TrimSpace(m.Notes) == "" || strings.IndexFunc(m.Notes, func(r rune) bool { return unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t' }) >= 0 {
		return release{}, errors.New("版本、更新说明或文件信息不完整")
	}
	now := time.Now().Unix()
	if m.Published < 1 || m.Published > now+300 || m.Expires <= m.Published || fresh && m.Expires <= now {
		return release{}, errors.New("更新清单已过期或生效时间异常，请检查服务器时钟")
	}
	return release{m, e}, nil
}

// GET 和 POST 使用同一份 latest.json，按收到的字节验签。
func (c Config) parse(raw []byte, channel string) (release, error) {
	if len(raw) == 0 || len(raw) > maxManifest {
		return release{}, errors.New("清单长度不符合要求")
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
		return release{}, errors.New("清单正文编码无效")
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(wrapper.Signature)
	if err != nil || base64.StdEncoding.EncodeToString(signature) != wrapper.Signature {
		return release{}, errors.New("清单签名编码无效")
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
	if c.token != "" && c.Edition == "personal" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	client := http.Client{Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接更新源，请检查域名、证书和网络")
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil, errors.New("该通道尚未发布更新清单或安装包")
	}
	if res.StatusCode != 200 || res.ContentLength > limit {
		return nil, fmt.Errorf("更新服务响应异常（HTTP %d），未安装", res.StatusCode)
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
