package hota

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// 与更新中心一次性对接。Key 用后即失效，换回的站点令牌只用于读取本站的更新源。
const (
	PairPath    = "/api/hota/pair"
	pairFile    = "pairing.bin"
	pairKeyFile = "pairing.key"
	pairLimit   = 16 << 10
	pairTimeout = 10 * time.Second
	pairSpent   = "对接 Key 可能已经用掉，请在更新中心刷新对接后，用新的 Key 重试。"
)

var (
	pairKeyRE   = regexp.MustCompile(`^npcpair_[A-Za-z0-9_-]{16,120}$`)
	pairTokenRE = regexp.MustCompile(`^npcsite_[A-Za-z0-9_-]{16,120}$`)
)
var badVault = errors.New("无法读取对接凭据")

// pairing 加密保存在更新目录，不写入偏好文件，也不返回给浏览器。
type pairing struct {
	Token   string `json:"token"`
	Channel string `json:"channel"`
	Site    string `json:"site"`
	Paired  int64  `json:"paired"`
}

// CheckPair 在验证密码前核对输入。只接受与内置更新域名一致的 HTTPS 地址。
func CheckPair(hub, key string) error {
	u, err := url.Parse(strings.TrimSpace(hub))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, Domain) || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("更新中心地址须为 " + Source + "。")
	}
	if !pairKeyRE.MatchString(key) {
		return errors.New("对接 Key 格式不正确，请从更新中心完整复制。")
	}
	return nil
}
func (c Config) fingerprint() string {
	der, err := x509.MarshalPKIXPublicKey(c.key)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}
func (c Config) pairScope() []byte {
	return []byte("postmark-ledger/hota/pairing/v1/" + c.Edition + "/" + Platform)
}

// 密钥缺失或长度不符时原密文已无法解开，可以重新生成。其他读取错误一律保留原文件。
func (c Config) pairCipher(create bool) (cipher.AEAD, error) {
	key, err := readFile(c.Dir, pairKeyFile, 4<<10)
	if err != nil && !os.IsNotExist(err) || err != nil && !create || len(key) != 32 && !create {
		return nil, badVault
	}
	if len(key) != 32 {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, badVault
		}
		if err = writeAtomic(c.Dir, pairKeyFile, key); err != nil {
			return nil, badVault
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, badVault
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (c Config) loadPairing() (*pairing, error) {
	data, err := readFile(c.Dir, pairFile, pairLimit)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, badVault
	}
	box, err := c.pairCipher(false)
	if err != nil {
		return nil, err
	}
	raw, err := box.Open(nil, nil, data, c.pairScope())
	var p pairing
	if err != nil || strict(raw, &p) != nil || !pairTokenRE.MatchString(p.Token) || !validChannel(p.Channel) {
		return nil, badVault
	}
	return &p, nil
}
func (c Config) savePairing(p pairing) error {
	box, err := c.pairCipher(true)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeAtomic(c.Dir, pairFile, box.Seal(nil, nil, raw, c.pairScope()))
}

// 用 Key 之前先确认目录可写，减少 Key 已用掉却无法保存的情况。
func (c Config) pairReady() error {
	if _, err := c.pairCipher(true); err != nil {
		return err
	}
	f, err := os.CreateTemp(c.Dir, ".hota-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(make([]byte, 1024))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
func (c Config) requestPair(ctx context.Context, key string) (pairing, error) {
	body, err := json.Marshal(map[string]string{"key": key, "app": Product, "edition": c.Edition, "platform": Platform})
	if err != nil {
		return pairing{}, errors.New("无法生成对接请求。")
	}
	ctx, cancel := context.WithTimeout(ctx, pairTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", Source+PairPath, bytes.NewReader(body))
	if err != nil {
		return pairing{}, errors.New("无法生成对接请求。")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "Postmark-Ledger-HOTA/1")
	client := http.Client{Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return pairing{}, errors.New("未收到更新中心的结果，请检查网络和证书后重试。若提示 Key 无效，请在更新中心刷新对接。")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, pairLimit+1))
	oversize := err != nil || len(raw) > pairLimit
	if res.StatusCode != 200 {
		var fail struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if !oversize {
			_ = json.Unmarshal(raw, &fail)
		}
		// 只按已知错误码给出提示，不转述远端文字。
		switch fail.Error.Code {
		case "invalid_key":
			return pairing{}, errors.New("对接 Key 无效、已使用或已过期，请在更新中心刷新对接。")
		case "scope_mismatch":
			return pairing{}, fmt.Errorf("此 Key 不属于本站程序（%s / %s / %s），请核对更新中心的站点设置。Key 未消耗。", Product, c.Edition, Platform)
		case "rate_limited":
			return pairing{}, errors.New("尝试次数过多，请等一分钟再试。")
		case "unavailable":
			return pairing{}, errors.New("更新中心暂时无法完成对接，请稍后用同一个 Key 重试。")
		case "invalid_request":
			return pairing{}, errors.New("更新中心不接受此对接请求，请核对程序版本。")
		}
		return pairing{}, fmt.Errorf("更新中心响应异常（HTTP %d），未完成对接。", res.StatusCode)
	}
	var out struct {
		Format      int    `json:"format"`
		App         string `json:"app"`
		Edition     string `json:"edition"`
		Channel     string `json:"channel"`
		Platform    string `json:"platform"`
		Domain      string `json:"domain"`
		Site        string `json:"site"`
		Token       string `json:"token"`
		Fingerprint string `json:"fingerprint"`
	}
	if oversize || json.Unmarshal(raw, &out) != nil {
		return pairing{}, errors.New("更新中心返回的对接结果无法识别，已放弃。" + pairSpent)
	}
	if out.Format != 1 || out.App != Product || out.Edition != c.Edition || out.Platform != Platform || out.Domain != Domain {
		return pairing{}, errors.New("更新中心返回的程序范围与本站不符，已放弃。" + pairSpent)
	}
	if out.Fingerprint == "" || out.Fingerprint != c.fingerprint() {
		return pairing{}, errors.New("更新中心的签名公钥与程序内置公钥不一致，已放弃。请先核对更新中心，再刷新对接。")
	}
	site, err := url.Parse(out.Site)
	if err != nil || site.Scheme != "https" || site.Host == "" || site.User != nil || len(out.Site) > 1024 || !validChannel(out.Channel) || !pairTokenRE.MatchString(out.Token) {
		return pairing{}, errors.New("更新中心返回的对接结果不完整，已放弃。" + pairSpent)
	}
	return pairing{Token: out.Token, Channel: out.Channel, Site: out.Site, Paired: time.Now().Unix()}, nil
}

// Pair 完成对接。全部保存成功后才替换原凭据，更新方式保持不变。
func (m *Manager) Pair(ctx context.Context, hub, key string) error {
	if err := CheckPair(hub, key); err != nil {
		return err
	}
	m.mu.Lock()
	if !m.ready {
		m.mu.Unlock()
		return inactive
	}
	if m.busyLocked() {
		m.mu.Unlock()
		return busy
	}
	if m.config.pairReady() != nil {
		m.mu.Unlock()
		return errors.New("更新目录无法写入，尚未使用此 Key。请检查目录权限后重试。")
	}
	m.pairing = true
	cfg := m.config
	m.mu.Unlock()

	link, err := cfg.requestPair(ctx, key)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.pairing = false
	if err != nil {
		return err
	}
	old := m.prefs
	next := old
	next.Channel, next.AcceptPush = link.Channel, true
	if err = m.saveLocked(next); err == nil {
		// 凭据最后写入，写入失败时恢复原偏好。
		if err = m.config.savePairing(link); err != nil {
			_ = m.saveLocked(old)
			m.prefs = old
		}
	}
	if err != nil {
		return errors.New("对接结果未能保存，原有设置不变。" + pairSpent)
	}
	m.config.token = link.Token
	m.link = &link
	m.linkProblem = ""
	m.problem = ""
	if link.Channel != old.Channel {
		m.lastCheck = 0
	}
	m.restoreOfferLocked()
	return nil
}
