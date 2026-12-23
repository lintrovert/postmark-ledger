package main

import (
	"encoding/json"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// 这里仅重建百炼返回的文章规范地址。原文核对另有更小的域名和路径允许列表。
var (
	domainName     = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,20}$`)
	articlePath    = regexp.MustCompile(`^/[a-zA-Z0-9_./~-]+$`)
	articleEnd     = regexp.MustCompile(`(?i)\.(?:s?html?|php|aspx|jsp|pdf)$`)
	articleID      = regexp.MustCompile(`(?i)(?:\d{5,}|/(?:20\d{2})[-_/]?\d{2}/|[a-f0-9]{16,})`)
	weakPath       = regexp.MustCompile(`(?i)(?:^|/)(?:redirect|goto|jump|link|out|login|signin|share|search|search_result|profile|user|download|oauth|auth)(?:[/.]|$)`)
	numbered       = regexp.MustCompile(`^[0-9]{3,32}$`)
	xhsPermalink   = regexp.MustCompile(`^/(?:explore|discovery/item|user/profile/[0-9a-fA-F]{24})/([0-9a-fA-F]{24})/?$`)
	wechatLink     = regexp.MustCompile(`^/s/[-_a-zA-Z0-9]{10,60}$`)
	wechatID       = regexp.MustCompile(`^[0-9a-zA-Z_=-]{6,64}$`)
	shortPermalink = regexp.MustCompile(`(?i)^/(?:a/\d+_\d+|dy/article/[a-z0-9]+\.html|p/\d+|note/\d+|group/topic/\d+|question/\d+/answer/\d+|article/[0-9a-z_-]{6,}|[0-9]+/[a-z0-9]{7,}|ttarticle/p/show|[a-z0-9]{7,32})/?$`)
	socialSlug     = regexp.MustCompile(`^/[a-z0-9-]{8,160}/?$`)
	sourceTypeWord = regexp.MustCompile(`风景日?戳|景戳|文化日?戳|普通日?戳|邮政日戳|邮戳|盖戳|集邮|邮局|邮政支局|函寄|戳记|图案日戳`)
)

func isPlatform(host string, roots ...string) bool {
	for _, base := range roots {
		if host == base || strings.HasSuffix(host, "."+base) {
			return true
		}
	}
	return false
}

var videoArticle = regexp.MustCompile(`^/(?:video/(?:BV[A-Za-z0-9]{10,18}|av[0-9]{3,18})|read/cv[0-9]{4,16})/?\z`)
var phoenixArticle = regexp.MustCompile(`^/c/[a-zA-Z0-9]{8,20}$`)
var shortArticleID = regexp.MustCompile(`^[a-fA-F0-9]{8,24}\z`)

func canonicalSource(raw string) (string, int) {
	if len(raw) > 2048 || strings.ContainsAny(raw, "\\\r\n\t") {
		return "", 0
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Port() != "" || u.Opaque != "" || len(u.Path) > 600 {
		return "", 0
	}
	host := strings.ToLower(u.Host)
	if len(host) > 253 || !domainName.MatchString(host) || net.ParseIP(host) != nil || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "//") || u.RawPath != "" || !articlePath.MatchString(u.Path) {
		return "", 0
	}
	p := u.Path
	q := u.Query()
	base := "https://" + host
	if host == "xiaohongshu.com" || host == "www.xiaohongshu.com" {
		if m := xhsPermalink.FindStringSubmatch(p); m != nil {
			return "https://www.xiaohongshu.com/explore/" + m[1], 3
		}
		return "", 0
	}
	if strings.Contains(host, "xiaohongshu.com.") || strings.Contains(host, "chinapost.com.cn.") || strings.Contains(host, "gov.cn.") {
		return "", 0
	}
	if weakPath.MatchString(p) {
		return "", 0
	}
	for k := range q {
		switch strings.ToLower(k) {
		case "url", "redirect", "next", "target", "redirect_uri", "dest", "goto", "return_url":
			return "", 0
		}
	}
	switch {
	case host == "mp.weixin.qq.com":
		if wechatLink.MatchString(p) {
			return base + p, 3
		}
		if p == "/s" && wechatID.MatchString(q.Get("__biz")) && numbered.MatchString(q.Get("mid")) && len(q.Get("idx")) == 1 && strings.Contains("123456789", q.Get("idx")) && wechatID.MatchString(q.Get("sn")) {
			cleaned := url.Values{}
			for _, key := range []string{"__biz", "mid", "idx", "sn"} {
				cleaned.Set(key, q.Get(key))
			}
			return base + p + "?" + cleaned.Encode(), 3
		}
	case host == "baijiahao.baidu.com":
		if p == "/s" && numbered.MatchString(q.Get("id")) {
			return base + p + "?id=" + q.Get("id"), 2
		}
	case host == "post.smzdm.com":
		if guideSMZDMRE.MatchString(p) {
			return base + p, 2
		}
	case host == "www.fanshouji.com" || host == "fanshouji.com":
		if socialSlug.MatchString(p) {
			return base + p, 2
		}
	case host == "www.chashudi.com":
		if strings.HasPrefix(p, "/youju/") && strings.HasSuffix(p, ".html") {
			return base + p, 1
		}
	case host == "www.yanghuaxing.com":
		if strings.HasPrefix(p, "/blog/") && articleEnd.MatchString(p) {
			return base + p, 2
		}
	case host == "www.bilibili.com" || host == "m.bilibili.com":
		if videoArticle.MatchString(p) {
			return base + p, 2
		}
	case host == "wenku.baidu.com":
		if strings.HasPrefix(p, "/view/") && articleEnd.MatchString(p) {
			return base + p, 2
		}
	case host == "www.jianshu.com":
		if strings.HasPrefix(p, "/p/") && shortArticleID.MatchString(strings.TrimPrefix(p, "/p/")) {
			return base + p, 2
		}
	case isPlatform(host, "ifeng.com"):
		if phoenixArticle.MatchString(p) {
			return base + p, 3
		}
	case host == "www.toutiao.com" && strings.HasPrefix(p, "/article/") && numbered.MatchString(strings.TrimSuffix(strings.TrimPrefix(p, "/article/"), "/")):
		return base + p, 2
	case host == "news.qq.com" || host == "new.qq.com":
		if strings.HasPrefix(p, "/rain/a/") && articleID.MatchString(p) {
			return base + p, 4
		}
	case host == "www.thepaper.cn" || host == "m.thepaper.cn":
		if strings.HasPrefix(p, "/newsDetail_forward_") && numbered.MatchString(strings.TrimPrefix(p, "/newsDetail_forward_")) {
			return base + p, 4
		}
	case isPlatform(host, "chinapost.com.cn", "chinapost.cn", "gov.cn"):
		if articleEnd.MatchString(p) || articleID.MatchString(p) {
			return base + p, 5
		}
	case isPlatform(host, "people.com.cn", "xinhuanet.com", "news.cn", "chinanews.com", "chinanews.com.cn", "cctv.com", "cnr.cn", "china.com.cn", "gmw.cn", "cnii.com.cn", "youth.cn", "edu.cn"):
		if articleEnd.MatchString(p) || articleID.MatchString(p) {
			return base + p, 4
		}
	case isPlatform(host, "sohu.com", "163.com", "sina.com.cn", "sina.cn", "douban.com", "zhihu.com", "meipian.cn", "weibo.com", "tieba.baidu.com", "bilibili.com", "toutiao.com", "ctrip.com", "mafengwo.cn"):
		if (articleID.MatchString(p) && articleEnd.MatchString(p)) || shortPermalink.MatchString(p) {
			return base + p, 2
		}
	case strings.HasSuffix(host, ".cn") && !isPlatform(host, "weixin.qq.com", "baidu.cn"):
		// 各地报刊与广电的规范永久链接。对无明确机构归属的站点仅保留相关度足够的资料。
		if articleID.MatchString(p) && articleEnd.MatchString(p) {
			return base + p, 2
		}
	}
	return "", 0
}
func guideValidateSource(src guideSource) (guideSource, bool) {
	src.Title = strings.Join(strings.Fields(src.Title), " ")
	if src.Index < 1 || src.Index > 1000 || src.Title == "" || !agentText(src.Title, 240) || strings.ContainsAny(src.Title, "<>") || agentPrivateRE.MatchString(src.Title) {
		return guideSource{}, false
	}
	link, grade := canonicalSource(src.URL)
	if grade == 0 {
		return guideSource{}, false
	}
	src.URL = link
	return src, true
}
func cleanTarget(s string) string {
	return strings.NewReplacer(" ", "", "“", "", "”", "", "「", "", "」", "", "《", "", "》", "", "‘", "", "’", "", "·", "", "的", "").Replace(s)
}
func hasSubject(s string, plan guidePlan) bool {
	t := cleanTarget(guideLandmark(plan.Keyword))
	if t == "" {
		return false
	}
	a := cleanTarget(s)
	if strings.Contains(a, t) {
		return true
	}
	parts := strings.Fields(guideLandmark(plan.Keyword))
	if len(parts) > 1 {
		final := parts[len(parts)-1]
		if len([]rune(final)) >= 2 && strings.Contains(a, final) {
			return true
		}
	}
	core := officeSuffix.ReplaceAllString(t, "")
	return core != t && len([]rune(core)) >= 2 && strings.Contains(a, core)
}
func sourceRank(s guideSource, p guidePlan) int {
	_, trust := canonicalSource(s.URL)
	if trust == 0 {
		return 0
	}
	title := cleanTarget(s.Title)
	topic := hasSubject(title, p)
	region := directoryAreaSuffixRE.ReplaceAllString(p.Region, "")
	local := region != "" && strings.Contains(title, region)
	post := sourceTypeWord.MatchString(title)
	if !topic && !(local && post) {
		return 0
	}
	if topic {
		trust += 4
	}
	if post {
		trust += 2
	}
	if local {
		trust++
	}
	return trust
}
func sortedSources(sources []guideSource, p guidePlan) {
	sort.SliceStable(sources, func(i, j int) bool { return sourceRank(sources[i], p) > sourceRank(sources[j], p) })
}

// 索引只属于本次响应。两个不同链接占用同一编号时，两个链接都不参与匹配。
func addressListing(src guideSource) bool {
	u, err := url.Parse(src.URL)
	if err != nil {
		return true
	}
	if isPlatform(strings.ToLower(u.Hostname()), "ip.cn", "chashudi.com", "qcc.com", "tianyancha.com", "kuaidi.com", "bendibao.com", "map.baidu.com", "amap.com", "dianping.com", "aiqicha.baidu.com") {
		return true
	}
	return agentHas(src.Title, "邮编、地址", "邮政编码查询", "邮编查询", "地址及联系电话", "网点电话", "快递查询", "企业信息", "营业网点查询")
}

func sourceIndex(data guideNative) map[int]guideSource {
	index := map[int]guideSource{}
	duplicates := map[int]bool{}
	seenRaw := map[int]string{}
	for i, raw := range data.Output.SearchInfo.Results {
		if i >= 40 {
			break
		}
		if old, known := seenRaw[raw.Index]; known && old != raw.URL {
			if a, _ := canonicalSource(old); a == "" {
				duplicates[raw.Index] = true
			} else if b, _ := canonicalSource(raw.URL); a != b {
				duplicates[raw.Index] = true
			}
		}
		seenRaw[raw.Index] = raw.URL
		src, ok := guideValidateSource(raw)
		if !ok || addressListing(src) {
			continue
		}
		if seen, found := index[src.Index]; found && seen.URL != src.URL {
			duplicates[src.Index] = true
		}
		index[src.Index] = src
	}
	for id := range duplicates {
		delete(index, id)
	}
	return index
}

// 部分提供方会以十进制字符串返回来源编号。
func (s *guideSource) UnmarshalJSON(value []byte) error {
	var row struct {
		Index json.RawMessage `json:"index"`
		Title string          `json:"title"`
		URL   string          `json:"url"`
	}
	if json.Unmarshal(value, &row) != nil {
		return nil
	}
	id, _ := strconv.Atoi(strings.Trim(string(row.Index), "\""))
	*s = guideSource{id, row.Title, row.URL}
	return nil
}

// 聚合页、短链接只可提供候选名称。页面不接收链接、查询串、地址或正文。
func indirectRef(native guideNative, id int, p guidePlan, ref guideClaim) (guideSource, bool) {
	var out guideSource
	for _, s := range native.Output.SearchInfo.Results {
		if s.Index != id {
			continue
		}
		if out.Index != 0 || len(s.URL) > 2048 || !agentText(s.Title, 220) || s.Title == "" || agentPrivateRE.MatchString(s.Title) || strings.ContainsAny(s.Title, "<>") {
			return guideSource{}, false
		}
		u, err := url.Parse(s.URL)
		if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil || strings.Contains(u.Path, "..") {
			return guideSource{}, false
		}
		host := strings.ToLower(u.Host)
		switch host {
		case "mbd.baidu.com", "baijiahao.baidu.com", "m.baidu.com", "mp.weixin.qq.com", "m.weibo.cn", "weibo.com", "www.xiaohongshu.com", "www.bilibili.com", "m.bilibili.com", "wenku.baidu.com", "www.meipian.cn":
		default:
			return guideSource{}, false
		}
		if invalidAssociation.MatchString(s.Title) || !categoryConsistent(s.Title, p.StampKind) || !categoryConsistent(ref.Evidence, p.StampKind) {
			return guideSource{}, false
		}
		if !hasSubject(s.Title, p) && !(hasSubject(ref.Evidence, p) && sourceTypeWord.MatchString(s.Title) && strings.Contains(s.Title, strings.TrimSuffix(p.Region, "市"))) {
			return guideSource{}, false
		}
		if !sourceTypeWord.MatchString(s.Title) && !agentHas(ref.Evidence, "加盖", "盖戳", "启用", "日戳", "风景戳", "保管") {
			return guideSource{}, false
		}
		out = guideSource{Index: id, Title: s.Title}
	}
	return out, out.Index != 0
}
