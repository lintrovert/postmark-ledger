package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

var officeSuffix = regexp.MustCompile(`(?:主题邮局|邮政营业所|邮政营业厅|邮政代办所|邮政支局|邮电支局|邮政所|邮电所|邮政局|邮电局|邮局|营业所|营业厅|支局|邮所)$`)
var nameParen = regexp.MustCompile(`^([^（）()]+)[（(]([^（）()]+)[）)]$`)
var officeText = regexp.MustCompile(`^[\p{Han}A-Za-z0-9·\-（）() ]{2,82}$`)

func compactOffice(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '·' {
			return -1
		}
		return unicode.ToLower(r)
	}, value)
}
func officeBase(value string) string {
	value = compactOffice(value)
	for _, prefix := range []string{"中国邮政集团有限公司", "中国邮政集团公司", "中国邮政", "邮政集团有限公司"} {
		if strings.HasPrefix(value, prefix) {
			value = strings.TrimPrefix(value, prefix)
			break
		}
	}
	return strings.Trim(value, " （）()")
}

// 地域别名只能来自本条名录的行政区。不能因为地址里有同名街道就跨市匹配。
func areaNames(region string) []string {
	parts := directoryAreaParts(region)
	values := []string{region}
	for start := range parts {
		chain := []string{""}
		for _, part := range parts[start:] {
			short := directoryAreaSuffixRE.ReplaceAllString(part, "")
			next := []string{}
			for _, prefix := range chain {
				next = append(next, prefix+part)
				if len([]rune(short)) >= 2 && short != part {
					next = append(next, prefix+short)
				}
			}
			values = append(values, next...)
			chain = next
		}
	}
	return agentUnique(values)
}
func areaAgrees(record, region string) bool {
	if region == "" {
		return true
	}
	values := areaNames(record)
	for _, term := range stampTerms(region) {
		if !slices.Contains(values, term) {
			return false
		}
	}
	return true
}
func officePieces(name string) []string {
	name = strings.TrimSpace(name)
	if m := nameParen.FindStringSubmatch(name); m != nil {
		outer, inner := officeBase(m[1]), officeBase(m[2])
		if officeSuffix.MatchString(inner) {
			if outer == "" || outer == "邮局" {
				return []string{inner}
			}
			return agentUnique([]string{outer, inner})
		}
		if inner == "支" || inner == "邮政" || inner == "所" {
			return []string{outer}
		}
		// 店名、分店和营业地点等限定词有区分作用。
		return []string{compactOffice(name)}
	}
	return []string{officeBase(name)}
}
func officeForms(name, region string) []string {
	forms := []string{name}
	for _, v := range areaNames(region) {
		next := strings.TrimPrefix(name, v)
		if next == name {
			continue
		}
		next = strings.TrimPrefix(next, "分公司")
		next = officeBase(next)
		if len([]rune(officeSuffix.ReplaceAllString(next, ""))) >= 2 {
			forms = append(forms, next)
		}
	}
	return agentUnique(forms)
}
func officeKind(s string) string {
	switch s {
	case "支局", "邮政支局", "邮电支局":
		return "支"
	case "邮所", "邮政所", "邮电所":
		return "所"
	case "邮政局", "邮电局":
		return "局"
	case "营业所", "邮政营业所":
		return "营业所"
	case "营业厅", "邮政营业厅":
		return "营业厅"
	}
	return s
}
func officeStrength(q, entry string) int {
	if q == "" || entry == "" || officeSuffix.ReplaceAllString(q, "") == "" {
		return 0
	}
	if q == entry {
		return 3
	}
	a, b := officeSuffix.FindString(q), officeSuffix.FindString(entry)
	qa, qb := strings.TrimSuffix(q, a), strings.TrimSuffix(entry, b)
	if qa != qb || len([]rune(qa)) < 2 {
		return 0
	}
	if officeKind(a) == officeKind(b) {
		return 2
	}
	// 简称只允许完整主名相等，保留“路”“广场”“基地”和分店限定。
	if a == "" || a == "邮局" || b == "邮局" || b == "" {
		if a == "主题邮局" || b == "主题邮局" || a == "邮政代办所" || b == "邮政代办所" {
			return 0
		}
		return 1
	}
	return 0
}

type catalogHit struct {
	score        int
	office       stampOffice
	ambiguous    bool
	alternatives []stampOffice
}

func (h *catalogHit) accept(row stampOffice, score int) {
	if score <= 0 {
		return
	}
	if score > h.score {
		*h = catalogHit{score: score, office: row}
		return
	}
	if score == h.score && (row.Region != h.office.Region || row.Address != h.office.Address || row.Name != h.office.Name || row.Postal != h.office.Postal) {
		h.ambiguous = true
		if len(h.alternatives) < 12 && !slices.ContainsFunc(h.alternatives, func(a stampOffice) bool {
			return a.Name == row.Name && a.Address == row.Address && a.Region == row.Region && a.Postal == row.Postal
		}) {
			h.alternatives = append(h.alternatives, row)
		}
	}
}

// 名录导入时可能已在完整地址前拼接行政区。仅当两个以上相邻区划逐项重复时去掉第二段。
// 后面的区县仍须保留行政后缀，避免把与地名相同的道路、街道误删。
func catalogAddress(region, address string) string {
	if region == "" || !strings.HasPrefix(address, region) {
		return address
	}
	parts := directoryAreaParts(region)
	if len(parts) < 2 {
		return address
	}
	rest := strings.TrimSpace(strings.TrimPrefix(address, region))
	for start := 0; start < len(parts)-1; start++ {
		prefixes := []string{parts[start], directoryAreaSuffixRE.ReplaceAllString(parts[start], "")}
		// 自治区简称仅可连同完整的市、区县前缀一起去重。
		if strings.HasSuffix(parts[start], "自治区") && len([]rune(parts[start])) > 5 {
			prefixes = append(prefixes, string([]rune(parts[start])[:2]))
		}
		for _, first := range prefixes {
			if first == "" {
				continue
			}
			prefix := first + strings.Join(parts[start+1:], "")
			if strings.HasPrefix(rest, prefix) {
				street := strings.TrimSpace(strings.TrimPrefix(rest, prefix))
				if street != "" && !directoryRoadRE.MatchString(street) {
					return region + street
				}
			}
		}
	}
	return address
}

// 在同一行政区域内批量比对，固定查询一次。不会把前十条结果当作完整名录。
func catalogResolve(c *RequestContext, region string, names []string) map[string][]stampOffice {
	return catalogMatches(c, region, names, false)
}

func catalogMatches(c *RequestContext, region string, names []string, includeTies bool) map[string][]stampOffice {
	result := map[string][]stampOffice{}
	parts := map[string][]string{}
	for _, name := range agentUnique(names) {
		if !officeText.MatchString(name) || !agentText(name, 82) {
			continue
		}
		parts[name] = officePieces(name)
	}
	if len(parts) == 0 {
		return result
	}
	db, closeDB, err := directoryAvailable(c, false)
	if err != nil {
		if agentIsDemo(c) {
			return result
		}
		path, _ := directoryPath()
		if path == "" {
			return result
		}
		db, err = stampOpenSQLite(path, false)
		if err != nil {
			return result
		}
		closeDB = func() { db.Close() }
	}
	defer closeDB()
	ctx, cancel := context.WithTimeout(c.Context(), 3*time.Second)
	defer cancel()
	var version int
	if db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version) != nil {
		return result
	}
	table, edited := "catalog", "edited"
	if version == 0 {
		table, edited = "offices", "0"
	}
	query := "SELECT region,name,address,postal_code," + edited + " FROM " + table + " WHERE 1=1"
	var args []any
	if region != "" {
		for _, term := range stampTerms(region) {
			q := term
			if fragments := directoryAreaParts(term); len(fragments) > 0 {
				q = fragments[len(fragments)-1]
			}
			q = directoryAreaSuffixRE.ReplaceAllString(q, "")
			// 简写可能跳过省、市后缀。SQL 仅做预筛，完整区划归属在下方核对。
			if chars := []rune(q); len(chars) > 2 {
				q = string(chars[:2])
			}
			if q == "" {
				q = term
			}
			query += " AND instr(region,?)>0"
			args = append(args, q)
		}
	}
	// 无地区时先用局名末两字缩小候选范围，保留同名分支，避免逐行扫描全国名录。
	if region == "" && len(parts) == 1 {
		for _, pieces := range parts {
			if len(pieces) == 1 {
				stem := []rune(officeSuffix.ReplaceAllString(pieces[0], ""))
				if len(stem) >= 2 {
					query += " AND instr(lower(name),?)>0"
					args = append(args, string(stem[len(stem)-2:]))
				}
			}
		}
	}
	query += " ORDER BY region,name,id"
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return result
	}
	defer rows.Close()
	hits := map[string]*catalogHit{}
	for _, list := range parts {
		for _, q := range list {
			hits[q] = &catalogHit{}
		}
	}
	lastRegion := ""
	eligible := false
	for rows.Next() {
		var r stampOffice
		if rows.Scan(&r.Region, &r.Name, &r.Address, &r.Postal, &r.Edited) != nil {
			return map[string][]stampOffice{}
		}
		if lastRegion != r.Region {
			lastRegion = r.Region
			eligible = areaAgrees(r.Region, region)
		}
		if !eligible {
			continue
		}
		r.catalog = agentIsDemo(c) || os.Getenv("POSTMARK_OFFICES_READONLY") != "1"
		r.Detail = r.Region
		r.Source = "站内名录"
		if agentIsDemo(c) {
			r.Source = "演示名录"
		}
		if r.Edited {
			r.Source = "本站修订"
		}
		entries := officePieces(r.Name)
		for q, hit := range hits {
			for _, v := range entries {
				if region == "" && !strings.Contains(q, officeSuffix.ReplaceAllString(v, "")) && !strings.Contains(v, officeSuffix.ReplaceAllString(q, "")) {
					continue
				}
				for _, form := range officeForms(q, r.Region) {
					for _, e := range officeForms(v, r.Region) {
						score := officeStrength(form, e)
						if q == v && score > 0 {
							score = 4
						}
						hit.accept(r, score)
					}
				}
			}
		}
	}
	if rows.Err() != nil {
		return map[string][]stampOffice{}
	}
	for name, qs := range parts {
		var found stampOffice
		conflict := false
		for _, q := range qs {
			h := hits[q]
			if h.ambiguous {
				if includeTies && len(qs) == 1 {
					for _, r := range append([]stampOffice{h.office}, h.alternatives...) {
						if r.Address != "" {
							r.Address = catalogAddress(r.Region, r.Address)
							result[name] = append(result[name], r)
						}
					}
				}
				conflict = true
				break
			}
			if h.score == 0 {
				continue
			}
			if found.Name != "" && (h.office.Name != found.Name || h.office.Address != found.Address) {
				conflict = true
				break
			}
			found = h.office
		}
		if !conflict && found.Name != "" && found.Address != "" {
			found.Address = catalogAddress(found.Region, found.Address)
			result[name] = []stampOffice{found}
		}
	}
	return result
}
func stampCatalogMatch(c *RequestContext, region, office string) (stampOffice, bool) {
	rows := catalogResolve(c, region, []string{office})[office]
	if len(rows) != 1 {
		return stampOffice{}, false
	}
	return rows[0], true
}

// 未初始化 SQLite 时也可从随包名录识别行政区，不使用预设城市清单。
var seedAreas = sync.OnceValue(func() map[string]bool {
	labels := map[string]bool{}
	_, seed := directoryPath()
	for _, path := range []string{seed, filepath.Join("..", "database", "postal-offices.ndjson.gz"), filepath.Join("..", "..", "database", "postal-offices.ndjson.gz")} {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		defer file.Close()
		zr, err := gzip.NewReader(file)
		if err != nil {
			continue
		}
		defer zr.Close()
		scanner := bufio.NewScanner(io.LimitReader(zr, 24<<20))
		for scanner.Scan() {
			var rec []string
			if json.Unmarshal(scanner.Bytes(), &rec) != nil || len(rec) != 6 {
				break
			}
			for _, v := range rec[1:3] {
				if strings.HasSuffix(v, "区") {
					continue
				}
				labels[v] = true
				if strings.HasSuffix(v, "市") {
					labels[strings.TrimSuffix(v, "市")] = true
				}
			}
		}
		break
	}
	return labels
})

type areaCache struct {
	sync.Mutex
	expires time.Time
	labels  map[string]bool
}

func regionPrefix(c *RequestContext, text string) (string, string) {
	if c == nil || c.Server == nil {
		return "", ""
	}
	v, _ := c.Server.State.LoadOrStore("guide.admin.labels", &areaCache{})
	cache := v.(*areaCache)
	cache.Lock()
	defer cache.Unlock()
	if time.Now().After(cache.expires) {
		var areas []*directoryArea
		if db, closeDB, err := directoryAvailable(c, false); err == nil {
			areas, _ = directoryAreas(c.Context(), db)
			closeDB()
		}
		cache.labels = map[string]bool{}
		if agentIsDemo(c) || len(areas) == 0 {
			for k := range seedAreas() {
				cache.labels[k] = true
			}
		}
		var visit func([]*directoryArea)
		visit = func(a []*directoryArea) {
			for _, p := range a {
				if !strings.HasSuffix(p.Label, "区") || strings.HasSuffix(p.Label, "自治区") {
					cache.labels[p.Label] = true
				}
				if strings.HasSuffix(p.Label, "市") {
					short := directoryAreaSuffixRE.ReplaceAllString(p.Label, "")
					if len([]rune(short)) >= 2 {
						cache.labels[short] = true
					}
				}
				visit(p.Children)
			}
		}
		visit(areas)
		cache.expires = time.Now().Add(30 * time.Minute)
	}
	letters := []rune(text)
	for i := 0; i < len(letters); i++ {
		for j := min(i+12, len(letters)); j >= i+2; j-- {
			if word := string(letters[i:j]); cache.labels[word] {
				rest := string(letters[j:])
				if directoryRoadRE.MatchString(rest) || strings.HasPrefix(rest, "县") || strings.HasPrefix(rest, "旗") {
					continue
				}
				if strings.HasSuffix(word, "省") {
					continue
				}
				return word, rest
			}
		}
	}
	return "", ""
}
