package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type atlasOffice struct {
	OfficeKey string  `json:"office_key"`
	Name      string  `json:"name"`
	Scope     string  `json:"scope"`
	Country   string  `json:"country"`
	Province  string  `json:"province"`
	City      string  `json:"city"`
	District  string  `json:"district"`
	Address   string  `json:"address"`
	Position  *string `json:"position"`
	Total     int     `json:"total"`
	Matched   int     `json:"matched"`
}

type atlasAccess struct {
	from       string
	where      string
	args       []any
	projection string
	order      string
}

// 投稿人只从自己的表读编号、版本和时间。待审和退回的字段在参与筛选前即被 SQL 排除。
func atlasVisibility(c *RequestContext, view string, metadata bool) atlasAccess {
	table := c.SharedTable("postmark_atlas_shared")
	a := atlasAccess{from: " FROM " + table + " a", where: "a.visibility='approved'", projection: "a.id,a.revision,a.updated_at,a.visibility", order: "a.updated_at DESC,a.id"}
	switch view {
	case "review":
		a.where = "a.visibility='pending'"
	case "mine":
		if metadata {
			a.from = " FROM " + c.Table("postmark_atlas") + " o LEFT JOIN " + table + " p ON p.id=o.id AND p.owner_id=o.owner_id AND p.revision=o.revision " +
				"LEFT JOIN " + table + " a ON a.id=p.id AND a.visibility='approved'"
			a.where = "o.owner_id=?"
			a.projection = "o.id,o.revision,o.updated_at,COALESCE(p.visibility,'pending')"
			a.order = "o.updated_at DESC,o.id"
		} else {
			a.where += " AND a.owner_id=?"
		}
		a.args = append(a.args, c.User.ID)
	}
	return a
}

func atlasFilters(q url.Values) (string, []any, error) {
	terms := []string{}
	args := []any{}
	for _, key := range []string{"scope", "country", "province", "city", "district", "office_kind", "stamp_kind", "device"} {
		s := strings.TrimSpace(q.Get(key))
		if s == "" {
			continue
		}
		if !agentText(s, 100) {
			return "", nil, apiError(422, "筛选条件过长。")
		}
		switch key {
		case "stamp_kind":
			s = atlasKind(s)
		case "office_kind":
			if s == "支局" {
				s = "邮政支局"
			} else if s == "所" {
				s = "邮政所"
			}
		case "device":
			for _, tag := range atlasDeviceRE.Split(s, -1) {
				tag = strings.TrimSpace(tag)
				if tag == "回魔" {
					tag = "回墨"
				}
				if tag != "" {
					terms = append(terms, "instr(a.device,?)>0")
					args = append(args, tag)
				}
			}
			continue
		}
		terms = append(terms, "a."+key+"=?")
		args = append(args, s)
	}
	if word := strings.TrimSpace(q.Get("query")); word != "" {
		if !agentText(word, 160) {
			return "", nil, apiError(422, "检索词最多 160 字。")
		}
		for _, part := range stampTerms(word) {
			like := []string{}
			for _, column := range []string{"stamp_name", "stamp_no", "upper_ring", "lower_ring", "office_name", "address", "country", "stamp_kind", "postal_code"} {
				like = append(like, "instr(lower(a."+column+"),lower(?))>0")
				args = append(args, part)
			}
			terms = append(terms, "("+strings.Join(like, " OR ")+")")
		}
	}
	if len(terms) == 0 {
		return "1=1", nil, nil
	}
	return strings.Join(terms, " AND "), args, nil
}

func stampAtlasGet(c *RequestContext) error {
	q := c.R.URL.Query()
	view := q.Get("view")
	if view == "" {
		view = "shared"
	}
	guest := q.Has("public")
	if guest {
		if q.Get("public") != "1" || view != "shared" || q.Has("history") {
			return apiError(403, "访客仅可浏览已公开的邮戳。")
		}
	} else {
		if err := c.authenticate(); err != nil {
			return err
		}
		if !c.Allow("cards") {
			return apiError(403, "没有邮戳地图权限。")
		}
	}
	if !slices.Contains([]string{"shared", "mine", "review"}, view) || view == "review" && !c.User.Root || q.Has("history") && !c.User.Root {
		return apiError(403, "无权读取此邮戳列表。")
	}
	db, err := atlasDB(c)
	if err != nil {
		return err
	}
	var guestOpen bool
	err = db.QueryRowContext(c.Context(), "SELECT guest_open FROM "+c.SharedTable("postmark_atlas_policy")+" WHERE id=1").Scan(&guestOpen)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if guest && !guestOpen {
		return apiError(403, "管理员尚未开放访客邮戳地图。")
	}
	if q.Has("basemap") {
		if guest || view != "shared" {
			return apiError(403, "仅可在登录后查询公开邮戳底图。")
		}
		return atlasBasemap(c)
	}
	id := q.Get("id")
	if q.Has("id") && !atlasIDRE.MatchString(id) {
		return apiError(422, "邮戳编号无效。")
	}
	if q.Has("history") {
		return atlasHistory(c, db, id)
	}
	office, overview := q.Get("office"), q.Has("offices")
	if q.Has("office") && !atlasOfficeRE.MatchString(office) || overview && office != "" || (overview || office != "") && (id != "" || q.Has("image")) {
		return apiError(422, "网点筛选参数无效。")
	}
	if q.Has("image") {
		if !guest && !c.Allow("gallery") {
			return apiError(403, "没有戳图访问权限。")
		}
		if id == "" {
			return apiError(422, "请选择要查看的邮戳。")
		}
		return atlasImage(c, db, view, id)
	}
	page := 1
	if q.Has("page") {
		page, err = strconv.Atoi(q.Get("page"))
		if err != nil || page < 1 || page > 1000000 {
			return apiError(422, "页码无效。")
		}
	}
	filters, filterArgs, err := atlasFilters(q)
	if err != nil {
		return err
	}
	access := atlasVisibility(c, view, !overview && office == "" && id == "" && filters == "1=1")
	if id != "" {
		access.where += " AND a.id=?"
		access.args = append(access.args, id)
	}
	project := []string{access.projection}
	for _, column := range strings.Split(atlasColumns, ",") {
		if column == "longitude" || column == "latitude" {
			project = append(project, "a."+column)
		} else {
			project = append(project, "COALESCE(a."+column+",'')")
		}
	}
	photo := !guest && c.Allow("gallery") || guest
	if photo {
		project = append(project, "a.thumbnail IS NOT NULL")
	} else {
		project = append(project, "0")
	}
	if overview {
		// 聚合需保留同一网点的全量可见记录，使用其他戳的坐标补足匹配记录缺失的坐标。
		project = append(project, "CASE WHEN "+filters+" THEN 1 ELSE 0 END")
		access.args = append(filterArgs, access.args...)
	} else {
		project = append(project, "1")
		access.where += " AND " + filters
		access.args = append(access.args, filterArgs...)
	}
	sqlText := "SELECT " + strings.Join(project, ",") + access.from + " WHERE " + access.where + " ORDER BY " + access.order
	const perPage = 12
	skip := 0
	if !overview {
		skip = (page - 1) * perPage
		if office == "" {
			sqlText += " LIMIT 13 OFFSET ?"
			access.args = append(access.args, skip)
			skip = 0
		}
	}
	rows, err := db.QueryContext(c.Context(), sqlText, access.args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	cards := []atlasCard{}
	groups := map[string]*atlasOffice{}
	more := false
	for rows.Next() {
		v := &atlasInfo{}
		row := atlasCard{atlasInfo: v}
		var matched bool
		err = rows.Scan(&row.ID, &row.Revision, &row.UpdatedAt, &row.Visibility, &v.Scope, &v.Country, &v.Province, &v.City, &v.District, &v.OfficeKind, &v.OfficeName,
			&v.Address, &v.PostalCode, &v.StampName, &v.StampNo, &v.StampKind, &v.Device, &v.UpperRing, &v.LowerRing, &v.Longitude, &v.Latitude, &row.HasPhoto, &matched)
		if err != nil {
			return err
		}
		if view == "mine" && row.Visibility != "approved" {
			row.atlasInfo = nil
			row.HasPhoto = false
		} else {
			row.OfficeKey = row.key()
		}
		if overview {
			if row.atlasInfo == nil {
				continue
			}
			group := groups[row.OfficeKey]
			if group == nil {
				group = &atlasOffice{OfficeKey: row.OfficeKey, Name: v.OfficeName, Scope: v.Scope, Country: v.Country, Province: v.Province, City: v.City, District: v.District, Address: v.Address}
				groups[row.OfficeKey] = group
			}
			group.Total++
			if matched {
				group.Matched++
			}
			if group.Position == nil && v.Scope == "domestic" && v.Longitude != nil && v.Latitude != nil {
				pos := fmt.Sprintf("%.6f,%.6f", *v.Longitude, *v.Latitude)
				group.Position = &pos
			}
			continue
		}
		if office != "" && office != row.OfficeKey {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		if len(cards) == perPage {
			more = true
			break
		}
		cards = append(cards, row)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	response := map[string]any{"admin": c.User.Root, "schema_version": 1, "coordinate_system": "GCJ-02", "guest_open": guestOpen,
		"editable": !guest && c.Allow("manage_records"), "removable": !guest && c.Allow("remove_records"), "gallery": photo}
	response["map_available"] = !guest && view == "shared" && atlasMapEnabled(c)
	if overview {
		offices := []*atlasOffice{}
		for _, group := range groups {
			if group.Matched > 0 {
				offices = append(offices, group)
			}
		}
		sort.Slice(offices, func(i, j int) bool {
			a, b := offices[i], offices[j]
			if a.Name == b.Name {
				if a.Address == b.Address {
					return a.OfficeKey < b.OfficeKey
				}
				return a.Address < b.Address
			}
			return a.Name < b.Name
		})
		response["offices"] = offices
	} else {
		for i, card := range cards {
			if card.Visibility != "rejected" || view != "mine" {
				continue
			}
			var code sql.NullString
			err = db.QueryRowContext(c.Context(), "SELECT n.reason_code FROM postmark_atlas_reviews r LEFT JOIN postmark_atlas_review_notes n ON n.review_id=r.id WHERE r.stamp_id=? AND r.revision=? AND r.decision IN ('reject','revoke') ORDER BY r.id DESC LIMIT 1", card.ID, card.Revision).Scan(&code)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if slices.Contains(atlasReasons, code.String) {
				cards[i].ReasonCode = code.String
			}
		}
		response["rows"], response["has_more"], response["more"], response["page"] = cards, more, more, page
	}
	return c.JSON(200, response)
}

func atlasImage(c *RequestContext, db *sql.DB, view, id string) error {
	q := c.R.URL.Query()
	field := "photo"
	switch q.Get("image") {
	case "thumb":
		field = "thumbnail"
	case "full", "photo", "1":
	default:
		return apiError(422, "无效的戳图尺寸。")
	}
	a := atlasVisibility(c, view, false)
	a.where += " AND a.id=?"
	a.args = append(a.args, id)
	if q.Has("revision") {
		rev, err := strconv.Atoi(q.Get("revision"))
		if err != nil || rev < 1 {
			return apiError(422, "无效的戳图版本。")
		}
		a.where += " AND a.revision=?"
		a.args = append(a.args, rev)
	}
	var raw []byte
	err := db.QueryRowContext(c.Context(), "SELECT a."+field+a.from+" WHERE "+a.where, a.args...).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || err == nil && len(raw) == 0 {
		return apiError(404, "没有可查看的戳图。")
	}
	if err != nil {
		return err
	}
	c.W.Header().Set("Content-Type", "image/jpeg")
	_, err = c.W.Write(raw)
	return err
}

func atlasHistory(c *RequestContext, db *sql.DB, id string) error {
	before := int64(1<<63 - 1)
	if value := c.R.URL.Query().Get("before"); value != "" {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 1 {
			return apiError(422, "无效的审核记录游标。")
		}
		before = n
	}
	args := []any{before}
	query := "SELECT r.id,r.stamp_id,r.revision,r.actor,r.review_source,r.decision,r.created_at,COALESCE(n.reason_code,'') FROM postmark_atlas_reviews r LEFT JOIN postmark_atlas_review_notes n ON n.review_id=r.id WHERE r.id<?"
	if id != "" {
		query += " AND r.stamp_id=?"
		args = append(args, id)
	}
	rows, err := db.QueryContext(c.Context(), query+" ORDER BY r.id DESC LIMIT 21", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	history := []map[string]any{}
	for rows.Next() {
		var eventID int64
		var rev int
		var stamp, actor, source, decision, created, reason string
		if err = rows.Scan(&eventID, &stamp, &rev, &actor, &source, &decision, &created, &reason); err != nil {
			return err
		}
		history = append(history, map[string]any{"id": eventID, "stamp_id": stamp, "revision": rev, "actor": actor, "review_source": source, "decision": decision, "created_at": created, "reason_code": reason})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"history": history[:min(20, len(history))], "more": len(history) > 20})
}
