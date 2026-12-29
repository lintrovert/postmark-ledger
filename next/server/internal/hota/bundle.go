package hota

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func executable() string {
	if runtime.GOOS == "windows" {
		return "postmark.exe"
	}
	return "postmark"
}

var assetName = regexp.MustCompile(`^[\p{L}\p{N}_-][\p{L}\p{N}_.-]*\.(js|css|woff2|png|jpe?g|webp)$`)
var entryRefs = regexp.MustCompile(`(?:src|href)="/(assets/[^"]+)"`)
var badBundle = errors.New("更新包不完整或包含不允许的文件")

// 更新包只允许主程序和构建后的网页。目标目录由启动器新建，绝不覆盖配置或数据。
func inspectBundle(data []byte, r release, dest string) error {
	if !r.matches(data) {
		return errors.New("更新包大小或 SHA-256 校验失败")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 2048 {
		return badBundle
	}
	var root *os.Root
	if dest != "" {
		root, err = os.OpenRoot(dest)
		if err != nil {
			return err
		}
		defer root.Close()
		if err = root.MkdirAll(filepath.Join("web", "assets"), 0700); err != nil {
			return err
		}
	}
	files := map[string]string{}
	var index []byte
	var total uint64
	for _, entry := range z.File {
		name := entry.Name
		if entry.FileInfo().IsDir() && (name == "web/" || name == "web/assets/") {
			continue
		}
		if !entry.Mode().IsRegular() || !fs.ValidPath(name) || len(name) > 240 || strings.ContainsAny(name, `\:$`) || strings.Contains(name, "..") || entry.UncompressedSize64 == 0 ||
			entry.UncompressedSize64 > 128<<20 || files[strings.ToLower(name)] != "" {
			return badBundle
		}
		total += entry.UncompressedSize64
		if total > 200<<20 {
			return badBundle
		}
		mode := fs.FileMode(0600)
		switch name {
		case "web/index.html":
			if entry.UncompressedSize64 > 512<<10 {
				return badBundle
			}
		case executable():
			mode = 0700
		default:
			if path.Dir(name) != "web/assets" || !assetName.MatchString(path.Base(name)) {
				return badBundle
			}
		}
		local, err := filepath.Localize(name)
		if err != nil {
			return badBundle
		}
		files[strings.ToLower(name)] = name
		src, err := entry.Open()
		if err != nil {
			return badBundle
		}
		var dst *os.File
		var out io.Writer = io.Discard
		if root != nil {
			dst, err = root.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			if err != nil {
				src.Close()
				return err
			}
			out = dst
		}
		var html bytes.Buffer
		if name == "web/index.html" {
			out = io.MultiWriter(out, &html)
		}
		count, copyErr := io.Copy(out, io.LimitReader(src, int64(entry.UncompressedSize64)+1))
		closeErr := src.Close()
		if dst != nil {
			if err = dst.Close(); err != nil {
				return err
			}
		}
		if copyErr != nil || closeErr != nil || count != int64(entry.UncompressedSize64) {
			return badBundle
		}
		if name == "web/index.html" {
			index = html.Bytes()
		}
	}
	if files[executable()] != executable() || !bytes.Contains(index, []byte(`id="app"`)) {
		return badBundle
	}
	script := false
	for _, match := range entryRefs.FindAllSubmatch(index, -1) {
		file := string(match[1])
		if files[strings.ToLower("web/"+file)] != "web/"+file {
			return badBundle
		}
		script = script || strings.HasSuffix(file, ".js")
	}
	if !script {
		return badBundle
	}
	return nil
}

func (c Config) stage(ctx context.Context, offered release) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	// 安装前重新检查已签名的清单，避免把另一版本替换为用户确认的版本。
	r, err := c.latest(ctx, offered.Channel)
	if err != nil {
		return err
	}
	if !bytes.Equal(r.Signed.Payload, offered.Signed.Payload) || !bytes.Equal(r.Signed.Signature, offered.Signed.Signature) || compareVersion(r.Version, Version) <= 0 {
		return errors.New("发布信息已变化，请重新检查后确认")
	}
	data, err := c.get(ctx, r.Channel, r.filename(), r.Bytes)
	if err != nil {
		return err
	}
	if err = inspectBundle(data, r, ""); err != nil {
		return err
	}
	if _, err = c.verify(r.Signed, r.Channel, true); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return errors.New("更新已取消")
	}
	if writeAtomic(c.Dir, r.filename(), data) != nil || saveJSON(c.Dir, "pending.json", r.Signed) != nil {
		return errors.New("写入更新包失败，请检查更新目录权限和磁盘空间")
	}
	return nil
}

type slot struct {
	Active   *envelope `json:"active,omitempty"`
	Previous *envelope `json:"previous,omitempty"`
	Failed   string    `json:"failed,omitempty"`
	Changed  int64     `json:"changed,omitempty"`
	Result   string    `json:"result,omitempty"`
}

func (c Config) loadSlot() (slot, error) {
	var s slot
	err := loadJSON(c.Dir, "installed.json", &s)
	if os.IsNotExist(err) {
		return slot{}, nil
	}
	return s, err
}
func (c Config) saveSlot(s slot) error { return saveJSON(c.Dir, "installed.json", s) }
func (c Config) unpack(r release) (string, error) {
	b, err := readFile(c.Dir, r.filename(), maxBundle)
	if err != nil {
		return "", err
	}
	d, err := os.MkdirTemp(c.Dir, "run-")
	if err != nil {
		return "", err
	}
	if err = inspectBundle(b, r, d); err != nil {
		c.cleanup(d)
		return "", err
	}
	return d, nil
}
func (c Config) cleanup(d string) {
	if filepath.Dir(d) != filepath.Clean(c.Dir) || !strings.HasPrefix(filepath.Base(d), "run-") {
		return
	}
	_ = os.RemoveAll(d)
}
