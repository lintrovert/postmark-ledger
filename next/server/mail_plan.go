package main

import (
	"strings"
	"time"
)

type plannedMark struct {
	Name   string      `json:"stamp_name,omitempty"`
	Kind   string      `json:"stamp_kind,omitempty"`
	Number string      `json:"stamp_no,omitempty"`
	From   string      `json:"valid_from,omitempty"`
	Until  string      `json:"valid_until,omitempty"`
	Mail   *mailPolicy `json:"mail,omitempty"`
}
type mailPlan struct {
	Day            string        `json:"planned_date"`
	Days           int           `json:"transit_days"`
	Buffer         int           `json:"margin_days"`
	Original       string        `json:"office_address,omitempty"`
	OriginalPostal string        `json:"office_postal,omitempty"`
	Address        string        `json:"mail_address,omitempty"`
	Postal         string        `json:"mail_postal,omitempty"`
	Marks          []plannedMark `json:"stamps"`
}
type planStatus struct {
	Arrival string `json:"arrival"`
	Last    string `json:"recommended_by"`
	Warning string `json:"warning"`
	Closed  bool   `json:"closed"`
}

func shiftDate(day string, n int) string {
	d, e := time.Parse(time.DateOnly, day)
	if e != nil {
		return ""
	}
	return d.AddDate(0, 0, n).Format(time.DateOnly)
}
func (p mailPlan) assess(target string) planStatus {
	out := planStatus{Arrival: shiftDate(p.Day, p.Days)}
	earlier := func(day string) {
		if day != "" && (out.Last == "" || day < out.Last) {
			out.Last = day
		}
	}
	var maxStart, minEnd string
	for _, s := range p.Marks {
		var mail mailPolicy
		if s.Mail != nil {
			mail = *s.Mail
		}
		maxStart = max(maxStart, s.From)
		if s.Until != "" && (minEnd == "" || s.Until < minEnd) {
			minEnd = s.Until
		}
		earlier(mail.Send)
		if mail.Arrive != "" {
			earlier(shiftDate(mail.Arrive, -p.Days-p.Buffer))
		}
		// 只有戳期时提供风险估算，不虚构来函受理截止日。
		if s.Until != "" && mail.Send == "" && mail.Arrive == "" {
			earlier(shiftDate(s.Until, -p.Days-p.Buffer))
		}
		if mail.Status == "onsite" || mail.Status == "suspended" || mail.Send != "" && p.Day > mail.Send || mail.Arrive != "" && p.Day > mail.Arrive ||
			s.Until != "" && p.Day > s.Until && mail.Send == "" && mail.Arrive == "" {
			out.Closed = true
			out.Warning = "交寄日已超期或该戳不接受函寄"
			return out
		}
		if mail.Arrive != "" && out.Arrival > mail.Arrive {
			out.Warning = "预计寄达晚于收件截止日"
		} else if s.Until != "" && out.Arrival > s.Until && out.Warning == "" {
			out.Warning = "预计寄达时戳期已过，请核实补盖条件"
		}
	}
	if minEnd != "" && (maxStart > minEnd || target != "" && target > minEnd) || target != "" && target < maxStart {
		out.Closed = true
		out.Warning = "所选戳期或指定戳日不相符"
		return out
	}
	if target != "" {
		earlier(shiftDate(target, -p.Days-p.Buffer))
		if out.Arrival > target {
			out.Warning = "预计晚于指定戳日到局"
		}
	}
	if out.Warning == "" && out.Last != "" && p.Day > out.Last {
		out.Warning = "预留时间不足"
	}
	return out
}
func (p *mailPlan) validate(r letterRecord) error {
	bad := apiError(422, "请核对交寄日期、地址和邮戳期限。")
	if r.RecordKind != "postmark" || r.SentDate != nil || !letterValidDate(p.Day) || p.Day < letterToday() || p.Days < 1 || p.Days > 180 || p.Buffer < 0 || p.Buffer > 60 || len(p.Marks) > 50 {
		return bad
	}
	if !agentText(p.Original, 2000) || !agentText(p.OriginalPostal, 20) || p.Address != r.Address || p.Postal != r.PostalCode {
		return bad
	}
	if p.Original == "" {
		p.Original = r.Address
		p.OriginalPostal = r.PostalCode
	}
	for i := range p.Marks {
		m := &p.Marks[i]
		if !agentText(m.Name, 160) || !agentText(m.Kind, 32) || !agentText(m.Number, 60) || m.From != "" && !letterValidDate(m.From) || m.Until != "" && !letterValidDate(m.Until) {
			return bad
		}
		if policy := m.Mail; policy != nil {
			switch policy.Status {
			case "onsite", "suspended", "accepted", "unknown", "review":
			default:
				return bad
			}
			if policy.Source != "" {
				policy.Source = referenceURL(policy.Source)
				if policy.Source == "" {
					return bad
				}
			}
			if !agentText(policy.Address, 240) || !agentText(policy.Postal, 20) || !agentText(policy.Hours, 80) || policy.Send != "" && !letterValidDate(policy.Send) || policy.Arrive != "" && !letterValidDate(policy.Arrive) {
				return bad
			}
		}
	}
	if state := p.assess(letterValue(r.PostmarkDate)); state.Closed {
		return apiError(422, state.Warning)
	}
	return nil
}
func init() {
	registerModule(func(s *Server) {
		s.Handle("GET /api/mail-plan", planEndpoint, "cards")
		s.Handle("PUT /api/mail-plan", planEndpoint, "cards", "manage_records")
	})
}

func (t *letterStore) currentPlan(no string) (*mailPlan, int64, error) {
	var plan mailPlan
	rev, err := t.c.journalGet(t.tx, "mail_plan", no, &plan)
	if rev == 0 || err != nil {
		return nil, rev, err
	}
	return &plan, rev, nil
}
func (t *letterStore) savePlan(p *letterPool, v *mailPlan, rev int64) error {
	if v == nil {
		return t.c.journalPut(t.tx, "mail_plan", p.Letter.LetterNo, rev, nil)
	}
	if err := v.validate(p.Letter); err != nil {
		return err
	}
	return t.c.journalPut(t.tx, "mail_plan", p.Letter.LetterNo, rev, *v)
}
func planEndpoint(c *RequestContext) error {
	id, err := letterID(c, "id")
	if err != nil {
		return err
	}
	if !c.Server.Demo {
		if err = c.Server.ensureJournal(c.Context()); err != nil {
			return err
		}
	}
	var input struct {
		Plan           *mailPlan `json:"plan"`
		Revision       int64     `json:"revision"`
		LetterRevision int       `json:"letter_revision"`
		Clear          bool      `json:"clear"`
	}
	write := c.R.Method == "PUT"
	if write {
		if err = c.DecodeStrict(&input); err != nil {
			return err
		}
		if (input.Plan == nil) != input.Clear {
			return apiError(422, "请指定计划或明确清除。")
		}
	}
	info, err := withLetters(c, write, func(t *letterStore) (map[string]any, error) {
		p, err := t.load(id)
		if err != nil {
			return nil, err
		}
		if p.Letter.RecordKind != "postmark" {
			return nil, apiError(422, "只支持求戳信。")
		}
		if write {
			if p.Letter.SentDate != nil || p.Letter.Revision != input.LetterRevision {
				return nil, letterConflict()
			}
			if input.Plan != nil && (input.Plan.Address != p.Letter.Address || input.Plan.Postal != p.Letter.PostalCode) {
				f := p.Letter.letterFields
				f.Address = strings.TrimSpace(input.Plan.Address)
				f.PostalCode = strings.TrimSpace(input.Plan.Postal)
				if f.Address == "" {
					return nil, apiError(422, "请输入核实后的函寄地址。")
				}
				if err = f.validate(c, p); err != nil {
					return nil, err
				}
				if err = t.edit(p, f); err != nil {
					return nil, err
				}
			}
			if err = t.savePlan(p, input.Plan, input.Revision); err != nil {
				return nil, err
			}
		}
		plan, rev, err := t.currentPlan(p.Letter.LetterNo)
		if err != nil {
			return nil, err
		}
		result := map[string]any{"revision": rev, "letter_revision": p.Letter.Revision, "plan": plan}
		if plan != nil {
			result["assessment"] = plan.assess(letterValue(p.Letter.PostmarkDate))
		}
		return result, nil
	})
	if err != nil {
		return err
	}
	return c.JSON(200, info)
}
