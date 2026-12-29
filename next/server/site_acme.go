package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
)

func publicCertificateHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.Is4In6() {
			return false
		}
		for _, block := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32"} {
			if netip.MustParsePrefix(block).Contains(ip) {
				return false
			}
		}
		return true
	}
	if !strings.Contains(host, ".") {
		return false
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".test", ".invalid", ".example", ".arpa", ".lan"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}

type orderClient interface {
	Register(context.Context, *acme.Account, func(string) bool) (*acme.Account, error)
	AuthorizeOrder(context.Context, []acme.AuthzID, ...acme.OrderOption) (*acme.Order, error)
	GetAuthorization(context.Context, string) (*acme.Authorization, error)
	HTTP01ChallengeResponse(string) (string, error)
	Accept(context.Context, *acme.Challenge) (*acme.Challenge, error)
	WaitAuthorization(context.Context, string) (*acme.Authorization, error)
	WaitOrder(context.Context, string) (*acme.Order, error)
	CreateCertFromOrder(context.Context, *acme.Order, []byte, bool) ([][]byte, string, error)
}

func issueSiteCertificate(ctx context.Context, r tlsRecord, challenge func(string, string)) (tlsRecord, error) {
	var account *ecdsa.PrivateKey
	var err error
	if len(r.AccountKey) > 0 {
		account, err = x509.ParseECPrivateKey(r.AccountKey)
	} else {
		account, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err == nil {
			r.AccountKey, err = x509.MarshalECPrivateKey(account)
		}
	}
	if err != nil {
		return r, errors.New("证书账号密钥不可用。")
	}
	client := &acme.Client{Key: account, DirectoryURL: acme.LetsEncryptURL, HTTPClient: &http.Client{Timeout: 30 * time.Second}}
	return completeOrder(ctx, client, r, challenge)
}

func completeOrder(ctx context.Context, client orderClient, r tlsRecord, challenge func(string, string)) (tlsRecord, error) {
	u, err := url.Parse(r.Origin)
	if err != nil || !publicCertificateHost(u.Hostname()) {
		return r, errors.New("免费证书需要公网域名或公网 IP。")
	}
	host := u.Hostname()
	if _, err = client.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return r, errors.New("无法注册或连接证书服务，请检查网络和签发限制。")
	}
	ids := acme.DomainIDs(host)
	template := &x509.CertificateRequest{DNSNames: []string{host}}
	var options []acme.OrderOption
	if ip := net.ParseIP(host); ip != nil {
		ids = acme.IPIDs(host)
		template = &x509.CertificateRequest{IPAddresses: []net.IP{ip}}
		options = append(options, acme.WithOrderIssuanceProfile("shortlived"))
	}
	order, err := client.AuthorizeOrder(ctx, ids, options...)
	if err != nil || order == nil {
		return r, errors.New("证书申请未受理，请核对站点地址和签发限制。")
	}
	validation := errors.New("站点验证未通过，请检查公网解析、防火墙和 TCP 80 端口。")
	for _, link := range order.AuthzURLs {
		a, err := client.GetAuthorization(ctx, link)
		if err != nil || a == nil || a.Identifier != ids[0] {
			return r, validation
		}
		if a.Status == acme.StatusValid {
			continue
		}
		var ch *acme.Challenge
		for _, v := range a.Challenges {
			if v != nil && v.Type == "http-01" {
				ch = v
				break
			}
		}
		if ch == nil || ch.Token == "" || strings.ContainsAny(ch.Token, "./?#") {
			return r, validation
		}
		value, err := client.HTTP01ChallengeResponse(ch.Token)
		if err != nil {
			return r, validation
		}
		challenge("/.well-known/acme-challenge/"+ch.Token, value)
		if _, err = client.Accept(ctx, ch); err != nil {
			challenge("", "")
			return r, validation
		}
		verified, err := client.WaitAuthorization(ctx, link)
		challenge("", "")
		if err != nil || verified == nil || verified.Status != acme.StatusValid {
			return r, validation
		}
	}
	ready, err := client.WaitOrder(ctx, order.URI)
	if err != nil || ready == nil || ready.Status != acme.StatusReady {
		return r, errors.New("证书服务尚未批准签发，请稍后重试。")
	}
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return r, errors.New("生成站点私钥失败。")
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, template, private)
	if err != nil {
		return r, errors.New("创建证书请求失败。")
	}
	chain, _, err := client.CreateCertFromOrder(ctx, ready, csr, true)
	if err != nil || len(chain) == 0 {
		return r, errors.New("证书签发失败，请稍后重试。")
	}
	encoded, err := x509.MarshalECPrivateKey(private)
	if err != nil {
		return r, errors.New("无法保存站点私钥。")
	}
	var buff bytes.Buffer
	for _, der := range chain {
		if err = pem.Encode(&buff, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
			return r, errors.New("证书格式无效。")
		}
	}
	r.Key = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: encoded})
	r.Chain = buff.Bytes()
	return r, nil
}

// 在有效期剩余三分之一时续期，无人访问也能自动运行。失败后保留仍在使用的证书。
func (m *siteTLS) scheduleLocked() {
	if m.timer != nil {
		m.timer.Stop()
		m.timer = nil
	}
	m.next = time.Time{}
	if m.closed || m.pending || !m.record.Enabled || m.record.Mode != "auto" || m.pair == nil {
		return
	}
	leaf := m.pair.Leaf
	m.next = leaf.NotAfter.Add(-leaf.NotAfter.Sub(leaf.NotBefore) / 3)
	if m.failures > 0 {
		m.next = time.Now().Add(min(6*time.Hour, 15*time.Minute<<min(5, m.failures-1)))
	}
	if m.next.Before(time.Now()) {
		m.next = time.Now().Add(10 * time.Second)
	}
	m.timer = time.AfterFunc(time.Until(m.next), m.renewWhenDue)
}
func (m *siteTLS) renewWhenDue() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.pending || !m.record.Enabled || m.record.Mode != "auto" || time.Now().Before(m.next) {
		return
	}
	if err := m.requestLocked(m.record); err != nil {
		m.failures++
		m.problem = err.Error()
		m.scheduleLocked()
	}
}
func (m *siteTLS) requestLocked(r tlsRecord) error {
	if err := m.prepareStorage(); err != nil {
		return err
	}
	u, err := url.Parse(r.Origin)
	if err != nil || u.Hostname() == "" {
		return apiError(422, "站点地址无效。")
	}
	if err := m.openLocked(r.Origin, true); err != nil {
		return err
	}
	m.pending = true
	m.challengeHost = u.Hostname()
	m.problem = ""
	m.scheduleLocked()
	go func() {
		ctx, cancel := context.WithTimeout(m.ctx, 4*time.Minute)
		defer cancel()
		fresh, err := m.issue(ctx, r, func(path, value string) {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.challengePath, m.challengeText = path, value
		})
		m.mu.Lock()
		defer m.mu.Unlock()
		m.pending = false
		m.challengeHost = ""
		m.challengePath = ""
		m.challengeText = ""
		if m.closed {
			return
		}
		if err == nil {
			pair, e := parseSitePair(r.Origin, fresh.Chain, fresh.Key, time.Now())
			if e == nil {
				e = m.store(fresh)
			}
			if e == nil {
				m.record = fresh
				m.pair = pair
				m.failures = 0
				m.problem = ""
				m.scheduleLocked()
				return
			}
			err = e
		}
		m.problem = err.Error()
		if !m.record.Enabled {
			m.closeLocked()
			return
		}
		m.failures++
		m.scheduleLocked()
	}()
	return nil
}
