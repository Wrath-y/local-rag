package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// RoleCheck separates a coordinated identity question into one obligation
// per distinct role, including roles that the current draft never answers.
type RoleCheck struct {
	Denial *RoleDenial `json:"denial,omitempty"`
	Phrase string      `json:"phrase"`
	Term   string      `json:"term"`
	Index  *int        `json:"index,omitempty"`
}

var roleList = regexp.MustCompile(`(?:` + roleTerm + `)(?:(?:和|与|及|、|以及|还有)(?:` + roleTerm + `)){1,5}(?:二人|两人)?(?:分别|各自)?(?:的)?(?:真实)?(?:姓名|身份|名字|真名|是谁|叫什么|为何人)`)

func roleChecks(task string, traces []Trace, n names, clipped bool) []RoleCheck {
	if !roleWords.MatchString(task) || !requiredVerb.MatchString(task) || avoidReveal.MatchString(task) || strings.ContainsAny(task, "？?“”") {
		return nil
	}
	var checks []RoleCheck
	seen := map[string]bool{}
	for _, p := range roleList.FindAllString(task, 3) {
		if seen[p] || utf8.RuneCountInString(p) > 100 {
			continue
		}
		seen[p] = true
		var group []RoleCheck
		roles := map[string]bool{}
		for _, term := range roleWords.FindAllString(p, 6) {
			key := roleKey(term)
			if roles[key] {
				continue
			}
			roles[key] = true
			check := RoleCheck{Phrase: p, Term: term}
			// One unambiguous assertion is necessary. A self-introduction or
			// a rumour cannot by itself prove either half of the paired answer.
			if !clipped {
				actor := ""
				for i, t := range traces {
					if !t.role() || roleKey(t.Topic) != key {
						continue
					}
					if actor != "" && actor != n.resolve(t.Actor) {
						check.Index = nil
						break
					}
					actor = n.resolve(t.Actor)
					if t.Kind != "listed" && t.Kind != "role" {
						continue
					}
					if check.Index != nil {
						check.Index = nil
						break
					}
					index := i
					check.Index = &index
				}
			}
			group = append(group, check)
		}
		if len(group) >= 2 && len(checks)+len(group) <= 6 {
			checks = append(checks, group...)
		}
	}
	return checks
}

// A spoken denial doesn't establish who the speaker is. It does establish
// that a bare name or ID card is insufficient to answer this role question.
type RoleDenial struct {
	Topic string `json:"topic"`
	Quote string `json:"quote"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

var deniedRole = regexp.MustCompile(`[“「"]((?:我|他|她)(?:并不是|不是|并非|从来不是)(?:真正的|那位|那个)?(` + roleTerm + `))[。，！,!.」”"]`)
var askedIdentity = regexp.MustCompile("姓名|名字|真名|身份|是谁|谁是|叫什么")

func noteDenials(task string, src DraftSource, out *DraftResult) {
	if len(src.Denials) == 0 || !askedIdentity.MatchString(task) || !requiredVerb.MatchString(task) || avoidReveal.MatchString(task) {
		return
	}
	terms := map[string]string{}
	for _, term := range roleWords.FindAllString(task, 12) {
		key := roleKey(term)
		if terms[key] == "" {
			terms[key] = term
		}
	}
	for i := range src.Denials {
		denial := &src.Denials[i]
		key := roleKey(denial.Topic)
		term := terms[key]
		if term == "" {
			continue
		}
		at := -1
		for i, r := range out.RoleChecks {
			if roleKey(r.Term) == key {
				at = i
				break
			}
		}
		if at < 0 {
			if len(out.RoleChecks) >= 6 {
				out.Truncated = true
				continue
			}
			at = len(out.RoleChecks)
			out.RoleChecks = append(out.RoleChecks, RoleCheck{Phrase: term, Term: term})
		}
		c := &out.RoleChecks[at]
		c.Denial, c.Index = denial, nil
		if !src.TracesClipped && !src.DenialsClipped {
			for j, t := range src.Traces {
				if t.Start < denial.End || t.Kind != "role" || roleKey(t.Topic) != key {
					continue
				}
				if c.Index != nil {
					c.Index = nil
					break
				}
				index := j
				c.Index = &index
			}
		}
		// A contested role cannot redirect the reviewer's original choice.
		filtered := out.RoleAnswers[:0]
		for _, r := range out.RoleAnswers {
			if roleKey(r.Term) != key {
				filtered = append(filtered, r)
			}
		}
		out.RoleAnswers = filtered
	}
}
