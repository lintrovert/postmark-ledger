package main

import (
	"net/url"
	"regexp"
	"strings"
	"time"
)

// 短分享链接只作出处。只有明确选择读取公开文章才联网，请求目标按固定站点及路径复核。
var shortNote = regexp.MustCompile(`^/(?:[A-Za-z]/)?[A-Za-z0-9_-]{5,64}/?$`)
var shareLink = regexp.MustCompile(`https?://[a-zA-Z0-9_./?&=%#~+-]+`)
var publicOffice = regexp.MustCompile(`[\p{Han}·]{2,32}(?:邮政支局|邮电支局|邮政所|邮政营业所|邮电所|邮局|支局)`)
var guideRegionHint = regexp.MustCompile(`(?:^|[，。 \n])(?:在|位于|来自)?([\p{Han}]{2,8}?(?:市|县|区))`)

func referenceURL(raw string) string {
	if s, n := canonicalSource(raw); n >= 2 {
		return s
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || u.RawPath != "" || len(raw) > 2048 {
		return ""
	}
	if (u.Scheme == "https" || u.Scheme == "http") && (u.Host == "xhslink.com" || u.Host == "www.xhslink.com") && shortNote.MatchString(u.Path) {
		return "https://" + u.Host + u.Path
	}
	return ""
}
func importSource(raw string) (guideSource, bool) {
	link, grade := canonicalSource(raw)
	if link == "" || raw != link {
		return guideSource{}, false
	}
	s := guideSource{Index: 1, Title: "用户选择的邮戳资料", URL: link}
	u, e := url.Parse(link)
	if e != nil || u.RawQuery != "" || u.Fragment != "" {
		return guideSource{}, false
	}
	if u.Host == "www.xiaohongshu.com" && xhsPermalink.MatchString(u.Path) && strings.HasPrefix(u.Path, "/explore/") {
		return s, true
	}
	return s, grade == 5 && readableArticle(s)
}
func ownArticle(c *RequestContext, link string) string {
	if link == "" {
		return ""
	}
	m := guideCache(c)
	m.Lock()
	defer m.Unlock()
	for _, item := range m.entries {
		if !strings.HasPrefix(item.tag, c.User.ID+"\x00"+c.User.install+"\x00") || time.Since(item.at) > 20*time.Minute {
			continue
		}
		for _, s := range item.data.Output.SearchInfo.Results {
			if referenceURL(s.URL) == link && item.data.articles[s.Index] != "" {
				return item.data.articles[s.Index]
			}
		}
	}
	return ""
}
func importGuide(c *RequestContext) error {
	var in struct {
		Text   string `json:"text"`
		Link   string `json:"link"`
		Region string `json:"region"`
		AI     bool   `json:"use_model"`
		Online bool   `json:"read_public"`
	}
	if c.User.Demo {
		return apiError(403, "演示访客不能导入攻略。")
	}
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	in.Text = strings.TrimSpace(in.Text)
	in.Region = strings.TrimSpace(in.Region)
	in.Link = strings.TrimSpace(in.Link)
	if !agentText(in.Text, 4000) || !agentText(in.Region, 52) {
		return apiError(422, "攻略最多填写 4000 字。")
	}
	if in.Link == "" {
		in.Link = shareLink.FindString(in.Text)
	}
	source := referenceURL(in.Link)
	if in.Link != "" && source == "" {
		return apiError(422, "无法核验此链接，请粘贴公开笔记原文链接或仅填写公开文字。")
	}
	body := strings.TrimSpace(shareLink.ReplaceAllString(in.Text, " "))
	if in.AI && body == "" {
		return apiError(422, "请先核对并粘贴可公开的正文，再使用模型提取。")
	}
	if in.Online {
		if in.AI || body != "" {
			return apiError(422, "读取链接和整理文字请分开进行。")
		}
		sourceDoc, ok := importSource(source)
		if !ok {
			return apiError(422, "此链接只能收藏，请使用邮政公告原文或公开笔记的完整链接。")
		}
		if err := agentLimit(c, "read_public", 5); err != nil {
			return err
		}
		if !agentIsDemo(c) {
			body = downloadPostalArticle(c.Context(), articleClient, sourceDoc)
		}
		if !agentHas(body, "风景戳", "邮戳", "日戳", "普通戳", "文化戳", "盖戳") {
			body = ""
		}
		if body == "" {
			return apiError(422, "未取得可用的公开正文。请粘贴攻略摘录，或仅保存出处。")
		}
	} else if body == "" {
		body = ownArticle(c, source)
	}
	if r := []rune(body); len(r) > 4000 {
		body = string(r[:4000])
	}
	if body == "" && source == "" {
		return apiError(422, "请粘贴攻略摘要或公开链接。")
	}
	result := bookEntry{Type: "note", Source: source, State: "wanted", Region: in.Region, Remind: 7}
	if g := guideRegionHint.FindStringSubmatch(body); g != nil && result.Region == "" {
		result.Region = g[1]
	}
	if name := publicOffice.FindString(body); name != "" {
		name = strings.TrimPrefix(strings.TrimPrefix(name, "位于"), "在")
		result.Office = strings.TrimPrefix(name, result.Region)
	}
	var marks []string
	for _, m := range quotedMarks(body) {
		marks = append(marks, m.Name)
		if result.Stamp == "" {
			result.Stamp = m.Name
			result.Kind = m.Kind
		}
	}
	if result.Kind == "" {
		result.Kind = guideCategory(body)
	}
	mode := "local"
	if in.Online {
		mode = "article"
	}
	if in.AI && body != "" {
		if err := agentPrivacy(body, nil); err != nil {
			return err
		}
		if agentHas(body, "门牌", "联系人", "密钥", "私信", "收件地址", "联系我") {
			return apiError(422, "请移除地址、联系方式等非公开信息。")
		}
		cfg, err := agentReadConfig(c)
		if err != nil {
			return err
		}
		if !cfg.Enabled && !cfg.Mock {
			return apiError(422, "未启用理解模型，请使用本地整理。")
		}
		if cfg.Mock {
			mode = "mock"
		} else {
			if err = agentLimit(c, "model", 20); err != nil {
				return err
			}
			parsed, e := agentExtract(c.Context(), cfg, "查戳，仅提取下文已明确写出的地名、戳名与戳种。公开摘录："+body, nil)
			if e != nil {
				return e
			}
			mode = "model"
			if d := parsed.Draft; d != nil {
				if result.Region == "" && strings.Contains(body, d.Region) {
					result.Region = d.Region
				}
				if result.Stamp == "" && strings.Contains(body, d.StampName) {
					result.Stamp = d.StampName
				}
				if result.Kind == "" && hasMarkKind(body, d.StampKind) {
					result.Kind = d.StampKind
				}
			}
		}
	}
	var match *stampOffice
	if result.Office != "" && result.Region != "" {
		if o, unique := stampCatalogMatch(c, result.Region, result.Office); unique {
			match = &o
			result.Office = o.Name
		}
	}
	if len(marks) <= 1 && len(documentKind.FindAllString(body, 3)) <= 1 {
		if p, ok := scopedPeriod(body, result.Kind, result.Stamp); ok {
			result.From = p.From
			result.Until = p.Until
		}
	}
	entries := splitGuideEntries(c, body, result)
	if len(entries) > 0 {
		result = entries[0]
	}
	return c.JSON(200, map[string]any{"entries": entries, "entry": result, "mode": mode, "office": match, "names": agentUnique(marks), "reference_only": body == "", "mail": parseMail(body)})
}
