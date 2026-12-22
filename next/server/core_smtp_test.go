package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// 只连接临时回环服务，通过合成证书和账号检查真实的 SMTP 客户端会话。
func TestCoreLocalSMTP(t *testing.T) {
	t.Run("TLS", func(t *testing.T) { testSMTP(t, false, true) })
	t.Run("STARTTLS", func(t *testing.T) { testSMTP(t, true, true) })
	t.Run("拒绝降级", func(t *testing.T) { testSMTP(t, true, false) })
}
func testSMTP(t *testing.T, upgrade, available bool) {
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	config := &tls.Config{Certificates: fixture.TLS.Certificates, MinVersion: tls.VersionTLS12}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if !upgrade && err == nil {
		listener = tls.NewListener(listener, config)
	}
	fixture.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	received := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		in := textproto.NewReader(bufio.NewReader(conn))
		fmt.Fprint(conn, "220 local.example.invalid ESMTP\r\n")
		protected := !upgrade
		for {
			line, err := in.ReadLine()
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO ") && !protected && available:
				fmt.Fprint(conn, "250-local.example.invalid\r\n250 STARTTLS\r\n")
			case line == "STARTTLS" && !protected && available:
				fmt.Fprint(conn, "220 Ready to start TLS\r\n")
				conn = tls.Server(conn, config)
				in = textproto.NewReader(bufio.NewReader(conn))
				protected = true
			case !protected && strings.HasPrefix(line, "AUTH "):
				t.Error("未加密时尝试了认证")
				return
			case strings.HasPrefix(line, "EHLO "):
				fmt.Fprint(conn, "250-local.example.invalid\r\n250 AUTH PLAIN\r\n")
			case line == "AUTH PLAIN "+base64.StdEncoding.EncodeToString([]byte("\x00tester\x00dummy")):
				fmt.Fprint(conn, "235 accepted\r\n")
			case strings.HasPrefix(line, "MAIL FROM:<test@example.invalid>"), line == "RCPT TO:<sample@example.invalid>":
				fmt.Fprint(conn, "250 accepted\r\n")
			case line == "DATA":
				fmt.Fprint(conn, "354 ready\r\n")
				body, err := in.ReadDotBytes()
				if err != nil {
					return
				}
				received <- string(body)
				fmt.Fprint(conn, "250 accepted\r\n")
			case line == "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "500 unexpected\r\n")
				return
			}
		}
	}()
	send := smtpSender(listener.Addr().String(), "127.0.0.1", "tester", "dummy", "test@example.invalid", roots, upgrade)
	if !available {
		if send(context.Background(), "sample@example.invalid", "示例邮件", "演示正文") == nil {
			t.Fatal("降级连接未被拦截")
		}
		return
	}
	if err := send(context.Background(), "sample@example.invalid", "示例邮件", "演示正文"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(<-received, base64.StdEncoding.EncodeToString([]byte("演示正文"))) {
		t.Fatal("未收到测试正文")
	}
}
