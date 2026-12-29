package hota

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	Domain   = "letterota.npcteam.com"
	PushPath = "/api/hota/push"
)

var versionRE = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})(?:-beta\.([1-9][0-9]{0,6}))?$`)

func validVersion(s, ch string) bool {
	parts := versionRE.FindStringSubmatch(s)
	return parts != nil && (ch == "release" && parts[4] == "" || ch == "beta" && parts[4] != "")
}
func parseVersion(s string) [4]int {
	var parts [4]int
	fields := versionRE.FindStringSubmatch(s)
	if fields == nil {
		return parts
	}
	for i := range parts {
		parts[i], _ = strconv.Atoi(fields[i+1])
	}
	// 同一主次修订号下，正式发布位于所有测试版本之后。
	if fields[4] == "" {
		parts[3] = 10000000
	}
	return parts
}
func compareVersion(a, b string) int {
	lhs := parseVersion(a)
	rhs := parseVersion(b)
	for i := range lhs {
		if lhs[i] < rhs[i] {
			return -1
		}
		if lhs[i] > rhs[i] {
			return 1
		}
	}
	return 0
}

func readPublisherKey(path string) *rsa.PublicKey {
	if !filepath.IsAbs(path) {
		return nil
	}
	data, err := readFile(filepath.Dir(path), filepath.Base(path), 16<<10)
	if err != nil {
		return nil
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	key, ok := parsed.(*rsa.PublicKey)
	if err != nil || !ok || key.N.BitLen() < 2048 || key.N.BitLen() > 8192 {
		return nil
	}
	return key
}

// 拒绝重复键和大小写别名，防止不同客户端解释出不同目标。
func decodeObject(raw []byte, v any, allowed string) error {
	invalid := errors.New("通知格式不正确")
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return invalid
	}
	keys := map[string]bool{}
	for d.More() {
		k, err := d.Token()
		key, ok := k.(string)
		if err != nil || !ok || key == "" || strings.ContainsAny(key, " \t\r\n") || keys[key] || !strings.Contains(" "+allowed+" ", " "+key+" ") {
			return invalid
		}
		keys[key] = true
		var field json.RawMessage
		if d.Decode(&field) != nil || len(field) == 0 || string(field) == "null" || field[0] == '[' || field[0] == '{' || (key == "payload" || key == "signature") && field[0] != '"' {
			return invalid
		}
	}
	return strict(raw, v)
}
func (m *Manager) receive(raw []byte) int {
	if len(raw) == 0 || len(raw) > maxManifest {
		return 400
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ready || !m.prefs.AcceptPush {
		return 404
	}
	r, err := m.config.parse(raw, m.prefs.Channel)
	if err != nil {
		return 403
	}
	if compareVersion(r.Version, Version) <= 0 {
		return 204
	}
	if r.Build <= Build || r.Minimum > Build {
		return 403
	}
	prior := m.prefs.Highest[r.Channel]
	if r.Version == prior.Version && r.Build == prior.Build && r.Hash == prior.Hash {
		return 204
	}
	if m.installing || m.checking {
		return 403
	}
	if err = m.acceptLocked(r); err != nil {
		return 403
	}
	if m.prefs.Policy == "auto" && m.visibleLocked() && !m.skippedLocked(r.entry()) {
		m.installLocked(r)
	}
	return 204
}
func (m *Manager) ServePush(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	enabled := m.ready && m.prefs.AcceptPush && !m.demo
	m.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if !enabled {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(405)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		w.WriteHeader(415)
		return
	}
	// 同时覆盖指定 Content-Length 和分块传输，最多只读取限制加一个字节。
	data, err := io.ReadAll(io.LimitReader(r.Body, maxManifest+1))
	if err != nil {
		w.WriteHeader(400)
		return
	}
	w.WriteHeader(m.receive(data))
}
