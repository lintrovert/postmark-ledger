package hota

import (
	"net/http"
	"testing"
)

// 跨包联调使用临时签名密钥。正式可执行程序永远不能从文件加载验签公钥。
func FixtureConfig(t *testing.T, path string) Config {
	if !testing.Testing() {
		panic("仅限 go test")
	}
	t.Helper()
	cfg := Environment(Edition)
	cfg.key = readPublisherKey(path)
	if cfg.key == nil {
		t.Fatal("缺少测试公钥")
	}
	return cfg
}

// WithTransport 把更新域名的请求交给本机模拟中心。
func (c Config) WithTransport(t *testing.T, transport http.RoundTripper) Config {
	if !testing.Testing() {
		panic("仅限 go test")
	}
	t.Helper()
	c.transport = transport
	return c
}
