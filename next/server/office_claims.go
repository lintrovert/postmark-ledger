package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

type officeClaim struct {
	Index                                       int
	Office, Name, Kind, Evidence, Period, Until string
}

// 同一出处列出的多枚戳共享网点和期限。只展开明确列出的名称，每一项仍要和来源核对。
func officeClaims(input []json.RawMessage) []officeClaim {
	out := []officeClaim{}
	for _, raw := range input[:min(24, len(input))] {
		var row map[string]any
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.UseNumber()
		if dec.Decode(&row) != nil {
			continue
		}
		ids := claimIndices(row)
		if len(ids) == 0 {
			continue
		}
		get := func(k string) string { v, _ := row[k].(string); return strings.TrimSpace(v) }
		base := officeClaim{Office: get("office_name"), Kind: get("stamp_kind"), Evidence: get("evidence"), Period: get("period"), Until: get("valid_until")}
		if base.Period == "" {
			base.Period = get("validity_evidence")
		}
		if !agentText(base.Period, 160) || strings.ContainsAny(base.Period, "<>") || agentPrivateRE.MatchString(stampISODate.ReplaceAllString(base.Period, "日期")) {
			continue
		}
		names := []string{}
		if list, present := row["stamp_names"]; present {
			values, ok := list.([]any)
			if !ok || len(values) > 24 {
				continue
			}
			for _, v := range values {
				if name, ok := v.(string); ok && strings.TrimSpace(name) != "" {
					names = append(names, strings.TrimSpace(name))
				}
			}
			if len(names) == 0 && get("stamp_name") == "" && base.Kind != "普通日戳" {
				continue
			}
		}
		if len(names) == 0 {
			value := get("stamp_name")
			if strings.Contains(value, "、") && strings.Contains(base.Evidence, value) && !strings.ContainsAny(value, "《》“”") {
				names = strings.Split(value, "、")
			} else {
				names = []string{value}
			}
		}
		for _, name := range names {
			item := base
			item.Name = name
			valid := true
			for _, field := range []*string{&item.Evidence, &item.Office, &item.Name, &item.Period} {
				for _, rx := range []*regexp.Regexp{citationMarker, bareCitation} {
					for _, marker := range rx.FindAllStringSubmatch(*field, -1) {
						if !slices.Contains(ids, readIndex(marker[1])) {
							valid = false
						}
					}
					*field = strings.TrimSpace(rx.ReplaceAllString(*field, ""))
				}
			}
			if !valid || !agentText(item.Name, 100) {
				continue
			}
			for _, idx := range ids {
				item.Index = idx
				out = append(out, item)
				if len(out) >= 60 {
					return out
				}
			}
		}
	}
	return out
}
