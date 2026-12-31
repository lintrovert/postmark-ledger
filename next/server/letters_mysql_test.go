package main

import (
	"database/sql"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

// 指定测试用 MariaDB 程序目录后，在本次测试的临时目录启动独立实例。
// 禁止传入连接串，必须同时验证新进程的 PID 与数据目录，避免碰到本机已有数据库。
func isolatedLettersMySQL(t *testing.T) *sql.DB {
	t.Helper()
	db, _ := isolatedMariaTarget(t)
	return db
}
func isolatedMariaTarget(t *testing.T) (*sql.DB, databaseTarget) {
	t.Helper()
	home := os.Getenv("POSTRACE_TEST_MYSQL_HOME")
	if home == "" {
		t.Skip("未指定 POSTRACE_TEST_MYSQL_HOME，跳过隔离 MariaDB 集成测试。")
	}
	root := t.TempDir()
	data := filepath.Join(root, "data")
	pid := filepath.Join(root, "server.pid")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	number := listener.Addr().(*net.TCPAddr).Port
	port := strconv.Itoa(number)
	listener.Close()
	password := letterRandom(20)
	install := exec.Command(filepath.Join(home, "bin", "mysql_install_db.exe"), "--datadir="+data, "--port="+port, "--password="+password)
	install.Dir = root
	if err := install.Run(); err != nil {
		t.Fatalf("初始化临时 MariaDB 失败 %v", err)
	}
	child := exec.Command(filepath.Join(home, "bin", "mysqld.exe"), "--no-defaults", "--basedir="+home,
		"--datadir="+data, "--tmpdir="+root, "--pid-file="+pid, "--bind-address=127.0.0.1", "--port="+port, "--console")
	child.Dir = root
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = child.Wait(); close(exited) }()
	t.Cleanup(func() {
		select {
		case <-exited:
			return
		case <-time.After(time.Second):
			_ = child.Process.Kill()
			<-exited
		}
	})
	cfg := mysql.NewConfig()
	cfg.User = "root"
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = addr
	cfg.Timeout = time.Second
	cfg.ReadTimeout = 10 * time.Second
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	for n := 0; ; n++ {
		if n >= 150 {
			t.Fatal("临时 MariaDB 启动超时")
		}
		select {
		case <-exited:
			t.Fatal("临时 MariaDB 意外退出")
		case <-time.After(100 * time.Millisecond):
		}
		raw, err := os.ReadFile(pid)
		if err == nil && strings.TrimSpace(string(raw)) == strconv.Itoa(child.Process.Pid) && admin.Ping() == nil {
			break
		}
	}
	var actual string
	if err := admin.QueryRow("SELECT @@datadir").Scan(&actual); err != nil || !strings.EqualFold(filepath.Clean(actual), filepath.Clean(data)) {
		t.Fatal("临时数据库目录核对失败，停止测试")
	}
	t.Cleanup(func() { _, _ = admin.Exec("SHUTDOWN") })
	if _, err := admin.Exec("CREATE DATABASE postrace_test CHARACTER SET utf8mb4"); err != nil {
		t.Fatal(err)
	}
	cfg.DBName = "postrace_test"
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, name := range []string{"postmark", "pooling", "dispatch", "tracking", "tracking-legs", "workdesk", "atlas", "atlas-review-notes",
		"appearance", "auth", "email-verification", "password-recovery", "platform", "platform-audit", "rate-limits", "recovery-directory", "security-events", "settings"} {
		contents, err := os.ReadFile(filepath.Join("..", "..", "database", name+".sql"))
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range strings.Split(string(contents), ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("初始化 %s 失败 %v", name, err)
			}
		}
	}
	return db, databaseTarget{Driver: "mariadb", Host: "127.0.0.1", Port: number, Name: cfg.DBName, Username: cfg.User, Password: password}
}
