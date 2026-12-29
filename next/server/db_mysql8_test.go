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
)

// 使用 Oracle MySQL 的独立程序与全新数据目录。禁用 X 协议，避免抢占系统端口。
func isolatedMySQL8(t *testing.T) (*sql.DB, databaseTarget) {
	t.Helper()
	home := os.Getenv("POSTMARK_TEST_MYSQL8_HOME")
	if home == "" {
		t.Skip("指定 POSTMARK_TEST_MYSQL8_HOME 测试 MySQL 8.4")
	}
	root := t.TempDir()
	data := filepath.Join(root, "data")
	pid := filepath.Join(root, "sql.pid")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	path := filepath.Join(home, "bin", "mysqld")
	args := []string{"--no-defaults", "--basedir=" + home, "--datadir=" + data, "--tmpdir=" + root, "--mysqlx=OFF", "--innodb-buffer-pool-size=32M", "--max-connections=24", "--secure-file-priv=NULL", "--log-error=" + filepath.Join(root, "server.log")}
	t.Cleanup(func() {
		if t.Failed() {
			b, _ := os.ReadFile(filepath.Join(root, "server.log"))
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, "[ERROR]") && !strings.Contains(strings.ToLower(line), "password") {
					t.Log(line)
				}
			}
		}
	})
	initial := exec.Command(path, append(args, "--initialize-insecure")...)
	initial.Dir = root
	if err := initial.Run(); err != nil {
		t.Fatal("初始化隔离 MySQL 失败", err)
	}
	target := databaseTarget{Driver: "mysql", Host: "127.0.0.1", Port: port, Username: "test_ledger", Password: letterRandom(24), Name: "postmark_test"}
	file := filepath.Join(root, "fixture.sql")
	sqlText := "ALTER USER 'root'@'localhost' IDENTIFIED BY 'Aa1!" + letterRandom(24) + "';\n" +
		"CREATE USER 'test_ledger'@'127.0.0.1' IDENTIFIED BY '" + target.Password + "';\n" +
		"CREATE DATABASE postmark_test CHARACTER SET utf8mb4;\n" +
		"GRANT ALL PRIVILEGES ON postmark_test.* TO 'test_ledger'@'127.0.0.1';\n" +
		"GRANT SHUTDOWN ON *.* TO 'test_ledger'@'127.0.0.1';\n"
	if err = os.WriteFile(file, []byte(sqlText), 0600); err != nil {
		t.Fatal(err)
	}
	child := exec.Command(path, append(args, "--no-monitor", "--bind-address=127.0.0.1", "--port="+strconv.Itoa(port), "--pid-file="+pid, "--init-file="+file)...)
	child.Dir = root
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = child.Wait(); close(exited) }()
	t.Cleanup(func() {
		select {
		case <-exited:
			return
		case <-time.After(5 * time.Second):
			_ = child.Process.Kill()
			<-exited
		}
	})
	db, e := target.open()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	deadline := time.Now().Add(55 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatal("等待独立 MySQL 8.4 启动超时")
		}
		select {
		case <-exited:
			t.Fatal("MySQL 进程启动失败")
		case <-time.After(150 * time.Millisecond):
		}
		b, err := os.ReadFile(pid)
		if err == nil && strings.TrimSpace(string(b)) == strconv.Itoa(child.Process.Pid) && db.Ping() == nil {
			break
		}
	}
	var actual, version string
	if err = db.QueryRow("SELECT @@datadir,VERSION()").Scan(&actual, &version); err != nil || !strings.EqualFold(filepath.Clean(actual), filepath.Clean(data)) || !strings.HasPrefix(version, "8.") {
		t.Fatal("测试实例目录或版本不符")
	}
	t.Cleanup(func() {
		stop, e := target.open()
		if e == nil {
			defer stop.Close()
			_, _ = stop.Exec("SHUTDOWN")
		}
	})
	return db, target
}

func TestMySQL8Business(t *testing.T) {
	t.Setenv("POSTMARK_SCHEMA_DIR", "../../database")
	db, _ := isolatedMySQL8(t)
	cfg := pgInstallOptions()
	if err := initializeDatabase(db, cfg); err != nil {
		t.Fatal(err)
	}
	s := newMySQLServer(db, cfg.username, cfg.version)
	defer s.Close()
	client := letterClient{t: t, server: s}
	client.login(cfg.username, cfg.password)
	testLetterWorkflow(t, client, db)
	testDispatchFlow(t, client, db)
	coreMemberLifecycle(t, s, client.cookie)
}
