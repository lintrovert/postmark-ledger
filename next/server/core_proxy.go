package main

import (
	"errors"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var dnsLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func configuredSiteHost() (string, error) {
	host := strings.ToLower(os.Getenv("POSTMARK_SITE_HOST"))
	if host == "" {
		return "", nil
	}
	invalid := errors.New("POSTMARK_SITE_HOST 须填写单个站点主机名，可带非默认端口，不含协议、路径或通配符")
	name := host
	if strings.Contains(host, ":") {
		h, p, err := net.SplitHostPort(host)
		n, parseErr := strconv.Atoi(p)
		if err != nil || parseErr != nil || strconv.Itoa(n) != p || n < 1 || n > 65535 || n == 443 {
			return "", invalid
		}
		name = h
	}
	if len(name) > 253 || localAddress(name) {
		return "", invalid
	}
	for _, label := range strings.Split(name, ".") {
		if !dnsLabel.MatchString(label) {
			return "", invalid
		}
	}
	return host, nil
}

// 仅信任本机直连反代，不能从 X-Forwarded-Host 或客户端自报地址决定站点。
func (s *Server) validateSource(r *http.Request) bool {
	if s.siteHost == "" {
		if r.TLS != nil && s.direct != nil {
			return s.direct.acceptHost(r)
		}
		return !s.localOnly || localAddress(r.Host)
	}
	remote, port, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(remote).IsLoopback() || !strings.EqualFold(r.Host, s.siteHost) {
		return false
	}
	proto := r.Header.Values("X-Forwarded-Proto")
	if len(proto) != 1 || proto[0] != "https" {
		return false
	}
	if forwarded := r.Header.Values("X-Forwarded-Host"); len(forwarded) > 0 && (len(forwarded) != 1 || !strings.EqualFold(forwarded[0], s.siteHost)) {
		return false
	}
	if supplied := r.Header.Values("X-Real-IP"); len(supplied) > 0 {
		ip := net.ParseIP(supplied[0])
		if len(supplied) != 1 || ip == nil {
			return false
		}
		r.RemoteAddr = net.JoinHostPort(ip.String(), port)
	}
	return true
}
