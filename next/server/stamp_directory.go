package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/office-directory", directoryGet, "cards")
		s.Handle("POST /api/office-directory", directoryChange, "cards", "root")
	})
}

type directoryArea struct {
	Label    string           `json:"label"`
	Value    string           `json:"value"`
	Count    int              `json:"count"`
	Children []*directoryArea `json:"children,omitempty"`
}
type directoryEdit struct {
	Action   string `json:"action"`
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Postal   string `json:"postal_code"`
}

var directoryProvinceRE = regexp.MustCompile(`^.+?(?:特别行政区|自治区|省|市)`)
var directoryCityRE = regexp.MustCompile(`^.+?(?:自治州|地区|市|盟)`)
var directoryRoadRE = regexp.MustCompile(`^(路|街|巷|弄|道|胡同|大道|大街|公路|邮政|邮局|支局)`)
var directoryAreaSuffixRE = regexp.MustCompile(`(?:特别行政区|自治州|自治区|地区|省|市|区|县|盟|旗)$`)

func directoryAreaParts(region string) []string {
	province := directoryProvinceRE.FindString(region)
	rest := strings.TrimPrefix(region, province)
	city := directoryCityRE.FindString(rest)
	if strings.HasSuffix(province, "市") {
		city = ""
	}
	return agentUnique([]string{province, city, strings.TrimPrefix(rest, city)})
}
func directoryAreas(ctx context.Context, db *sql.DB) ([]*directoryArea, error) {
	rows, err := db.QueryContext(ctx, "SELECT region,COUNT(*) FROM offices GROUP BY region ORDER BY region")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	root := &directoryArea{Children: []*directoryArea{}}
	index := map[string]*directoryArea{}
	for rows.Next() {
		var region string
		var count int
		if err = rows.Scan(&region, &count); err != nil {
			return nil, err
		}
		current := root
		for _, label := range directoryAreaParts(region) {
			full := current.Value + label
			if index[full] == nil {
				index[full] = &directoryArea{Label: label, Value: full}
				current.Children = append(current.Children, index[full])
			}
			current = index[full]
			current.Count += count
		}
	}
	return root.Children, rows.Err()
}

// 拆分连写的地址前缀，保留上海路、南京街等道路名。
func directorySplit(terms []string, areas []*directoryArea) []string {
	out := []string{}
	names := map[string]bool{}
	var visit func([]*directoryArea)
	visit = func(list []*directoryArea) {
		for _, a := range list {
			names[a.Label] = true
			names[directoryAreaSuffixRE.ReplaceAllString(a.Label, "")] = true
			visit(a.Children)
		}
	}
	visit(areas)
	for _, term := range terms {
		word := []rune(term)
		for len(word) > 2 {
			found := 0
			for i := len(word) - 1; i >= 2; i-- {
				if !names[string(word[:i])] {
					continue
				}
				if !directoryRoadRE.MatchString(string(word[i:])) {
					found = i
				}
				break
			}
			if found == 0 {
				break
			}
			out = append(out, string(word[:found]))
			word = word[found:]
		}
		out = append(out, string(word))
	}
	return agentUnique(out)
}
func directoryPath() (target, source string) {
	target = os.Getenv("POSTMARK_OFFICES_DB")
	source = os.Getenv("POSTMARK_OFFICES_SEED")
	if source == "" {
		source = filepath.Join("database", "postal-offices.ndjson.gz")
	}
	return
}

func directoryAvailable(c *RequestContext, write bool) (*sql.DB, func(), error) {
	noop := func() {}
	if agentIsDemo(c) {
		db, err := directoryDemoDB(c.Server)
		return db, noop, err
	}
	readOnly := os.Getenv("POSTMARK_OFFICES_READONLY") == "1"
	if readOnly && write {
		return nil, noop, apiError(403, "当前名录仅供只读检索。")
	}
	path, _ := directoryPath()
	if path == "" {
		return nil, noop, apiError(503, "请配置本机名录路径 POSTMARK_OFFICES_DB。")
	}
	file, err := os.Lstat(path)
	if err != nil || !file.Mode().IsRegular() {
		return nil, noop, apiError(503, "未找到可用的邮局名录。")
	}
	db, err := stampOpenSQLite(path, write)
	if err != nil {
		return nil, noop, err
	}
	if readOnly {
		return db, func() { db.Close() }, nil
	}
	var approved bool
	// 编辑只接受与公开版一致的 XLSX 名录，不写入其他 SQLite 业务库。
	err = db.QueryRowContext(c.Context(), `SELECT NOT EXISTS(SELECT 1 FROM sqlite_master WHERE name IN ('jobs','office_imports'))
        AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='catalog')
        AND NOT EXISTS(SELECT 1 FROM offices WHERE id NOT LIKE 'xls-%' OR length(id)<>68)`).Scan(&approved)
	if err != nil || !approved {
		db.Close()
		return nil, noop, apiError(422, "仅支持公开版 XLSX 派生的邮局名录。")
	}
	return db, func() { db.Close() }, nil
}

func directoryGet(c *RequestContext) error {
	q := c.R.URL.Query()
	word, region := strings.TrimSpace(q.Get("query")), strings.TrimSpace(q.Get("region"))
	page := 1
	if q.Has("page") {
		n, err := strconv.Atoi(q.Get("page"))
		if err != nil || n < 1 || n > 1000000 {
			return apiError(422, "页码无效。")
		}
		page = n
	}
	if !agentText(word, 200) || !agentText(region, 160) {
		return apiError(422, "请核对地区或关键词。")
	}
	response := map[string]any{"can_manage": c.User.Root, "page": page, "rows": []stampOffice{}, "matched": 0, "count": 0, "has_more": false, "installed": false}
	if !agentIsDemo(c) {
		if os.Getenv("POSTMARK_OFFICES_READONLY") == "1" {
			response["can_manage"] = false
		}
		path, source := directoryPath()
		_, err := os.Lstat(path)
		if path == "" || os.IsNotExist(err) {
			if c.User.Root {
				stat, seedErr := os.Stat(source)
				response["can_import"] = path != "" && seedErr == nil && stat.Mode().IsRegular()
			}
			return c.JSON(200, response)
		}
	}
	db, closeDB, err := directoryAvailable(c, false)
	if err != nil {
		return err
	}
	defer closeDB()
	var count int
	if err = db.QueryRowContext(c.Context(), "SELECT COUNT(*) FROM offices").Scan(&count); err != nil {
		return err
	}
	var areas []*directoryArea
	if q.Has("areas") || q.Has("downloaded") || word != "" {
		areas, err = directoryAreas(c.Context(), db)
		if err != nil {
			return err
		}
		if q.Has("areas") || q.Has("downloaded") {
			response["areas"] = areas
		}
	}
	terms := directorySplit(stampTerms(word), areas)
	result, err := stampQuery(c.Context(), db, terms, page, region, true)
	if err != nil {
		return err
	}
	// 编辑使用名录内部编号。查戳以当前名称和地址复核网点，兼容不同来源的旧编号。
	for i, row := range result.Rows {
		result.Rows[i].LookupID = directoryID(row.Region, row.Name, catalogAddress(row.Region, row.Address))
	}
	response["installed"], response["count"], response["matched"] = true, count, result.Matched
	response["rows"], response["has_more"] = result.Rows, result.HasMore
	return c.JSON(200, response)
}
func directoryChange(c *RequestContext) error {
	if !agentIsDemo(c) && os.Getenv("POSTMARK_OFFICES_READONLY") == "1" {
		return apiError(403, "当前名录仅供只读检索。")
	}
	var in directoryEdit
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	if in.Action == "import" {
		if agentIsDemo(c) {
			return apiError(409, "演示环境已载入合成名录。")
		}
		path, source := directoryPath()
		if path == "" {
			return apiError(503, "请配置本机名录路径 POSTMARK_OFFICES_DB。")
		}
		f, err := os.Open(source)
		if err != nil {
			return apiError(503, "未找到项目随附的名录初始化包。")
		}
		defer f.Close()
		if err = directoryInstall(c.Context(), path, f, directoryCount); err != nil {
			return err
		}
		return c.JSON(200, map[string]any{"installed": true, "count": directoryCount})
	}
	if !directoryIDPattern.MatchString(in.ID) || in.Revision < 0 || in.Action != "edit" && in.Action != "restore" {
		return apiError(422, "网点编号、版本或操作无效。")
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Address = strings.TrimSpace(in.Address)
	in.Postal = strings.TrimSpace(in.Postal)
	if in.Action == "edit" && (in.Name == "" || in.Address == "" || !agentText(in.Name, 160) || !agentText(in.Address, 2000) || in.Postal != "" && !directoryPostal.MatchString(in.Postal)) {
		return apiError(422, "请填写网点名称和地址，邮编应为六位数字或留空。")
	}
	db, closeDB, err := directoryAvailable(c, true)
	if err != nil {
		return err
	}
	defer closeDB()
	tx, err := db.BeginTx(c.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current int
	var edited bool
	err = tx.QueryRowContext(c.Context(), "SELECT revision,edited FROM catalog WHERE id=?", in.ID).Scan(&current, &edited)
	if errors.Is(err, sql.ErrNoRows) {
		return apiError(404, "目标网点不存在。")
	}
	if err != nil {
		return err
	}
	if current != in.Revision {
		return apiError(409, "网点已被修改，请刷新后再次核对。")
	}
	if in.Action == "restore" {
		if !edited {
			return apiError(409, "该网点尚无修订，无需恢复。")
		}
		_, err = tx.ExecContext(c.Context(), "DELETE FROM edits WHERE id=?", in.ID)
	} else {
		_, err = tx.ExecContext(c.Context(), "INSERT INTO edits(id,name,address,postal_code) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,address=excluded.address,postal_code=excluded.postal_code", in.ID, in.Name, in.Address, in.Postal)
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(c.Context(), "INSERT INTO office_meta(id,revision) VALUES(?,1) ON CONFLICT(id) DO UPDATE SET revision=revision+1", in.ID); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"id": in.ID, "revision": current + 1, "edited": in.Action == "edit"})
}
