package main

import (
	"database/sql"
	"fmt"
	"strings"
)

func agentReview(c *RequestContext, out *agentResponse, in agentInput) {
	agentLookup(c, out, in, researchOffice)
	if out.Intent != "create" {
		return
	}
	d := out.Draft
	targets := out.Candidates
	if in.Office != nil {
		targets = []stampOffice{{Name: in.Office.Name, Address: in.Office.Address}}
	}
	if number, err := agentSimilar(c, targets, d.Items); err != nil {
		out.Warnings = append(out.Warnings, "暂时无法检查相似信件，请手动核对重复需求。")
	} else if number != "" {
		out.Warnings = append(out.Warnings, "未回收信件 "+number+" 的网点和戳种相似，请核对是否重复建单。")
	}
	out.Warnings = agentUnique(out.Warnings)
}

// 查戳阶段只读图鉴、名录和公开检索结果，不依赖建单或个人历史。
func agentLookup(c *RequestContext, out *agentResponse, in agentInput, research func(*RequestContext, *agentResponse, agentInput, *guideResult)) {
	d := out.Draft
	term := guideLandmark(strings.TrimSpace(d.Keyword))
	if !officeSuffix.MatchString(term) {
		term = stampTerm(term)
	}
	if out.Intent == "create" {
		out.Warnings = append(out.Warnings, agentDraftWarnings(d)...)
		out.Reply = "已整理求戳明细。"
		if total, ok := d.sum(); ok && len(d.Items) == 1 && d.Items[0].Name == "明信片" {
			out.Reply = fmt.Sprintf("已整理 %d 张明信片和 1 封求戳信。", total)
		}
		out.Action = &agentAction{Kind: "create", RequiresConfirmation: true}
	} else {
		out.Reply = "已查询盖戳线索。"
		out.Warnings = append(out.Warnings, d.Warnings...)
	}
	if !stampWordsRE.MatchString(term) || term == "邮政" {
		out.Warnings = append(out.Warnings, "请补充具体地标、邮局名、街道或邮编。")
	} else {
		kind := d.StampKind
		if kind == "" {
			kind = guideCategory(in.Message)
		}
		if kind == "" && len(d.Items) > 0 {
			kind = guideCategory(d.Items[0].StampName)
		}
		approved, err := stampApproved(c, d.Region, term, kind)
		if err != nil {
			out.Warnings = append(out.Warnings, "已审核邮戳图鉴暂不可用。")
		}
		related := []stampOffice{}
		var found *guideResult
		out.Guide = guideForTarget(d, term, kind)
		if out.Guide != nil {
			local := guideLocal(c, out.Guide)
			research(c, out, in, &local)
			found = &local
			out.Sources = local.Sources
			out.Leads = local.Leads
			out.Locations = local.Locations
			related = local.Candidates
			out.Warnings = append(out.Warnings, local.Warnings...)
		}
		direct := []stampOffice{}
		// 只查戳时，同名网点及相邻邮局均不能作为该戳的保管依据。
		named := agentHas(in.Message, term+"邮政所", term+"邮政支局", term+"支局", term+"邮局") || agentHas(d.Keyword, "邮政所", "邮局", "支局", "邮政局", "营业所") || stampPostalRE.MatchString(term)
		if named && !stampPostalRE.MatchString(term) {
			name := term
			if !officeSuffix.MatchString(name) {
				for _, suf := range []string{"邮政支局", "邮政所", "支局", "邮局"} {
					if strings.Contains(in.Message, term+suf) {
						name = term + suf
						break
					}
				}
			}
			if row, ok := stampCatalogMatch(c, d.Region, name); ok {
				row.Source = "指定网点 · 仅名称匹配"
				row.Detail = "未核实是否受理此戳，请先确认。"
				direct = append(direct, row)
			} else if len(related)+len(approved) == 0 {
				out.Warnings = append(out.Warnings, "指定网点未匹配或存在重名，请补充完整名称或区县。")
			}
		} else if stampPostalRE.MatchString(term) || kind == "" && out.Intent == "create" {
			page, err := stampDirectory(c, d.Region, term, 1)
			if err != nil {
				out.Warnings = append(out.Warnings, "本机名录未配置或暂不可用。")
			}
			if page.HasMore {
				out.Warnings = append(out.Warnings, "名录匹配超过 10 条，请指定区县和更具体的网点名。")
			}
			for _, row := range page.Rows {
				if !stampInRegion(row.Region, d.Region) {
					continue
				}
				row.Detail += " · 名称匹配，未确认戳种"
				direct = append(direct, row)
			}
		}
		var warnings []string
		out.Candidates, warnings = stampMerge(approved, related, direct)
		out.Warnings = append(out.Warnings, warnings...)
		if d.OfficeHint == "" {
			out.Candidates = limitToOfficeArea(c, out.Guide, out.Candidates)
		}
		if d.OfficeHint != "" {
			out.Candidates = []stampOffice{}
			if row, ok := stampCatalogMatch(c, d.Region, d.OfficeHint); ok {
				row.Source = "留言指定 · 站内名录"
				row.Detail = "按你指定的网点匹配，请确认戳种及函寄情况。"
				out.Candidates = append(out.Candidates, row)
			} else {
				out.Warnings = append(out.Warnings, "指定网点未能唯一匹配，暂未采用其他地址。")
			}
		}
		out.Candidates = found.eligible(out.Candidates)
		if len(out.Locations) > 0 {
			filtered := out.Candidates[:0]
			for _, o := range out.Candidates {
				if o.Citation == 0 && agentHas(o.Source, "名录", "指定") {
					continue
				}
				filtered = append(filtered, o)
			}
			out.Candidates = filtered
		}
		if len(out.Candidates) == 0 && len(out.Locations) > 0 {
			out.Reply = locationSummary(out.Locations)
		} else if len(out.Candidates) == 0 && len(out.Leads) > 0 {
			out.Reply = "有网页线索，尚未匹配到唯一的网点地址。"
		} else if len(out.Candidates) > 0 && out.Candidates[0].Source == "地点线索 · 名录匹配" {
			out.Reply = "名录中有符合地点的网点，持戳情况待核实。"
		} else if len(out.Candidates) > 0 {
			out.Reply = fmt.Sprintf("找到 %d 个待核实的盖戳网点。", len(out.Candidates))
		} else {
			out.Reply = "尚未找到能核实的盖戳网点，已保留所求戳名。"
		}
		if d.Nearby {
			out.Warnings = append(out.Warnings, "可单独查询周边 3 公里内的邮局。距离不能证明有指定邮戳。")
		}

	}
	out.Warnings = agentUnique(out.Warnings)
}

// 限当前账号未回收信件，不读取联系人、寄回地址或备注，不向模型发送结果。
func agentSimilar(c *RequestContext, offices []stampOffice, items []agentItem) (string, error) {
	names := []string{}
	for _, o := range offices {
		if o.Name != "" {
			names = append(names, o.Name)
		}
	}
	names = agentUnique(names)
	if len(names) == 0 || len(items) == 0 {
		return "", nil
	}
	return withLetters(c, false, func(t *letterStore) (string, error) {
		args := make([]any, len(names))
		for i, n := range names {
			args[i] = n
		}
		q := "SELECT l.letter_no,l.institution_name,l.address,l.requested_postmark,COALESCE(i.name,''),COALESCE(i.stamp_name,'') FROM " +
			t.table("letters") + " l LEFT JOIN " + t.table("pool_items") + " i ON i.letter_id=l.id " +
			"WHERE l.record_kind='postmark' AND l.returned_date IS NULL AND l.institution_name IN (?" + strings.Repeat(",?", len(names)-1) + ") ORDER BY l.id DESC LIMIT 200"
		found := ""
		err := t.each(q, func(rows *sql.Rows) error {
			var number, office, address, request, carrier, stamp string
			if err := rows.Scan(&number, &office, &address, &request, &carrier, &stamp); err != nil {
				return err
			}
			if found != "" {
				return nil
			}
			if stamp == "" {
				stamp = request
			}
			for _, o := range offices {
				if o.Name != office || address != "" && address != o.Address {
					continue
				}
				for _, i := range items {
					if i.StampName != "" && (carrier == "" || i.Name == carrier) && agentStampKey(i.StampName) == agentStampKey(stamp) {
						found = number
						return nil
					}
				}
			}
			return nil
		}, args...)
		return found, err
	})
}
