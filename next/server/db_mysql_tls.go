package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// 证书与端点由运维配置，只适用于原站环境变量指定的业务库。
// 迁移、向导和独立恢复目标不能继承原业务库的证书指纹。
func configureMySQLTLS(cfg *mysql.Config, caFile, binding string) error {
	caFile = strings.TrimSpace(caFile)
	binding = strings.TrimSpace(binding)
	if binding == "" && (caFile == "" || cfg.TLS == nil) {
		return nil
	}
	if cfg.Net != "tcp" || cfg.TLS == nil || cfg.TLSConfig != "true" || cfg.AllowFallbackToPlaintext || cfg.TLS.InsecureSkipVerify {
		return errors.New("数据库证书校验要求 TCP 与 tls=true，不能跳过校验或回退到明文")
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host == "" || port == "" {
		return errors.New("数据库 TLS 连接端点无效")
	}
	if caFile == "" {
		return errors.New("固定数据库证书时必须提供专用 CA 文件")
	}
	roots := x509.NewCertPool()
	pem, err := os.ReadFile(caFile)
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return errors.New("数据库 CA 文件无效或不可读")
	}
	conf := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, RootCAs: roots}
	if binding != "" {
		addr, fingerprint, ok := strings.Cut(binding, "@")
		digest, err := hex.DecodeString(fingerprint)
		if !ok || err != nil || len(digest) != sha256.Size || !strings.EqualFold(addr, cfg.Addr) {
			return errors.New("数据库证书绑定须为当前主机:端口@证书的 SHA-256 十六进制指纹")
		}
		conf.VerifyConnection = pinnedMySQLPeer(host, roots, [sha256.Size]byte(digest))
		// 旧式托管证书可能完全不带 SAN。此分支用下方强制校验替代 Go 默认的主机名流程。
		// 每次握手均校验证书链、用途、有效期和指定端点的叶证书，有 SAN 时同时校验主机名。
		conf.InsecureSkipVerify = true
	}
	cfg.TLS = conf
	return nil
}

func pinnedMySQLPeer(host string, roots *x509.CertPool, pin [sha256.Size]byte) func(tls.ConnectionState) error {
	return func(state tls.ConnectionState) error {
		if roots == nil || len(state.PeerCertificates) == 0 {
			return errors.New("数据库未提供可核对的证书链")
		}
		leaf := state.PeerCertificates[0]
		if leaf.IsCA || sha256.Sum256(leaf.Raw) != pin {
			return errors.New("数据库服务器证书与绑定指纹不符")
		}
		opts := x509.VerifyOptions{Roots: roots, Intermediates: x509.NewCertPool(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		for _, cert := range state.PeerCertificates[1:] {
			opts.Intermediates.AddCert(cert)
		}
		for _, ext := range leaf.Extensions {
			if ext.Id.Equal([]int{2, 5, 29, 17}) {
				opts.DNSName = host
				break
			}
		}
		if _, err := leaf.Verify(opts); err != nil {
			return errors.New("数据库服务器证书链、用途、期限或主机名校验失败")
		}
		return nil
	}
}

// 从应用连接池的同一个会话读取加密状态，不记录主机名、连接串或业务数据。
func verifyMySQLSession(ctx context.Context, db *sql.DB) error {
	state := mysqlSessionState(ctx, db)
	if state.State != "tls" || state.Version != "TLSv1.2" && state.Version != "TLSv1.3" {
		return errors.New("无法确认业务库会话使用 TLS 1.2 或更高版本")
	}
	log.Printf("业务库会话已核验 %s %s", state.Version, state.Cipher)
	return nil
}
