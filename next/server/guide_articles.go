package main

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// 自动核查只使用检索服务返回的公开文章。主动导入另行限制到规范的官方公告和公开笔记路径。
var newsPath = regexp.MustCompile(`^/(?:[a-z]{2,12}/report/[0-9]{4}/[0-9-]+\.html?|(?:roll|jjxw|china|tech|stock)/20[0-9]{2}-[0-9]{2}-[0-9]{2}/doc-[0-9a-z]+\.shtml|Html/20[0-9]{2}-[0-9]{2}-[0-9]{2}/[0-9]{5,12}\.html|[a-z]+/20[0-9]{2}/[a-zA-Z0-9_/-]+\.shtml|a/\d{5,16}_\d{3,16}/?|rain/a/\w{9,24}|newsDetail_forward_\d{6,12}|dy/article/[A-Z0-9]{10,24}\.html|article/\d{12,24}/?|s/blog_[A-Za-z0-9]{12,36}\.html|[a-z0-9-]{10,128}/?)$`)

var publicNewsPath = regexp.MustCompile(`^/(?:[a-zA-Z0-9_-]{1,42}/){1,10}(?:t?20[0-9]{6}_)?[a-zA-Z0-9_-]{6,60}\.s?html?$`)

func readableArticle(src guideSource) bool {
	clean, grade := canonicalSource(src.URL)
	if grade < 2 || clean != src.URL {
		return false
	}
	u, err := url.Parse(clean)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if strings.HasSuffix(u.Host, ".gov.cn") && publicNewsPath.MatchString(u.Path) && articleID.MatchString(u.Path) {
		return true
	}
	if !newsPath.MatchString(u.Path) {
		return false
	}
	switch u.Host {
	case "dzb.xfrb.com.cn", "www.chinapost.com.cn", "cped.chinapost.com.cn", "www.chinapostnews.com.cn", "news.sina.com.cn", "collection.sina.com.cn", "finance.sina.com.cn", "blog.sina.com.cn", "news.qq.com", "new.qq.com", "www.sohu.com", "m.sohu.com", "history.sohu.com", "news.sohu.com", "www.thepaper.cn", "www.163.com", "www.fanshouji.com", "www.toutiao.com":
		return true
	}
	return strings.HasSuffix(u.Host, ".chinapost.com.cn") && strings.Count(u.Host, ".") == 3 && strings.Contains(u.Path, "/report/")
}

var articleSlots = make(chan struct{}, 5)
var articleClient = &http.Client{
	Timeout:       2600 * time.Millisecond,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10, TLSHandshakeTimeout: 1400 * time.Millisecond,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil || port != "443" {
				return nil, net.InvalidAddrError("仅使用公开文章的 HTTPS 地址")
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
					continue
				}
				b := ip.As4()
				if b[0] == 0 || b[0] >= 224 || b[0] == 100 && b[1] >= 64 && b[1] < 128 || b[0] == 192 && b[1] == 0 || b[0] == 198 && (b[1] == 18 || b[1] == 19 || b[1] == 51) || b[0] == 203 && b[1] == 0 {
					continue
				}
				return (&net.Dialer{Timeout: 1200 * time.Millisecond}).DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), port))
			}
			return nil, net.InvalidAddrError("不支持该文章地址")
		},
	},
}

func articleParagraphs(raw []byte, content string) string {
	rd, err := charset.NewReader(bytes.NewReader(raw), content)
	if err != nil {
		return ""
	}
	z := html.NewTokenizer(rd)
	var text, part strings.Builder
	var title string
	skip := ""
	flush := func() {
		value := strings.Join(strings.Fields(part.String()), "")
		part.Reset()
		if value == "" || len(value) > 3600 || !agentText(value, 1200) {
			return
		}
		if !agentHas(value, "邮", "戳", "盖", "期限", "有效", "至", "截止", "年月", "枚", "日启用") {
			return
		}
		text.WriteString(value)
		text.WriteByte('\n')
	}
	for text.Len() < 32000 {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t == html.StartTagToken || t == html.EndTagToken || t == html.SelfClosingTagToken {
			n, _ := z.TagName()
			tag := string(n)
			if skip != "" {
				if t == html.EndTagToken && tag == skip {
					skip = ""
				}
				continue
			}
			switch tag {
			case "title":
				if t == html.StartTagToken && z.Next() == html.TextToken {
					title = strings.Join(strings.Fields(string(z.Text())), " ")
				}
			case "script", "style", "noscript", "svg", "iframe", "form", "nav", "footer", "template":
				if t == html.StartTagToken {
					skip = tag
				}
			case "p", "br", "li", "tr", "div", "section", "article", "h1", "h2", "h3":
				flush()
			}
		} else if t == html.TextToken && skip == "" && part.Len() <= 3600 {
			part.Write(z.Text())
		}
	}
	flush()
	if title != "" && agentText(title, 240) && !agentPrivateRE.MatchString(title) && !strings.ContainsAny(title, "<>") {
		return title + "\n" + text.String()
	}
	return "\n" + text.String()
}

func readArticle(ctx context.Context, client *http.Client, src guideSource) string {
	if !readableArticle(src) {
		return ""
	}
	return downloadPostalArticle(ctx, client, src)
}
func downloadPostalArticle(ctx context.Context, client *http.Client, src guideSource) string {
	select {
	case articleSlots <- struct{}{}:
		defer func() { <-articleSlots }()
	default:
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "text/html")
	req.Header.Set("User-Agent", "PostmarkLedger/2.0 (public postal notice checker)")
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	const max = 1024 * 1024
	if res.StatusCode != 200 || media != "text/html" || res.ContentLength > max {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if err != nil || len(raw) > max {
		return ""
	}
	content := res.Header.Get("Content-Type")
	if utf8.Valid(raw) {
		content = "text/html; charset=utf-8"
	}
	return articleParagraphs(raw, content)
}

func loadGuideArticles(ctx context.Context, data *guideNative, query string, client *http.Client) {
	terms := strings.Fields(query)
	if len(terms) < 2 {
		return
	}
	var ranked []guideSource
	missing := map[int]bool{}
	for i := range data.Output.SearchInfo.Results {
		raw := &data.Output.SearchInfo.Results[i]
		candidate := raw.URL
		if strings.HasPrefix(candidate, "http://") {
			candidate = strings.Replace(candidate, "http://", "https://", 1)
		}
		// 部分结果是报道 URL 附加的文本导出后缀。只在可读取的固定文章路径上恢复并核对页面标题。
		if strings.HasSuffix(candidate, ".shtml.md") {
			candidate = strings.TrimSuffix(candidate, ".md")
		}
		if link, ok := canonicalSource(candidate); ok >= 2 && readableArticle(guideSource{URL: link}) {
			raw.URL = link
		}
		if strings.TrimSpace(raw.Title) == "" && readableArticle(*raw) {
			missing[raw.Index] = true
			raw.Title = "邮戳原文标题待核对"
		}
	}
	for _, s := range sourceIndex(*data) {
		if !readableArticle(s) || !agentHas(s.Title, "邮", "戳", "原地", "集章", "印记") {
			continue
		}
		ranked = append(ranked, s)
	}
	score := func(s guideSource) int {
		n := 0
		if strings.Contains(s.Title, terms[0]) {
			n += 5
		}
		if stem := officeSuffix.ReplaceAllString(terms[1], ""); stem != "" && strings.Contains(s.Title, stem) {
			n += 8
		}
		if agentHas(s.Title, "日戳", "风景戳", "戳记", "邮戳", "启用") {
			n += 5
		}
		if strings.Contains(s.URL, ".chinapost.com.cn/") {
			n += 5
		}
		if missing[s.Index] {
			n += 12
		}
		return n
	}
	slices.SortFunc(ranked, func(a, b guideSource) int {
		if d := score(b) - score(a); d != 0 {
			return d
		}
		return a.Index - b.Index
	})
	out := map[int]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	seen := map[string]bool{}
	for _, s := range ranked {
		if seen[s.URL] {
			continue
		}
		if len(seen) >= 3 {
			break
		}
		seen[s.URL] = true
		wg.Add(1)
		go func() {
			defer wg.Done()
			if value := readArticle(ctx, client, s); value != "" {
				mu.Lock()
				out[s.Index] = value
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	for i := range data.Output.SearchInfo.Results {
		raw := &data.Output.SearchInfo.Results[i]
		if missing[raw.Index] && raw.Title == "邮戳原文标题待核对" {
			title, _, _ := strings.Cut(out[raw.Index], "\n")
			raw.Title = title
		}
	}
	for id, t := range out {
		_, body, ok := strings.Cut(t, "\n")
		if ok {
			out[id] = body
		}
	}
	data.articles = out
}
