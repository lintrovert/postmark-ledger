package main

import (
	"database/sql"
	"regexp"
	"strings"
)

func init() {
	registerModule(func(s *Server) { s.Handle("POST /api/stamp-book/batch", saveGuideBatch, "cards", "manage_records") })
}

var importPart = regexp.MustCompile(`[\n；;。！？]+`)
var listedMarks = regexp.MustCompile(`(风景日?戳|文化日?戳|普通日?戳)[：:]([^，。；;\n]{1,200})`)
var cutNumber = regexp.MustCompile(`^[0-9]+[.、)） ]+`)

func splitGuideEntries(c *RequestContext, body string, first bookEntry) []bookEntry {
	out := []bookEntry{}
	seen := map[string]bool{}
	region, office := first.Region, first.Office
	different := len(agentUnique(publicOffice.FindAllString(body, -1))) > 1
	if different {
		office = ""
	}
	for _, part := range importPart.Split(body, -1) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if g := guideRegionHint.FindStringSubmatch(part); g != nil && g[1] != region {
			region = g[1]
			office = ""
		}
		names := agentUnique(publicOffice.FindAllString(part, 4))
		if len(names) == 1 {
			office = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(names[0], "位于"), "在"), region)
			if region != "" && office != "" {
				if o, unique := stampCatalogMatch(c, region, office); unique {
					office = o.Name
				}
			}
		} else if len(names) > 1 {
			office = ""
		}
		options := quotedMarks(part)
		for _, group := range listedMarks.FindAllStringSubmatch(part, 6) {
			for _, name := range strings.Split(group[2], "、") {
				name = strings.Trim(cutNumber.ReplaceAllString(name, ""), "“”《》 「」")
				if name != "" && !agentHas(name, "日戳", "活动", "地址", "启用", "截止", "有效", "营业") && agentText(name, 28) {
					options = append(options, stampOption{Name: name, Kind: markKind(group[1])})
				}
			}
		}
		for _, m := range options {
			if len(out) >= 40 {
				return out
			}
			if m.Name == "" || agentPrivateRE.MatchString(m.Name) || !agentText(m.Name, 100) {
				continue
			}
			b := bookEntry{Type: "note", Source: first.Source, Region: region, Office: office, Stamp: m.Name, Kind: m.Kind, State: "wanted", Remind: 7}
			if p, ok := scopedPeriod(part, m.Kind, m.Name); ok {
				b.From = p.From
				b.Until = p.Until
			}
			if len(options) > 1 && len(mailDate.FindAllString(part, 3)) > 1 && !agentHas(part, "统一", "均为", "共同", "使用期为") {
				b.From = ""
				b.Until = ""
			}
			if len(options) == 1 && len(quotedMarks(body)) == 1 {
				b.From = first.From
				b.Until = first.Until
			}
			if !seen[b.key()] {
				out = append(out, b)
				seen[b.key()] = true
			}
		}
	}
	if len(out) == 0 {
		return []bookEntry{first}
	}
	return out
}
func saveGuideBatch(c *RequestContext) error {
	var in struct {
		Entries []bookEntry `json:"entries"`
		Confirm bool        `json:"confirmed"`
	}
	if c.User.Demo {
		return apiError(403, "只读账号不可导入。")
	}
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	if !in.Confirm || len(in.Entries) < 1 || len(in.Entries) > 40 {
		return apiError(422, "请确认 1 至 40 条待存记录。")
	}
	if err := c.Server.ensureJournal(c.Context()); err != nil {
		return err
	}
	for i := range in.Entries {
		b := &in.Entries[i]
		if b.Type != "note" && b.Type != "wish" {
			return apiError(422, "仅能批量导入线索或收藏。")
		}
		if err := b.validate(); err != nil {
			return err
		}
	}
	saved := 0
	err := c.write(func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(c.Context(), "SELECT COUNT(*) FROM postmark_journal WHERE owner=? AND install_version=? AND kind='book'", c.User.ID, c.User.install).Scan(&count); err != nil {
			return err
		}
		for _, b := range in.Entries {
			var other bookEntry
			rev, err := c.journalGet(tx, "book", b.key(), &other)
			if err != nil {
				return err
			}
			if rev != 0 {
				continue
			}
			if count+saved >= 2000 {
				return apiError(422, "已达到个人收藏上限。")
			}
			if err = c.journalPut(tx, "book", b.key(), 0, b); err != nil {
				return err
			}
			saved++
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"saved": saved, "skipped": len(in.Entries) - saved})
}
