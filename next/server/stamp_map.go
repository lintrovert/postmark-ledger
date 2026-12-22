package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type stampMapInput struct {
	StampKind      string `json:"stamp_kind"`
	Region         string `json:"region"`
	Keyword        string `json:"keyword"`
	Nearby         bool   `json:"nearby"`
	LandmarkID     string `json:"landmark_id"`
	GeocodeCatalog bool   `json:"geocode_catalog"`
}
type stampLandmark struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Region  string `json:"region"`
	coord   string
}
type stampMapOutput struct {
	Candidates []stampOffice   `json:"candidates"`
	Landmarks  []stampLandmark `json:"landmarks"`
	Center     string          `json:"center"`
	Warnings   []string        `json:"warnings"`
}
type stampMapRow map[string]any

func (row stampMapRow) str(k string) string {
	value, _ := row[k].(string)
	return strings.TrimSpace(value)
}
func (row stampMapRow) point() stampLandmark {
	region := ""
	rest := row.str("address")
	for _, k := range []string{"pname", "cityname", "adname"} {
		part := row.str(k)
		if part != "" && !strings.Contains(region, part) {
			region += part
		}
		rest = strings.TrimPrefix(rest, part)
	}
	if rest != "" {
		rest = region + rest
	}
	return stampLandmark{row.str("id"), row.str("name"), rest, region, row.str("location")}
}

type stampMapLookup func(string, url.Values) ([]stampMapRow, error)

var (
	stampMapID       = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
	stampCoordinates = regexp.MustCompile(`^-?[0-9]{1,3}(?:\.[0-9]+)?,-?[0-9]{1,2}(?:\.[0-9]+)?$`)
	stampMapName     = regexp.MustCompile(`邮局|邮政局|邮政支局|邮政所|邮所|邮政营业所|邮政营业厅|邮政服务站`)
	stampMapExcluded = regexp.MustCompile(`(?i)暂停|停业|歇业|关停|关闭|已搬迁|已撤销|已撤并|装修|银行|储蓄|ATM|快递|速递|物流|停车场|公交站|地铁站|客服|服务中心|报刊亭|投递|邮筒|邮箱|自提|代收|邮乐购|分拣|揽投|营业部|宿舍|家属院`)
	stampStreet      = regexp.MustCompile(`(?:路|街|巷|道|胡同|里|弄)[0-9-]{1,8}号$`)
)

func stampCoord(s string) (float64, float64, bool) {
	if !stampCoordinates.MatchString(s) {
		return 0, 0, false
	}
	x, y, _ := strings.Cut(s, ",")
	a, errA := strconv.ParseFloat(x, 64)
	b, errB := strconv.ParseFloat(y, 64)
	return a, b, errA == nil && errB == nil && math.Abs(a) <= 180 && math.Abs(b) <= 90
}

func stampMeters(from, to string) (int, bool) {
	x, y, ok := stampCoord(from)
	if !ok {
		return 0, false
	}
	a, b, ok := stampCoord(to)
	if !ok {
		return 0, false
	}
	const rad = math.Pi / 180
	h := math.Pow(math.Sin((y-b)*rad/2), 2) + math.Cos(y*rad)*math.Cos(b*rad)*math.Pow(math.Sin((x-a)*rad/2), 2)
	return int(math.Round(12742000 * math.Asin(math.Sqrt(min(1, h))))), true
}

func stampMapProvider(ctx context.Context, key string) stampMapLookup {
	client := http.Client{Timeout: 9 * time.Second, Transport: agentTransport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(path string, params url.Values) ([]stampMapRow, error) {
		params.Set("key", key)
		params.Set("output", "JSON")
		if path != "geocode/geo" {
			params.Set("extensions", "all")
			params.Set("page", "1")
		}
		failure := apiError(502, "高德地点查询暂不可用，请核对 Web 服务 Key 和配额。")
		req, err := http.NewRequestWithContext(ctx, "GET", "https://restapi.amap.com/v3/"+path+"?"+params.Encode(), nil)
		if err != nil {
			return nil, failure
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, failure
		}
		defer res.Body.Close()
		var data struct {
			Status   string        `json:"status"`
			POIs     []stampMapRow `json:"pois"`
			Geocodes []stampMapRow `json:"geocodes"`
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if err != nil || res.StatusCode != 200 || len(raw) >= 1<<20 || json.Unmarshal(raw, &data) != nil || data.Status != "1" {
			return nil, failure
		}
		if path == "geocode/geo" {
			return data.Geocodes, nil
		}
		return data.POIs, nil
	}
}

// 演示坐标是专为验证距离计算构造的点，不代表实际位置。
func stampDemoMap(path string, params url.Values) ([]stampMapRow, error) {
	switch path {
	case "place/text":
		if params.Get("keywords") == "滕王阁" && strings.Contains(params.Get("city"), "南昌") {
			return []stampMapRow{{"id": "demo-one", "name": "滕王阁", "pname": "江西省", "cityname": "南昌市", "adname": "东湖区", "location": "100,20"}}, nil
		}
	case "geocode/geo":
		if params.Get("address") == "江西省南昌市东湖区胜利路144号" {
			return []stampMapRow{{"level": "门址", "province": "江西省", "city": "南昌市", "district": "东湖区", "location": "100,20.00533"}}, nil
		}
	}
	return nil, nil
}

// 只允许显式勾选后使用未编辑的公开网点门牌。已审核投稿、用户历史、客户端地址永不用于地理编码。
func stampGeocode(row stampOffice, center string, lookup stampMapLookup) (stampOffice, bool) {
	if !row.catalog || row.Edited || row.Region == "" || !strings.HasPrefix(row.Address, row.Region) || !stampStreet.MatchString(row.Address) {
		return row, false
	}
	parts := directoryAreaParts(row.Region)
	if len(parts) == 0 {
		return row, false
	}
	cityName := parts[0]
	if len(parts) > 1 && !strings.HasSuffix(cityName, "市") {
		cityName = parts[1]
	}
	data, err := lookup("geocode/geo", url.Values{"address": {row.Address}, "city": {cityName}})
	if err != nil || len(data) != 1 {
		return row, false
	}
	v := data[0]
	province, city, district := v.str("province"), v.str("city"), v.str("district")
	if city == province {
		city = ""
	}
	if v.str("level") != "门址" || district == "" || province == "" || province+city+district != row.Region {
		return row, false
	}
	m, ok := stampMeters(center, v.str("location"))
	if !ok || m > 3000 {
		return row, false
	}
	row.Distance = &m
	row.Estimated = true
	row.Detail += fmt.Sprintf(" · 按名录门址估计直线约 %d 米", m)
	return row, true
}

func stampMapQuery(c *RequestContext, in stampMapInput, lookup stampMapLookup) (stampMapOutput, error) {
	out := stampMapOutput{Candidates: []stampOffice{}, Landmarks: []stampLandmark{}, Warnings: []string{}}
	if !guidePublicPlace(in.Region, in.Keyword) || in.LandmarkID != "" && !stampMapID.MatchString(in.LandmarkID) {
		return out, apiError(422, "仅可填写公开城市、地标或网点名称。")
	}
	q := in.Keyword
	if !in.Nearby && !stampMapName.MatchString(q) {
		q += " 邮局"
	}
	rows, err := lookup("place/text", url.Values{"keywords": {q}, "city": {in.Region}, "citylimit": {"true"}, "offset": {"15"}})
	if err != nil {
		return out, err
	}
	var center stampLandmark
	if in.Nearby {
		exact := []stampLandmark{}
		for _, r := range rows {
			p := r.point()
			if !stampMapID.MatchString(p.ID) || !strings.Contains(p.Name, in.Keyword) || !stampInRegion(p.Region, in.Region) {
				continue
			}
			if _, _, ok := stampCoord(p.coord); !ok {
				continue
			}
			out.Landmarks = append(out.Landmarks, p)
			if p.Name == in.Keyword {
				exact = append(exact, p)
			}
		}
		if len(exact) > 0 {
			out.Landmarks = exact
		}
		if len(out.Landmarks) == 0 {
			return out, apiError(422, "未能定位该地标，请核对城市和名称。")
		}
		for _, p := range out.Landmarks {
			if in.LandmarkID == p.ID || in.LandmarkID == "" && len(exact) == 1 {
				center = p
				break
			}
		}
		if center.ID == "" {
			out.Warnings = append(out.Warnings, "请先选择地标，再查询附近邮局。")
			return out, nil
		}
		out.Landmarks = []stampLandmark{}
		out.Center = center.Name
		rows, err = lookup("place/around", url.Values{"location": {center.coord}, "keywords": {"邮局"}, "radius": {"3000"}, "sortrule": {"distance"}, "offset": {"20"}})
		if err != nil {
			return out, err
		}
	}
	nearby := []stampOffice{}
	for _, r := range rows {
		p := r.point()
		if !stampInRegion(p.Region, in.Region) || !stampMapName.MatchString(p.Name) || stampMapExcluded.MatchString(p.Name) {
			continue
		}
		if code := r.str("typecode"); code != "" && !strings.HasPrefix(code, "0704") {
			continue
		}
		office := stampOffice{Name: p.Name, Region: p.Region, Address: p.Address, Source: "高德地图", Detail: "请核实邮政业务和可盖戳种"}
		if branch, ok := stampCatalogMatch(c, p.Region, p.Name); ok {
			office = branch
			office.Source = "高德地图 · " + branch.Source
			if p.Address != "" && p.Address != branch.Address {
				office.Detail = "地图地址与名录不一致，请核对。地图地址为" + p.Address
			}
		}
		if in.Nearby {
			value, err := strconv.ParseFloat(fmt.Sprint(r["distance"]), 64)
			if err != nil || math.IsNaN(value) || value < 0 || value > 3000 {
				continue
			}
			m := int(math.Round(value))
			office.Distance = &m
			office.Detail += fmt.Sprintf(" · 距%s直线约 %d 米", center.Name, m)
		}
		nearby = append(nearby, office)
		if len(nearby) >= 10 {
			break
		}
	}
	var byStamp []stampOffice
	if in.Nearby {
		plan := guideNewPlan(in.Region, in.Keyword, in.StampKind)
		if plan == nil {
			return out, apiError(422, "请确认地标名称。")
		}
		local := guideLocal(c, plan)
		approved, err := stampApproved(c, in.Region, in.Keyword, in.StampKind)
		if err != nil {
			out.Warnings = append(out.Warnings, "已审核图鉴暂不可用。")
		}
		byStamp, _ = stampMerge(local.Candidates, approved)
		for i, row := range byStamp {
			if m, ok := stampMeters(center.coord, row.coord); ok {
				byStamp[i].Distance = &m
				byStamp[i].Estimated = true
				byStamp[i].Detail += fmt.Sprintf(" · 按图鉴坐标估计直线约 %d 米", m)
			}
		}
		if in.GeocodeCatalog {
			count := 0
			for i, row := range byStamp {
				if row.Distance != nil || row.Edited || count >= 3 {
					continue
				}
				present := false
				for _, v := range nearby {
					if v.Name == row.Name && v.Address == row.Address {
						present = true
						break
					}
				}
				if present {
					continue
				}
				if !row.catalog {
					branch, ok := stampCatalogMatch(c, in.Region, row.Name)
					if !ok || !branch.catalog || branch.Edited || branch.Address != row.Address {
						continue
					}
					branch.Source, branch.Detail = row.Source, row.Detail
					row = branch
				}
				count++
				if geo, ok := stampGeocode(row, center.coord, lookup); ok {
					byStamp[i] = geo
				} else {
					out.Warnings = append(out.Warnings, "未取得同区且精确到门址的附近定位，不显示推测距离。")
				}
			}
		}
	}
	sort.SliceStable(nearby, func(i, j int) bool {
		return nearby[i].Distance != nil && nearby[j].Distance != nil && *nearby[i].Distance < *nearby[j].Distance
	})
	var warnings []string
	out.Candidates, warnings = stampMerge(byStamp, nearby)
	out.Warnings = append(out.Warnings, warnings...)
	if len(nearby) == 0 {
		out.Warnings = append(out.Warnings, "地图检索未返回符合条件的邮局。")
	}
	out.Warnings = append(out.Warnings, "按戳名匹配的网点优先显示。直线距离仅供参考，寄出前请核实是否能盖指定邮戳。")
	return out, nil
}

func agentMap(c *RequestContext) error {
	var in stampMapInput
	if err := c.DecodeStrict(&in); err != nil {
		return err
	}
	demo := agentIsDemo(c)
	var lookup stampMapLookup = stampDemoMap
	if !demo {
		key := os.Getenv("POSTMARK_AMAP_KEY")
		if key == "" {
			return apiError(503, "尚未配置高德 Web 服务 Key。")
		}
		if err := agentLimit(c, "map", 10); err != nil {
			return err
		}
		lookup = stampMapProvider(c.Context(), key)
	}
	output, err := stampMapQuery(c, in, lookup)
	if err != nil {
		return err
	}
	if demo {
		output.Warnings = append(output.Warnings, "演示地图使用合成坐标，未连接高德，距离为示例。")
	}
	return c.JSON(200, output)
}
