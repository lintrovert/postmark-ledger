package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/acme"
)

// 本地签发器校验 HTTP 验证及请求内的主机名。不会与证书服务建立连接。
type testCertificateService struct {
	id          acme.AuthzID
	path, value string
	ipProfile   bool
}

func (f *testCertificateService) Register(_ context.Context, a *acme.Account, agree func(string) bool) (*acme.Account, error) {
	if !agree("test") || len(a.Contact) != 0 {
		return nil, errors.New("账号参数异常")
	}
	return a, acme.ErrAccountAlreadyExists
}
func (f *testCertificateService) AuthorizeOrder(_ context.Context, ids []acme.AuthzID, opts ...acme.OrderOption) (*acme.Order, error) {
	f.id = ids[0]
	f.ipProfile = len(opts) == 1
	return &acme.Order{URI: "test-order", AuthzURLs: []string{"test-auth"}}, nil
}
func (f *testCertificateService) GetAuthorization(context.Context, string) (*acme.Authorization, error) {
	return &acme.Authorization{Identifier: f.id, Status: acme.StatusPending, Challenges: []*acme.Challenge{{Type: "dns-01"}, {Type: "http-01", Token: "postmark_token"}}}, nil
}
func (f *testCertificateService) HTTP01ChallengeResponse(s string) (string, error) {
	return s + ".test-response", nil
}
func (f *testCertificateService) Accept(_ context.Context, ch *acme.Challenge) (*acme.Challenge, error) {
	if f.path != "/.well-known/acme-challenge/postmark_token" || f.value != "postmark_token.test-response" {
		return nil, errors.New("验证值未发布")
	}
	return ch, nil
}
func (f *testCertificateService) WaitAuthorization(context.Context, string) (*acme.Authorization, error) {
	return &acme.Authorization{Identifier: f.id, Status: acme.StatusValid}, nil
}
func (f *testCertificateService) WaitOrder(context.Context, string) (*acme.Order, error) {
	return &acme.Order{Status: acme.StatusReady}, nil
}
func (f *testCertificateService) CreateCertFromOrder(_ context.Context, _ *acme.Order, der []byte, bundle bool) ([][]byte, string, error) {
	req, err := x509.ParseCertificateRequest(der)
	if err != nil || req.CheckSignature() != nil || !bundle || f.path != "" || f.value != "" {
		return nil, "", errors.New("证书请求异常")
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(11), Subject: pkix.Name{CommonName: "测试网点"}, DNSNames: req.DNSNames, IPAddresses: req.IPAddresses,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(5 * 24 * time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(10), Subject: pkix.Name{CommonName: "测试签发机构"}, BasicConstraintsValid: true, IsCA: true,
		NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, "", err
	}
	cert, err := x509.CreateCertificate(rand.Reader, leaf, ca, req.PublicKey, caKey)
	return [][]byte{cert, caDER}, "", err
}
func TestSiteACMEIdentifiers(t *testing.T) {
	for _, host := range []string{"localhost", "lan.internal", "host.test", "[::1]", "127.0.0.1", "::1", "192.168.0.1", "169.254.1.1", "100.64.0.1", "2001:db8::1", "10.0.0.1", "203.0.113.4"} {
		if publicCertificateHost(host) {
			t.Fatal("应拒绝向外部签发服务提交", host)
		}
	}
	for _, host := range []string{"example.org", "8.8.8.8", "2606:4700:4700::1111"} {
		f := &testCertificateService{}
		origin := "https://" + net.JoinHostPort(host, "8443")
		record, err := completeOrder(context.Background(), f, tlsRecord{Origin: origin, Mode: "auto", Enabled: true}, func(p, v string) { f.path, f.value = p, v })
		if err != nil {
			t.Fatal(err)
		}
		ip := net.ParseIP(host) != nil
		if f.id.Value != host || (f.id.Type == "ip") != ip || f.ipProfile != ip {
			t.Fatal("签发类型与域名或 IP 不匹配")
		}
		if _, err := parseSitePair(origin, record.Chain, record.Key, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

func waitCertificate(t *testing.T, s *Server) tlsView {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if state := s.tlsStatus(); !state.Busy {
			return state
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("证书申请未完成")
	return tlsView{}
}

func TestSiteACMERenewal(t *testing.T) {
	s := coreDemo(t)
	m := isolatedSiteTLS(t, s)
	admin := coreLogin(t, s, "admin", "Local1234!")
	const origin = "https://example.org"
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"http://example.org"}`, 200)
	in := tlsChange{Action: "auto", Origin: origin, Password: "Local1234!"}
	postSiteTLS(t, s, admin, in, 422)
	in.Agree = true
	var attempts atomic.Int32
	ready, release := make(chan struct{}), make(chan struct{})
	m.issue = func(ctx context.Context, r tlsRecord, challenge func(string, string)) (tlsRecord, error) {
		switch attempts.Add(1) {
		case 1:
			challenge("/.well-known/acme-challenge/test", "proof")
			close(ready)
			select {
			case <-release:
			case <-ctx.Done():
				return r, ctx.Err()
			}
		case 2:
			return r, errors.New("模拟临时失败")
		}
		f := &testCertificateService{}
		return completeOrder(ctx, f, r, func(p, v string) { challenge(p, v); f.path, f.value = p, v })
	}
	if !postSiteTLS(t, s, admin, in, 200).Busy {
		t.Fatal("自动申请没有进入等待验证状态")
	}
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("未发布验证值")
	}
	coreRequest(t, s, admin, "PUT", "/api/appearance", `{"site_url":"https://other.example.org"}`, 409)
	postSiteTLS(t, s, admin, in, 409)
	if got := checkSiteSocket(t, m, "http://example.org", "example.org:80", "/.well-known/acme-challenge/test", "", 200); got != "proof" {
		t.Fatal("验证值错误")
	}
	checkSiteSocket(t, m, "http://example.org", "evil.example.org", "/.well-known/acme-challenge/test", "", 404)
	checkSiteSocket(t, m, "http://example.org", "", "/api/site", "", 404)
	close(release)
	v := waitCertificate(t, s)
	if !v.Enabled || !v.Active || v.Mode != "auto" || v.Next < time.Now().Add(2*24*time.Hour).Unix() || v.Next >= v.Expires {
		t.Fatalf("签发后未正确安排续期 %+v", v)
	}
	checkSiteSocket(t, m, "http://example.org", "", "/.well-known/acme-challenge/test", "", http.StatusNotFound)
	m.mu.Lock()
	firstPair := m.pair
	m.next = time.Now().Add(-time.Second)
	m.mu.Unlock()
	m.renewWhenDue()
	v = waitCertificate(t, s)
	if !v.Enabled || !v.Active || v.Problem == "" || v.Next <= time.Now().Unix() || v.Next > time.Now().Add(16*time.Minute).Unix() || attempts.Load() != 2 {
		t.Fatalf("无人访问的续期失败应保留原证书并重试 %+v", v)
	}
	m.mu.RLock()
	if m.pair != firstPair {
		t.Error("续期失败不应更换私钥")
	}
	m.mu.RUnlock()
	in.Action = "renew"
	postSiteTLS(t, s, admin, in, 200)
	v = waitCertificate(t, s)
	if !v.Active || v.Problem != "" || attempts.Load() != 3 {
		t.Fatal("重新签发没有成功")
	}
	m.mu.RLock()
	if m.pair == firstPair {
		t.Error("新证书没有生效")
	}
	m.mu.RUnlock()
	in.Action = "disable"
	if off := postSiteTLS(t, s, admin, in, 200); off.Next != 0 || off.Active || off.Redirect || off.Enabled {
		t.Fatal("关闭后应停止自动续期和监听")
	}
	m.renewWhenDue()
	if attempts.Load() != 3 || s.siteAddressLocked() {
		t.Fatal("关闭后仍触发了续期")
	}
}
