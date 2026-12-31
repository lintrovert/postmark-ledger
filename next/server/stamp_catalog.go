package main

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type stampOffice struct {
	PeriodReview bool        `json:"period_review,omitempty"`
	Mail         *mailPolicy `json:"mail,omitempty"`
	ValidFrom    string      `json:"valid_from,omitempty"`
	ValidUntil   string      `json:"valid_until,omitempty"`
	LookupID     string      `json:"lookup_id,omitempty"`
	ID           string      `json:"id,omitempty"`
	Revision     int         `json:"revision"`
	Name         string      `json:"institution_name"`
	Address      string      `json:"address"`
	Postal       string      `json:"postal_code"`
	Region       string      `json:"region"`
	Source       string      `json:"source"`
	Detail       string      `json:"detail"`
	Edited       bool        `json:"edited"`
	Distance     *int        `json:"distance_m,omitempty"`
	Estimated    bool        `json:"estimated,omitempty"`
	Citation     int         `json:"source_index,omitempty"`
	catalog      bool
	coord        string
}
type stampPage struct {
	Rows    []stampOffice `json:"rows"`
	HasMore bool          `json:"has_more"`
	Matched int           `json:"matched,omitempty"`
}

var stampPostalRE = regexp.MustCompile(`^[0-9]{1,6}$`)
var stampWordsRE = regexp.MustCompile(`[\p{L}\p{N}]+`)
var stampPostSuffixRE = regexp.MustCompile(`(?:附近的?|旁边的?|周边的?)?(?:邮政支局|邮政所|邮政局|邮局|支局|邮所)?$`)

func stampTerm(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "中国邮政")
	s = strings.TrimPrefix(s, "集团有限公司")
	return strings.TrimSpace(stampPostSuffixRE.ReplaceAllString(strings.Trim(s, " （）()"), ""))
}
func stampTerms(s string) []string {
	return agentUnique(strings.Fields(strings.NewReplacer("，", " ", ",", " ", "、", " ", "　", " ").Replace(s)))
}
func stampInRegion(region, place string) bool {
	for _, term := range stampTerms(place) {
		if !strings.Contains(region, term) {
			return false
		}
	}
	return true
}

// 对应现有 SQLite 逐字索引，正文按连续字符匹配，邮编按前缀查找。
func stampFTS(terms []string) string {
	parts := []string{}
	for _, term := range terms {
		if stampPostalRE.MatchString(term) {
			parts = append(parts, `postal : "`+term+`"*`)
			continue
		}
		for _, word := range stampWordsRE.FindAllString(term, -1) {
			parts = append(parts, `body : "`+strings.Join(strings.Split(word, ""), " ")+`"`)
		}
	}
	return strings.Join(parts, " AND ")
}

func stampReadCatalog(ctx context.Context, path string, terms []string, page int) (stampPage, error) {
	result := stampPage{Rows: []stampOffice{}}
	if path == "" || len(terms) == 0 {
		return result, nil
	}
	db, err := stampOpenSQLite(path, false)
	if err != nil {
		return result, err
	}
	defer db.Close()
	return stampQuery(ctx, db, terms, page, "", false)
}

func stampOpenSQLite(path string, write bool) (*sql.DB, error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	full = filepath.ToSlash(full)
	if !strings.HasPrefix(full, "/") {
		full = "/" + full
	}
	dsn := url.URL{Scheme: "file", Path: full, RawQuery: "mode=ro&_pragma=query_only(1)"}
	if write {
		dsn.RawQuery = "mode=rw&_pragma=busy_timeout(5000)&_txlock=immediate"
	}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func stampQuery(ctx context.Context, db *sql.DB, terms []string, page int, region string, manage bool) (stampPage, error) {
	result := stampPage{Rows: []stampOffice{}}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return result, err
	}
	table, edited := "catalog", "edited"
	if version == 0 {
		table, edited = "offices", "0"
	}
	where, args := []string{"1=1"}, []any{}
	if region != "" {
		where = append(where, "instr(region,?)=1")
		args = append(args, region)
	}
	if match := stampFTS(terms); version >= 11 && match != "" {
		where = append(where, "id IN (SELECT o.id FROM office_fts JOIN offices o ON o.rowid=office_fts.rowid WHERE office_fts MATCH ?)")
		args = append(args, match)
	}
	for _, term := range terms {
		if stampPostalRE.MatchString(term) {
			where = append(where, "postal_code LIKE ?")
			args = append(args, term+"%")
		} else {
			where = append(where, "instr(lower(name||' '||region||' '||address),lower(?))>0")
			args = append(args, term)
		}
	}
	from := " FROM " + table + " WHERE " + strings.Join(where, " AND ")
	fields := "name,region,address,postal_code," + edited
	if manage {
		fields += ",id,revision"
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*)"+from, args...).Scan(&result.Matched); err != nil {
			return result, err
		}
	}
	order := "region,name,id"
	if len(terms) > 0 {
		word := terms[len(terms)-1]
		order = "(name=?) DESC,(instr(name,?)=1) DESC,(instr(name,?)>0) DESC,length(name)," + order
		args = append(args, word, word, word)
	}
	q := "SELECT " + fields + from + " ORDER BY " + order + " LIMIT 11 OFFSET ?"
	rows, err := db.QueryContext(ctx, q, append(args, (page-1)*10)...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(result.Rows) == 10 {
			result.HasMore = true
			break
		}
		item := stampOffice{Source: "本机名录", catalog: true}
		dest := []any{&item.Name, &item.Region, &item.Address, &item.Postal, &item.Edited}
		if manage {
			dest = append(dest, &item.ID, &item.Revision)
		}
		if err := rows.Scan(dest...); err != nil {
			return result, err
		}
		item.Detail = item.Region
		if item.Edited {
			item.Detail = "本站修订，请核实"
		}
		result.Rows = append(result.Rows, item)
	}
	return result, rows.Err()
}

func stampDirectory(c *RequestContext, region, keyword string, page int) (stampPage, error) {
	terms := stampTerms(region + " " + keyword)
	result := stampPage{Rows: []stampOffice{}}
	if len(terms) == 0 {
		return result, nil
	}
	if agentIsDemo(c) {
		db, err := directoryDemoDB(c.Server)
		if err != nil {
			return result, err
		}
		result, err = stampQuery(c.Context(), db, terms, page, "", false)
		for i := range result.Rows {
			result.Rows[i].Source = "演示名录"
		}
		return result, err
	}
	path := os.Getenv("POSTRACE_OFFICES_DB")
	if path == "" {
		return result, apiError(503, "本机尚未配置邮局名录。")
	}
	result, err := stampReadCatalog(c.Context(), path, terms, page)
	if err != nil {
		return result, apiError(503, "本机名录暂时不可用，请核对名录文件。")
	}
	if os.Getenv("POSTRACE_OFFICES_READONLY") == "1" {
		for i := range result.Rows {
			result.Rows[i].catalog = false
		}
	}
	return result, nil
}

func agentOffices(c *RequestContext) error {
	params := c.R.URL.Query()
	input := strings.TrimSpace(params.Get("query"))
	var page = 1
	if n := params.Get("page"); n != "" {
		var err error
		if page, err = strconv.Atoi(n); err != nil {
			return apiError(422, "请填写有效页码。")
		}
	}
	if input == "" || !agentText(input, 200) || page < 1 || page > 1000000 {
		return apiError(422, "请填写有效的邮局名、地名或邮编。")
	}
	result, err := stampDirectory(c, "", input, page)
	if err != nil {
		return err
	}
	return c.JSON(200, result)
}

// 查戳只读取登录用户可见的已审核图鉴，不查询个人投稿表。
func stampApproved(c *RequestContext, region, term string, category ...string) ([]stampOffice, error) {
	offices := []stampOffice{}
	if c.User.Demo || term == "" {
		return offices, nil
	}
	db, err := atlasDB(c)
	if err != nil || db == nil {
		return offices, err
	}
	q := "SELECT office_name,address,postal_code,stamp_name,stamp_kind,longitude,latitude FROM " + c.SharedTable("postmark_atlas_shared") +
		" WHERE visibility='approved' AND scope='domestic' AND office_name<>'' AND (instr(stamp_name,?)>0 OR instr(upper_ring,?)>0 OR instr(lower_ring,?)>0) ORDER BY updated_at DESC LIMIT 30"
	rows, err := db.QueryContext(c.Context(), q, term, term, term)
	if err != nil {
		return offices, err
	}
	defer rows.Close()
	for rows.Next() {
		row := stampOffice{Source: "已审核邮戳图鉴"}
		var name, kind string
		var lng, lat sql.NullFloat64
		if err = rows.Scan(&row.Name, &row.Address, &row.Postal, &name, &kind, &lng, &lat); err != nil {
			return offices, err
		}
		if len(category) > 0 && category[0] != "" && atlasKind(kind) != category[0] {
			continue
		}
		if !stampInRegion(row.Address+" "+row.Name+" "+name, region) {
			continue
		}
		row.Detail = strings.TrimSpace(kind+" "+name) + " · 图鉴记录，请核对当前是否可盖"
		if lng.Valid && lat.Valid {
			row.coord = strconv.FormatFloat(lng.Float64, 'f', 6, 64) + "," + strconv.FormatFloat(lat.Float64, 'f', 6, 64)
		}
		offices = append(offices, row)
		if len(offices) >= 10 {
			break
		}
	}
	return offices, rows.Err()
}

func stampMerge(rows ...[]stampOffice) ([]stampOffice, []string) {
	list, warnings := []stampOffice{}, []string{}
	seen := map[string]int{}
	names := map[string]bool{}
	for _, group := range rows {
		for _, row := range group {
			if row.Name == "" {
				continue
			}
			key := row.Name + "\x00" + row.Address
			if idx, ok := seen[key]; ok {
				old := &list[idx]
				old.Mail = mergeMail(old.Mail, row.Mail)
				if p, ok := mergePeriod(stampPeriod{old.ValidFrom, old.ValidUntil}, stampPeriod{row.ValidFrom, row.ValidUntil}); ok {
					old.ValidFrom, old.ValidUntil = p.From, p.Until
				} else {
					old.PeriodReview = true
					warnings = append(warnings, "同一枚戳的使用期限存在冲突，请核对。")
				}
				old.PeriodReview = old.PeriodReview || row.PeriodReview
				if old.coord == "" {
					old.coord = row.coord
				}
				if old.Postal != "" && row.Postal != "" && old.Postal != row.Postal {
					warnings = append(warnings, "同一网点在不同来源的邮编不一致，请核对。")
				}
				if old.Distance == nil && row.Distance != nil {
					old.Distance = row.Distance
					old.Estimated = row.Estimated
					old.Detail += " · " + row.Detail
				}
				if row.Citation != 0 && old.Citation == 0 {
					old.Citation = row.Citation
					old.Detail += " · " + row.Detail
				}
				if row.catalog && !row.Edited {
					old.catalog = true
					old.Postal = row.Postal
					old.Region = row.Region
				}
				continue
			}
			if names[row.Name] {
				warnings = append(warnings, "存在重名网点，请根据详细地址区分。")
			}
			if row.Address == "" {
				warnings = append(warnings, "候选网点缺少详细地址，请手动核实。")
			}
			seen[key] = len(list)
			names[row.Name] = true
			list = append(list, row)
		}
	}
	if len(list) > 1 {
		warnings = append(warnings, "找到多个网点，请核对名称和地址后选择。")
	}
	return list, agentUnique(warnings)
}
