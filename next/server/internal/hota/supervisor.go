package hota

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	RestartCode = 86
	ProbeHeader = "X-Postmark-Startup"
	workerEnv   = "POSTMARK_HOTA_WORKER"
)

func IsWorker() bool { return len(os.Getenv(workerEnv)) == 48 }
func IsProbe(r *http.Request) bool {
	return IsWorker() && r.Header.Get(ProbeHeader) == os.Getenv(workerEnv)
}

type program struct {
	bin, web, dir string
	build         int64
	version       string
}
type worker struct {
	cmd  *exec.Cmd
	done chan error
}

func (w worker) stop() {
	if w.cmd.Process.Signal(os.Interrupt) != nil {
		_ = w.cmd.Process.Kill()
	}
	select {
	case <-w.done:
		return
	case <-time.After(12 * time.Second):
		_ = w.cmd.Process.Kill()
		<-w.done
	}
}
func (c Config) program(base program, signed *envelope) (program, error) {
	if signed == nil {
		return base, nil
	}
	r, err := c.verify(*signed, "", false)
	if err != nil {
		return program{}, err
	}
	if r.Build <= base.build {
		return base, nil
	}
	dir, err := c.unpack(r)
	if err != nil {
		return program{}, err
	}
	return program{bin: filepath.Join(dir, executable()), web: filepath.Join(dir, "web"), dir: dir, version: r.Version, build: r.Build}, nil
}

func probe(ctx context.Context, addr, host, token string, p program) bool {
	transport := &http.Transport{DisableKeepAlives: true}
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{"/api/health", "/api/site", "/"} {
		req, err := http.NewRequestWithContext(ctx, "GET", "http://"+addr+path, nil)
		if err != nil {
			return false
		}
		if host != "" {
			req.Host = host
			req.Header.Set("X-Forwarded-Proto", "https")
			req.Header.Set("X-Forwarded-Host", host)
		}
		if path == "/api/health" {
			req.Header.Set(ProbeHeader, token)
		}
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
		res.Body.Close()
		if res.StatusCode != 200 || err != nil {
			return false
		}
		if path == "/" {
			return bytes.Contains(data, []byte(`id="app"`))
		}
		var info struct {
			Data struct {
				OK, Demo                   bool
				Build                      int64
				Version, Product, Identity string
			}
		}
		if json.Unmarshal(data, &info) != nil || info.Data.Demo {
			return false
		}
		if path == "/api/health" && (!info.Data.OK || info.Data.Build != p.build || info.Data.Version != p.version || info.Data.Identity != "postmark-ledger-hota-v1/"+Edition+"/"+p.version+"/"+Platform+"/end") {
			return false
		}
		if path == "/api/site" && info.Data.Product != Product && info.Data.Product != "postmark" {
			return false
		}
	}
	return true
}

func start(ctx context.Context, p program, addr, host string) (worker, error) {
	nonce := make([]byte, 24)
	if _, err := rand.Read(nonce); err != nil {
		return worker{}, err
	}
	token := hex.EncodeToString(nonce)
	// 固定参数，不解释更新清单中的命令、工作目录或环境变量。
	cmd := exec.Command(p.bin, "-addr", addr, "-web", p.web)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), workerEnv+"="+token)
	if err := cmd.Start(); err != nil {
		return worker{}, err
	}
	w := worker{cmd: cmd, done: make(chan error, 1)}
	go func() { w.done <- cmd.Wait() }()
	deadline, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	successes := 0
	for {
		select {
		case <-deadline.Done():
			w.stop()
			return worker{}, errors.New("启动健康检查超时")
		case <-w.done:
			return worker{}, errors.New("程序未通过启动健康检查")
		case <-ticker.C:
			if !probe(deadline, addr, host, token, p) {
				successes = 0
				continue
			}
			successes++
			if successes >= 3 {
				return w, nil
			}
		}
	}
}
func rollback(s slot, failed int64) slot {
	s.Failed = failed
	s.Result = "rolled_back"
	s.Changed = time.Now().Unix()
	return s
}
func (c Config) pending(current int64) (release, error) {
	var signed envelope
	if err := loadJSON(c.Dir, "pending.json", &signed); err != nil {
		return release{}, err
	}
	r, err := c.verify(signed, "", true)
	if err != nil || r.Build <= current || r.Minimum > current {
		return release{}, errors.New("待安装版本不适用于当前程序")
	}
	var prefs preferences
	if loadJSON(c.Dir, "preferences.json", &prefs) != nil || prefs.Channel != r.Channel {
		return release{}, errors.New("升级通道已变化")
	}
	mark := prefs.Highest[r.Channel]
	approved := prefs.Accepted[r.Channel]
	if !bytes.Equal(approved.Payload, signed.Payload) || !bytes.Equal(approved.Signature, signed.Signature) || mark.Build != r.Build || mark.Version != r.Version || mark.Hash != r.Hash || mark.Published != r.Published {
		return release{}, errors.New("待安装版本与已确认版本不一致")
	}
	return r, nil
}

// 只清理本应用已经淘汰且通过签名校验的归档，保留当前与上一版。
func (c Config) retire(old *envelope, s slot) {
	if old == nil {
		return
	}
	r, e := c.verify(*old, "", false)
	if e != nil {
		return
	}
	for _, item := range []*envelope{s.Active, s.Previous} {
		if item != nil {
			kept, e := c.verify(*item, "", false)
			if e != nil || kept.Hash == r.Hash {
				return
			}
		}
	}
	_ = os.Remove(filepath.Join(c.Dir, r.filename()))
}

// 启动器始终保留原发行包。切换前后各自验签，并在新进程连续通过检查后才持久化版本。
func (c Config) Supervise(ctx context.Context, addr, host, web string) error {
	ip, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" || port == "0" || (!net.ParseIP(ip).IsLoopback() && !strings.EqualFold(ip, "localhost")) {
		return errors.New("在线升级需要固定的本机监听端口")
	}
	if err = c.Prepare(web); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	web, err = filepath.Abs(web)
	if err != nil {
		return err
	}
	base := program{bin: exe, web: web, version: Version, build: Build}
	return c.supervise(ctx, addr, host, base)
}
func (c Config) supervise(ctx context.Context, addr, host string, base program) error {
	s, err := c.loadSlot()
	if err != nil {
		return errors.New("安装记录损坏，已暂停更新启动器")
	}
	var w worker
	var p program
	// 意外关机期间只认最后一次已通过检查的版本，不重放待安装命令。
	for {
		p, err = c.program(base, s.Active)
		if err == nil {
			w, err = start(ctx, p, addr, host)
		}
		if err == nil {
			break
		}
		if p.dir != "" {
			c.cleanup(p.dir)
		}
		if ctx.Err() != nil {
			return nil
		}
		if s.Active == nil {
			return fmt.Errorf("原版程序启动失败: %w", err)
		}
		failed, _ := c.verify(*s.Active, "", false)
		s = rollback(s, failed.Build)
		s.Active = s.Previous
		s.Previous = nil
		if err = c.saveSlot(s); err != nil {
			return err
		}
	}
	defer func() {
		if p.dir != "" {
			c.cleanup(p.dir)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			w.stop()
			return nil
		case status := <-w.done:
			if ctx.Err() != nil {
				return nil
			}
			var exit *exec.ExitError
			if !errors.As(status, &exit) || exit.ExitCode() != RestartCode {
				return status
			}
		}
		r, problem := c.pending(p.build)
		_ = os.Remove(filepath.Join(c.Dir, "pending.json"))
		var next program
		var child worker
		if problem == nil {
			next, problem = c.program(base, &r.Signed)
		}
		if problem == nil {
			child, problem = start(ctx, next, addr, host)
		}
		if problem == nil {
			updated := slot{Active: &r.Signed, Previous: s.Active, Changed: time.Now().Unix(), Result: "installed"}
			if problem = c.saveSlot(updated); problem == nil {
				if p.dir != "" {
					c.cleanup(p.dir)
				}
				c.retire(s.Previous, updated)
				p, w, s = next, child, updated
				continue
			}
			child.stop()
		}
		if next.dir != "" {
			c.cleanup(next.dir)
		}
		if ctx.Err() != nil {
			return nil
		}
		s = rollback(s, r.Build)
		if err = c.saveSlot(s); err != nil {
			fmt.Fprintln(os.Stderr, "更新失败，无法写入回退记录。")
		}
		c.retire(&r.Signed, s)
		w, err = start(ctx, p, addr, host)
		if err != nil {
			return fmt.Errorf("上一版本重新启动失败: %w", err)
		}
	}
}
