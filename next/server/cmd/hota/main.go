// 离线制作签名包。签名私钥始终留在发行人员控制的机器上。
package main

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lintrovert/postmark-ledger/server/internal/hota"
)

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
func run(args []string) error {
	if len(args) == 2 && args[0] == "keys" {
		dir, err := filepath.Abs(args[1])
		if err != nil {
			return err
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		st, err := os.Lstat(dir)
		if err != nil || !st.IsDir() || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
			return errors.New("密钥目录应仅允许发行人员访问。")
		}
		if err = keygen(filepath.Join(dir, "publisher.pem")); err != nil {
			return err
		}
		fmt.Println("离线保管 publisher.pem。只将 hota-publisher.pub 分发给对应产品及发行版。")
		return nil
	}
	if len(args) == 4 && args[0] == "prepare" {
		return prepareManaged(args[1], args[2], args[3])
	}
	if len(args) != 8 || args[0] != "pack" {
		return errors.New("用法\n  hota keys 离线密钥目录\n  hota prepare 输出目录 发行目录 linux-amd64|windows-amd64\n  hota pack release|beta 版本 更新日志文件 签名私钥 输出目录 发行目录 linux-amd64|windows-amd64")
	}
	channel, version, notes, key, output, input, platform := args[1], args[2], args[3], args[4], args[5], args[6], args[7]
	if platform != "linux-amd64" && platform != "windows-amd64" || channel != "release" && channel != "beta" {
		return errors.New("平台或通道无效。")
	}
	if version != hota.Version || !strings.HasSuffix(version, "."+channel) {
		return errors.New("版本或通道与本次编译的程序不一致。")
	}
	for _, dir := range []string{input, output} {
		root, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		private, err := filepath.Abs(key)
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(root, private); err == nil && filepath.IsLocal(rel) {
			return errors.New("签名私钥不能位于发行或上传目录。")
		}
	}
	text := hota.CurrentNotes
	if notes != "-" {
		data, err := os.ReadFile(notes)
		if err != nil {
			return errors.New("读取更新说明失败。")
		}
		text = strings.TrimSpace(string(data))
	}
	if !utf8.ValidString(text) || text == "" || utf8.RuneCountInString(text) > 6000 || strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t' }) >= 0 {
		return errors.New("请提供 1 到 6000 字的 UTF-8 纯文本更新说明。")
	}
	data, err := bundle(input, platform)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	hash := sha256.Sum256(data)
	manifest := hota.Manifest{
		Format: 1, App: hota.Product, Domain: hota.Domain, Edition: hota.Edition, Platform: platform, Channel: channel, Version: version,
		Published: now, Expires: now + 90*86400, Hash: hex.EncodeToString(hash[:]), Bytes: int64(len(data)), Notes: text}
	encoded, err := signManifest(key, manifest)
	if err != nil {
		return err
	}
	dir := filepath.Join(output, hota.Product, "v1", hota.Edition, channel, platform)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := manifest.Hash + ".zip"
	if err = exclusive(filepath.Join(dir, name), data); err != nil {
		return err
	}
	if err = exclusive(filepath.Join(dir, "latest.json"), encoded); err != nil {
		return err
	}
	fmt.Println("先发布 ZIP，再发布 latest.json。检查和推送均使用同一份 latest.json。")
	fmt.Println(dir, name)
	return nil
}

// 更新中心托管签名时只产出待审核包和核验记录，绝不输出伪造的 latest.json。
func prepareManaged(output, input, platform string) error {
	if platform != "windows-amd64" && platform != "linux-amd64" {
		return errors.New("平台无效")
	}
	data, err := bundle(input, platform)
	if err != nil {
		return err
	}
	channel := "release"
	if strings.HasSuffix(hota.Version, ".beta") {
		channel = "beta"
	}
	sum := sha256.Sum256(data)
	binary := "postmark"
	if platform == "windows-amd64" {
		binary += ".exe"
	}
	exe, err := os.ReadFile(filepath.Join(input, binary))
	if err != nil {
		return err
	}
	program := sha256.Sum256(exe)
	record := map[string]any{"app": hota.Product, "domain": hota.Domain, "edition": hota.Edition, "channel": channel, "version": hota.Version, "release_name": hota.ReleaseName, "platform": platform, "notes": hota.CurrentNotes, "sha256": hex.EncodeToString(sum[:]), "bytes": len(data), "program_sha256": hex.EncodeToString(program[:])}
	// 更新中心只接收发布规格，包摘要、字节数和展示名称另存为本地构建记录。
	spec := make(map[string]any)
	for _, k := range []string{"app", "domain", "edition", "channel", "version", "notes", "platform"} {
		spec[k] = record[k]
	}
	specJSON, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	body, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	if err = os.Mkdir(output, 0700); err != nil {
		return err
	}
	if err = exclusive(filepath.Join(output, "package.zip"), data); err != nil {
		return err
	}
	if err = exclusive(filepath.Join(output, "build.json"), body); err != nil {
		return err
	}
	if err = exclusive(filepath.Join(output, "spec.json"), specJSON); err != nil {
		return err
	}
	fmt.Println("已生成更新包 package.zip、发布规格 spec.json 和构建记录 build.json，未签名、未上传。")
	return nil
}

func exclusive(file string, b []byte) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

var supported = regexp.MustCompile(`^[\p{L}\p{N}_-][\p{L}\p{N}_.-]*\.(js|css|woff2|png|jpe?g|webp)$`)

func bundle(root, platform string) ([]byte, error) {
	name := "postmark"
	if platform == "windows-amd64" {
		name += ".exe"
	}
	app := filepath.Join(root, name)
	build, err := buildinfo.ReadFile(app)
	if err != nil || build.Path != "github.com/lintrovert/postmark-ledger/server" {
		return nil, errors.New("主程序不属于邮迹")
	}
	settings := map[string]string{}
	for _, p := range build.Settings {
		settings[p.Key] = p.Value
	}
	if settings["GOOS"]+"-"+settings["GOARCH"] != platform {
		return nil, errors.New("所选目标与二进制文件的平台不一致")
	}
	stamp := strings.Replace(hota.Stamp, "/"+hota.Platform+"/", "/"+platform+"/", 1)
	files := []string{name, "web/index.html"}
	assets, err := os.ReadDir(filepath.Join(root, "web", "assets"))
	if err != nil {
		return nil, err
	}
	for _, entry := range assets {
		if !supported.MatchString(entry.Name()) || strings.Contains(entry.Name(), "..") {
			return nil, errors.New("静态目录中有非构建资源")
		}
		files = append(files, "web/assets/"+entry.Name())
	}
	if len(files) < 3 || len(files) > 2048 {
		return nil, errors.New("构建资源数量异常")
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	var total int64
	for _, filename := range files {
		src := filepath.Join(root, filepath.FromSlash(filename))
		st, err := os.Lstat(src)
		if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > 128<<20 {
			return nil, errors.New("发行包包含不支持的文件")
		}
		total += st.Size()
		if total > 200<<20 {
			return nil, errors.New("解压体积超过限制")
		}
		file, err := w.Create(filename)
		if err != nil {
			return nil, err
		}
		if filename == name {
			b, err := os.ReadFile(src)
			if err != nil {
				return nil, err
			}
			if !bytes.Contains(b, []byte(stamp)) {
				return nil, errors.New("主程序版本或发行标识不匹配")
			}
			if _, err = file.Write(b); err != nil {
				return nil, err
			}
		} else {
			f, err := os.Open(src)
			if err != nil {
				return nil, err
			}
			n, err := io.Copy(file, f)
			f.Close()
			if err != nil || n != st.Size() {
				return nil, errors.New("读取静态资源失败")
			}
		}
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	if out.Len() > 64<<20 {
		return nil, errors.New("压缩包超过 64 MB")
	}
	return out.Bytes(), nil
}

func keygen(path string) error {
	pubFile := filepath.Join(filepath.Dir(path), "hota-publisher.pub")
	for _, target := range []string{path, pubFile} {
		if _, err := os.Lstat(target); !os.IsNotExist(err) {
			return errors.New("密钥已存在或无法访问，请使用新的离线密钥目录。")
		}
	}
	private, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return err
	}
	pub, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		return err
	}
	if err = exclusive(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})); err != nil {
		return err
	}
	return exclusive(filepath.Join(filepath.Dir(path), "hota-publisher.pub"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}))
}
func signManifest(path string, m hota.Manifest) ([]byte, error) {
	invalid := errors.New("发布清单需使用离线 RSA 私钥，至少 2048 位。")
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 16384 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, invalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, invalid
	}
	block, rest := pem.Decode(data)
	if block == nil || len(bytes.TrimSpace(rest)) > 0 {
		return nil, invalid
	}
	var key *rsa.PrivateKey
	if block.Type == "RSA PRIVATE KEY" {
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	} else if block.Type == "PRIVATE KEY" {
		raw, e := x509.ParsePKCS8PrivateKey(block.Bytes)
		if e != nil {
			return nil, invalid
		}
		key, _ = raw.(*rsa.PrivateKey)
	}
	if err != nil || key == nil || key.N.BitLen() < 2048 || key.N.BitLen() > 8192 {
		return nil, invalid
	}
	payload, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(payload)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, err
	}
	if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig) != nil {
		return nil, errors.New("签名自检失败。")
	}
	encoded, err := json.Marshal(map[string][]byte{"payload": payload, "signature": sig})
	if len(encoded) > 65536 {
		return nil, errors.New("清单超过 64 KiB。")
	}
	return encoded, err
}
