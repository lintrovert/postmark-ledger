package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// 浏览器只接触本次新建的空库。连接信息用子进程管道传递，不进入命令行和测试报告。
func TestDatabaseBrowser(t *testing.T) {
	bin := os.Getenv("POSTRACE_TEST_APP")
	if bin == "" {
		t.Skip("设置 POSTRACE_TEST_APP 为本轮编译的服务程序后运行安装向导端到端测试")
	}
	if !filepath.IsAbs(bin) {
		t.Fatal("测试程序须使用绝对路径")
	}
	_, dsn := isolatedPostgres(t)
	first := targetFromTestPG(t, dsn)
	_, second := isolatedMySQL8(t)
	maria, third := isolatedMariaTarget(t)
	third.Name = "browser_migrate"
	if _, err := maria.Exec("CREATE DATABASE browser_migrate CHARACTER SET utf8mb4"); err != nil {
		t.Fatal(err)
	}
	web, _ := filepath.Abs("../web/dist")
	schema, _ := filepath.Abs("../../database")
	runtime := t.TempDir()
	profile := filepath.Join(runtime, "profiles")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	args := []string{"-addr", address, "-web", web}
	launch := func(install bool) (*exec.Cmd, string) {
		if install {
			args = append(args, "-setup")
		}
		cmd := exec.CommandContext(t.Context(), bin, args...)
		if install {
			args = args[:len(args)-1]
		}
		cmd.Dir = runtime
		for _, item := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(item), "POSTRACE_") {
				cmd.Env = append(cmd.Env, item)
			}
		}
		cmd.Env = append(cmd.Env, "POSTRACE_DB_DIR="+profile, "POSTRACE_TLS_DIR="+filepath.Join(runtime, "tls"), "POSTRACE_SCHEMA_DIR="+schema)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if install {
			line, _ := bufio.NewReader(stdout).ReadString('\n')
			locator := regexp.MustCompile(`http://127\.0\.0\.1:\d+/setup#[a-f0-9]{64}`).FindString(line)
			if locator == "" {
				cmd.Process.Kill()
				cmd.Wait()
				t.Fatal("没有取得本机安装入口")
			}
			return cmd, locator
		}
		return cmd, "http://" + address
	}
	admin := "Test!A1" + letterRandom(10)
	run := func(install bool) {
		cmd, entry := launch(install)
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
		client := http.Client{Timeout: 2 * time.Second}
		for deadline := time.Now().Add(15 * time.Second); ; {
			r, err := client.Get("http://" + address + "/")
			if err == nil {
				r.Body.Close()
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("安装或重启后的服务不可用")
			}
			time.Sleep(50 * time.Millisecond)
		}
		script := exec.CommandContext(t.Context(), "node", "../tests/database.cjs")
		data, _ := json.Marshal(map[string]any{"url": entry, "install": install, "admin": admin, "targets": []databaseTarget{first, second, third}})
		script.Stdin = bytes.NewReader(data)
		output, err := script.CombinedOutput()
		text := string(output)
		for _, value := range []string{entry, admin, first.Password, second.Password, third.Password} {
			text = strings.ReplaceAll(text, value, "***")
		}
		if err != nil {
			t.Fatalf("浏览器数据库测试失败 %s", text)
		}
		t.Log(text)
	}
	run(true)
	run(false)
}
