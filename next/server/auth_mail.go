package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"time"
)

type accountSender func(context.Context, string, string, string) error

// 仅 MySQL 模式显式启用独立版的账号邮件服务。认证前必须建立受信 TLS 连接。
func configuredSender() (accountSender, error) {
	addr := os.Getenv("POSTRACE_SMTP_ADDR")
	if addr == "" {
		return nil, nil
	}
	host, _, err := net.SplitHostPort(addr)
	user, pass, from := os.Getenv("POSTRACE_SMTP_USER"), os.Getenv("POSTRACE_SMTP_PASSWORD"), os.Getenv("POSTRACE_SMTP_FROM")
	if err != nil || host == "" || user == "" || pass == "" || !bareMailbox(from) {
		return nil, errors.New("账号邮件 SMTP 配置不完整")
	}
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("POSTRACE_SMTP_SECURITY")))
	if mode != "" && mode != "tls" && mode != "starttls" {
		return nil, errors.New("SMTP 加密方式仅支持 tls 或 starttls")
	}
	return smtpSender(addr, host, user, pass, from, nil, mode == "starttls"), nil
}

func smtpSender(addr, host, user, pass, from string, roots *x509.CertPool, upgrade bool) accountSender {
	return func(ctx context.Context, to, subject, body string) error {
		if !bareMailbox(to) || strings.ContainsAny(subject, "\r\n") {
			return errors.New("账号邮件地址或主题无效")
		}
		dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 6 * time.Second}, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: roots}}
		var conn net.Conn
		var err error
		if upgrade {
			conn, err = dialer.NetDialer.DialContext(ctx, "tcp", addr)
		} else {
			conn, err = dialer.DialContext(ctx, "tcp", addr)
		}
		if err != nil {
			return err
		}
		defer conn.Close()
		if err = conn.SetDeadline(time.Now().Add(12 * time.Second)); err != nil {
			return err
		}
		client, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer client.Close()
		if upgrade {
			if offered, _ := client.Extension("STARTTLS"); !offered {
				return errors.New("邮件服务未提供 STARTTLS，已停止发送")
			}
			if err = client.StartTLS(dialer.Config); err != nil {
				return err
			}
		}
		if state, ok := client.TLSConnectionState(); !ok || !state.HandshakeComplete || len(state.VerifiedChains) == 0 {
			return errors.New("邮件服务 TLS 验证失败")
		}
		if err = client.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
			return err
		}
		if err = client.Mail(from); err != nil {
			return err
		}
		if err = client.Rcpt(to); err != nil {
			return err
		}
		out, err := client.Data()
		if err != nil {
			return err
		}
		if err = writeMailParts(out, from, to, subject, body); err != nil {
			return err
		}
		if err = out.Close(); err != nil {
			var reply *textproto.Error
			if errors.As(err, &reply) {
				return err
			}
			return uncertainSMTP
		}
		_ = client.Quit()
		return nil
	}
}

func writeMailParts(out io.Writer, from, to, subject, body string) error {
	parts := multipart.NewWriter(out)
	if _, err := fmt.Fprintf(out, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n", from, to, mime.BEncoding.Encode("UTF-8", subject), time.Now().Format(time.RFC1123Z), parts.Boundary()); err != nil {
		return err
	}
	for i, content := range []string{body, "<div style=\"white-space:pre-wrap\">" + html.EscapeString(body) + "</div>"} {
		typ := []string{"text/plain", "text/html"}[i]
		p, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {typ + "; charset=utf-8"}, "Content-Transfer-Encoding": {"base64"}})
		if err != nil {
			return err
		}
		encoded := base64.StdEncoding.EncodeToString([]byte(content))
		for len(encoded) > 0 {
			n := min(len(encoded), 76)
			if _, err = fmt.Fprintf(p, "%s\r\n", encoded[:n]); err != nil {
				return err
			}
			encoded = encoded[n:]
		}
	}
	return parts.Close()
}
func bareMailbox(value string) bool {
	if len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	a, err := mail.ParseAddress(value)
	return err == nil && a.Address == value
}
