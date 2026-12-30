package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Lexical support is only used to locate passages. A simile, a hypothetical,
// or a negated phrase such as “不是我救他” does not establish a relationship.
var speculative = regexp.MustCompile("好像|仿佛|似乎|俨然|像是|如同|犹如|宛若|假如|如果|或许|也许|莫非|可能|听说|大概|并非|不是|从未|不曾|并未|未曾|没有|未能|没能|并不|拒绝|难道|声称|假装|冒充")

func supportsTerm(body, term string) bool {
	if !strings.Contains(body, term) {
		return false
	}
	start := 0
	for i, ch := range body + "。" {
		if !strings.ContainsRune("，。！？；：\r\n“”‘’「」,.;?!:", ch) {
			continue
		}
		line := body[start:i]
		start = i + utf8.RuneLen(ch)
		at := strings.Index(line, term)
		if at >= 0 && ch != '？' && ch != '?' && !speculative.MatchString(line[:at]) && !strings.HasSuffix(line[:at], "没") && !strings.HasSuffix(line[:at], "不") {
			return true
		}
	}
	return false
}

// Normalize only the roles that have a known direction. The wire evidence
// retains the literal names and verb. No extra edge enters the graph.
func directedRole(link Link, n names) (family, left, right string) {
	left, right = n.resolve(link.From), n.resolve(link.To)
	if left == "" || right == "" || left == right {
		return "", "", ""
	}
	if rescue(link.Type) {
		return "rescue", left, right
	}
	switch link.Type {
	case "师承", "师父", "师傅", "师尊", "唯一师父", "拜师", "拜…为师":
		return "teacher", left, right
	case "弟子", "徒弟", "收…为徒":
		return "teacher", right, left
	case "父亲", "生父":
		return "father", left, right
	case "母亲", "生母":
		return "mother", left, right
	}
	return "", "", ""
}

// One explicit reversed account cannot serve as support for the requested
// direction. Both rescues may really have happened at different times.
func checkPremiseDirections(out *DraftResult, current []Evidence, n names) {
	for i := range out.Premise {
		p := &out.Premise[i]
		if !p.Due {
			continue
		}
		kind, from, to := directedRole(p.Link, n)
		if kind == "" {
			continue
		}
		opposite := -1
		for j, e := range current {
			if e.Scene {
				continue
			}
			family, a, b := directedRole(e.Link, n)
			if family != kind {
				continue
			}
			if a == from && b == to {
				opposite = -1
				break
			}
			if a == to && b == from {
				opposite = j
			}
		}
		if opposite < 0 {
			continue
		}
		p.Terms, p.Unclear = nil, true
		if len(out.DirectionCues) == 2 {
			out.Truncated = true
			continue
		}
		out.DirectionCues = append(out.DirectionCues, current[opposite])
	}
}

var reportedRescue = regexp.MustCompile(`“([^“”\n]{2,105})”([\p{Han}·]{2,6})`)
var contrarySpeech = regexp.MustCompile(`(?:他|她|你)(?:当时|曾经|当年|那时)?(?:救了|救下|救过|救的|救出)(?:的)?(?:是)?我|(?:不是|并非)我救(?:了|下|过)?(?:他|她|你)|你(?:当年|当时|曾经)?救(?:了|下|过)(?:他|她)`)

// When a named rescuer explicitly says the reverse in direct speech, ask to
// check the speaker and intent. This cannot supersede the author's premise.
func dialogueCues(text string, premises []PremiseEvidence) []Evidence {
	var clues []Evidence
	for _, p := range premises {
		if !p.Due || !rescue(p.Type) {
			continue
		}
		for _, m := range reportedRescue.FindAllStringSubmatchIndex(text, 512) {
			after := text[m[4]:m[5]]
			if !strings.HasPrefix(after, p.From) {
				continue
			}
			line := text[m[2]:m[3]]
			opposite := contrarySpeech.FindString(line)
			if opposite == "" {
				continue
			}
			a, _, _ := strings.Cut(opposite, "救")
			if strings.Contains(a, "我") {
				a = "我"
			} else {
				a = string([]rune(a)[0])
			}
			b := "我"
			if a == "我" || !strings.Contains(opposite, "我") {
				b = string([]rune(opposite)[utf8.RuneCountInString(opposite)-1])
			}
			if a == b || !strings.ContainsAny(b, "他她你我") {
				continue
			}
			quote := text[m[0]:m[4]] + p.From
			start := utf8.RuneCountInString(text[:m[0]])
			clues = append(clues, Evidence{Link: Link{From: a, Type: "救", To: b}, Quote: quote, Start: start, End: start + utf8.RuneCountInString(quote)})
			if len(clues) == 2 {
				return clues
			}
			break
		}
	}
	return clues
}
