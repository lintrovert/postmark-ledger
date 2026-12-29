package main

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
)

type collectionMatch struct {
	State string `json:"state"`
	ID    int64  `json:"letter_id"`
	No    string `json:"number"`
}

var kindGroup = regexp.MustCompile(`[（(](?:(?:风景|文化|普通)日戳[＋+、]?)+[）)]`)
var stampLabelNumber = regexp.MustCompile(`[（(]戳号[ ：:]*([^()（）]{1,60})[）)]`)

func splitMarkKey(name string) string {
	return cleanTarget(cleanStampName(kindGroup.ReplaceAllString(stampLabelNumber.ReplaceAllString(name, ""), "")))
}
func collectionProgress(c *RequestContext, rows []journalRow) error {
	type wish struct {
		i int
		b bookEntry
	}
	index := map[string][]wish{}
	for i, r := range rows {
		var b bookEntry
		if err := json.Unmarshal(r.Body, &b); err != nil {
			return err
		}
		if b.Manual || b.State == "got" || b.Type != "note" && b.Type != "wish" || b.Stamp == "" || b.Office == "" && b.Region == "" {
			continue
		}
		key := splitMarkKey(b.Stamp)
		if key == "" {
			key = b.Kind
		}
		if key != "" {
			index[key] = append(index[key], wish{i, b})
		}
	}
	if len(index) == 0 {
		return nil
	}
	outcomes, err := c.journalList("outcome")
	if err != nil {
		return err
	}
	ratings := map[string]string{}
	for _, r := range outcomes {
		var o noteOutcome
		if json.Unmarshal(r.Body, &o) == nil {
			ratings[r.Key] = o.Result
		}
	}
	_, err = withLetters(c, false, func(t *letterStore) (bool, error) {
		err := t.each("SELECT id,letter_no,institution_name,address,requested_postmark,COALESCE(sent_date,''),COALESCE(returned_date,''),COALESCE(postmark_date,'') FROM "+t.table("letters")+" WHERE record_kind='postmark' ORDER BY id DESC", func(r *sql.Rows) error {
			var id int64
			var no, office, addr, names, sent, back, date string
			if err := r.Scan(&id, &no, &office, &addr, &names, &sent, &back, &date); err != nil {
				return err
			}
			for _, name := range strings.FieldsFunc(names, func(ch rune) bool { return ch == '、' || ch == '／' }) {
				key := splitMarkKey(name)
				if key == "" {
					key = guideCategory(name)
				}
				for _, w := range index[key] {
					b := w.b
					if b.Office != "" && compactOffice(b.Office) != compactOffice(office) {
						continue
					}
					if b.Office == "" && (!strings.Contains(addr+office, strings.TrimSuffix(b.Region, "市")) || b.Region == "") {
						continue
					}
					if b.Kind != "" && !hasMarkKind(name, b.Kind) && guideCategory(name) != b.Kind {
						continue
					}
					if b.Number != "" {
						m := stampLabelNumber.FindStringSubmatch(name)
						if len(m) < 2 || strings.TrimSpace(m[1]) != b.Number {
							continue
						}
					}
					when := date
					if when == "" {
						when = sent
					}
					if when != "" && (b.From != "" && when < b.From || b.Until != "" && when > b.Until) {
						continue
					}
					state := "planned"
					if sent != "" {
						state = "sent"
					}
					if back != "" {
						switch ratings[no] {
						case "complete":
							state = "got"
						case "declined", "unavailable":
							state = "missing"
						default:
							state = "received"
						}
					}
					prior := rows[w.i].Progress
					if prior != nil && (prior.State == "got" || state != "got") {
						continue
					}
					ref := letterRecord{ID: id}
					ref.RecordKind = "postmark"
					rows[w.i].Progress = &collectionMatch{State: state, ID: id, No: ref.shortNo()}
				}
			}
			return nil
		})
		return true, err
	})
	return err
}
