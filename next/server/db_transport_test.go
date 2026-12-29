package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestTransportObservation(t *testing.T) {
	for _, a := range []struct {
		protocol, suite string
		complete        bool
		want            string
	}{
		{"TLSv1.3", "TLS_AES_128_GCM_SHA256", true, "tls"},
		{"TLSv1.2", "ECDHE-RSA-AES128-GCM-SHA256", true, "tls"},
		{"", "", true, "plain"}, {"", "", false, "unknown"},
		{"TLSv1.3", "", true, "unknown"}, {"TLSv1.3", "bad\nentry", true, "unknown"},
		{"TLSv1.2", "ok", false, "unknown"}, {"other", "abc", true, "unknown"},
	} {
		value := observedTransport(a.protocol, a.suite, a.complete)
		if value.State != a.want || value.State != "tls" && (value.Version != "" || value.Cipher != "") {
			t.Fatalf("会话状态错误 %+v", value)
		}
	}
}
func TestDatabaseTLSBinding(t *testing.T) {
	now := time.Now()
	newKey := func() *ecdsa.PrivateKey {
		key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		return key
	}
	caKey := newKey()
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test database root"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caRaw, err := x509.CreateCertificate(rand.Reader, root, root, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "root.pem")
	if err = os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caRaw}), 0600); err != nil {
		t.Fatal(err)
	}
	makeCert := func(dns []string, usage x509.ExtKeyUsage, until time.Time) *x509.Certificate {
		key := newKey()
		spec := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: now.Add(-time.Hour), NotAfter: until, ExtKeyUsage: []x509.ExtKeyUsage{usage}, DNSNames: dns, Subject: pkix.Name{CommonName: "Legacy database"}}
		raw, e := x509.CreateCertificate(rand.Reader, spec, root, &key.PublicKey, caKey)
		if e != nil {
			t.Fatal(e)
		}
		cert, e := x509.ParseCertificate(raw)
		if e != nil {
			t.Fatal(e)
		}
		return cert
	}
	cfg := func(tail string) *mysql.Config {
		c, e := mysql.ParseDSN("user@tcp(db.example.invalid:3306)/test?" + tail)
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	original := makeCert(nil, x509.ExtKeyUsageServerAuth, now.Add(time.Minute*20))
	binding := func(leaf *x509.Certificate) string {
		return fmt.Sprintf("db.example.invalid:3306@%x", sha256.Sum256(leaf.Raw))
	}
	pin := binding(original)
	for _, p := range []string{"tls=preferred", "tls=skip-verify", "tls=false", "tls=true&allowFallbackToPlaintext=true"} {
		if configureMySQLTLS(cfg(p), file, pin) == nil {
			t.Fatal("接受了无法验证的传输模式")
		}
	}
	for _, p := range []string{"invalid", "different.example.invalid:3306@" + pin[len("db.example.invalid:3306@"):], "db.example.invalid:4444@" + pin[len("db.example.invalid:3306@"):]} {
		if configureMySQLTLS(cfg("tls=true"), file, p) == nil {
			t.Fatal("接受了非目标端点")
		}
	}
	if configureMySQLTLS(cfg("tls=true"), "", pin) == nil {
		t.Fatal("不可丢失信任根")
	}
	strict := cfg("tls=true")
	if configureMySQLTLS(strict, file, "") != nil || strict.TLS.InsecureSkipVerify || strict.TLS.ServerName != "db.example.invalid" {
		t.Fatal("未绑定时应按标准主机名校验")
	}
	check := func(cert *x509.Certificate, pin string, ok bool) {
		t.Helper()
		c := cfg("tls=true")
		if e := configureMySQLTLS(c, file, pin); e != nil {
			t.Fatal(e)
		}
		if c.TLS.VerifyConnection == nil || c.AllowFallbackToPlaintext || c.TLS.MinVersion != tls.VersionTLS12 {
			t.Fatal("证书校验和 TLS 下限不可缺失")
		}
		if e := c.TLS.Clone().VerifyConnection(tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}); (e == nil) != ok {
			t.Fatal("身份验证结果与预期不符", e)
		}
	}
	check(original, pin, true)
	valid := makeCert([]string{"db.example.invalid"}, x509.ExtKeyUsageServerAuth, now.Add(time.Minute*20))
	check(valid, pin, false)
	check(valid, binding(valid), true)
	for _, bad := range []*x509.Certificate{
		makeCert([]string{"other.example.invalid"}, x509.ExtKeyUsageServerAuth, now.Add(time.Minute*20)),
		makeCert(nil, x509.ExtKeyUsageServerAuth, now.Add(-time.Minute)),
		makeCert(nil, x509.ExtKeyUsageClientAuth, now.Add(time.Minute*20)),
	} {
		check(bad, binding(bad), false)
	}
	if pinnedMySQLPeer("db.example.invalid", x509.NewCertPool(), sha256.Sum256(original.Raw))(tls.ConnectionState{PeerCertificates: []*x509.Certificate{original}}) == nil {
		t.Fatal("空信任库不应通过")
	}
}
