package hota

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const Domain = "otahelp.npcteam.com"

var versionRE = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})\.(0|[1-9][0-9]{0,6})\.(beta|release)$`)

func validVersion(s, ch string) bool {
	parts := versionRE.FindStringSubmatch(s)
	return parts != nil && parts[4] == ch
}

// 比较三段数字。通道必须单独匹配，切换通道不能把同号程序当成更新。
func parseVersion(s string) [3]int {
	var parts [3]int
	fields := versionRE.FindStringSubmatch(s)
	if fields == nil {
		return parts
	}
	for i := range parts {
		parts[i], _ = strconv.Atoi(fields[i+1])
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
	return parsePublisherKey(data)
}

func parsePublisherKey(data []byte) *rsa.PublicKey {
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
	invalid := errors.New("更新信息格式不正确")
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
