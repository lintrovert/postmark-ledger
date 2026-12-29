package main

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
)

// 可选的站点线索是名录以外的资料，只记录戳与网点的关联。地址、邮编一律回查名录。
type guideReference struct {
	stampLocation
	Region   string   `json:"region"`
	Keywords []string `json:"keywords"`
	Kind     string   `json:"stamp_kind"`
	Office   string   `json:"office_name"`
	Title    string   `json:"title"`
	URL      string   `json:"url"`
	Source   string   `json:"source"`
}

func guideReferenceList(c *RequestContext) []guideReference {
	var refs []guideReference
	if agentIsDemo(c) {
		_ = json.Unmarshal([]byte(guideDemoExamples), &refs)
		return refs
	}
	path := os.Getenv("POSTMARK_GUIDE_REFERENCES")
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 1024*1024+1))
	if err != nil || len(raw) > 1024*1024 || json.Unmarshal(raw, &refs) != nil || len(refs) > 3000 {
		return nil
	}
	return refs
}
func inferReferenceCity(c *RequestContext, keyword string) string {
	var region string
	for _, ref := range guideReferenceList(c) {
		if !slices.Contains(ref.Keywords, keyword) {
			continue
		}
		if region != "" && region != ref.Region {
			return ""
		}
		if guidePublicPlace(ref.Region, keyword) {
			region = ref.Region
		}
	}
	if region == "" {
		return signalCity(c, keyword)
	}
	return region
}
func guideLocal(c *RequestContext, plan *guidePlan) guideResult {
	result := guideResult{guidePlan: *plan, Warnings: []string{}, Sources: []guideSource{}, Candidates: []stampOffice{}}
	signalGuides(c, &result)
	for i, ref := range placeReferences(c) {
		if ref.LocationType != "" {
			if v, ok := referenceLocation(ref); ok {
				result.addPlace(c, v)
			}
			continue
		}
		if ref.Kind != plan.StampKind || !slices.Contains(ref.Keywords, plan.Keyword) || !guidePublicPlace(ref.Region, plan.Keyword) || !officeText.MatchString(ref.Office) {
			continue
		}
		if strings.TrimSuffix(ref.Region, "市") != strings.TrimSuffix(plan.Region, "市") && !strings.HasSuffix(strings.TrimSuffix(plan.Region, "市"), strings.TrimSuffix(ref.Region, "市")) {
			continue
		}
		src, ok := guideValidateSource(guideSource{1, ref.Title, ref.URL})
		if !ok {
			continue
		}
		src.Index = 10001 + i
		row, ok := stampCatalogMatch(c, ref.Region, ref.Office)
		if !ok || !areaAgrees(row.Region, plan.Region) {
			continue
		}
		result.Sources = append(result.Sources, src)
		row.Citation = src.Index
		if ref.Source == "邮友线索" {
			row.Source = "邮友线索 · 站内名录"
		} else {
			row.Source = "公开游记 · 站内名录"
		}
		row.Detail = "既有线索，名录仅确认网点地址与邮编，请核实当前保管及函寄情况。"
		result.Candidates = append(result.Candidates, row)
		if len(result.Candidates) >= 8 {
			break
		}
	}
	return result
}
