package storygraph

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

var historical = regexp.MustCompile("曾经|当年|昔日|从前|多年前|[一二三四五六七八九十百零两0-9]+年前|那时候|那一年|回想|回忆|记得")

type Claim struct {
	ID string `json:"id"`
	Link
	Quote  string `json:"quote"`
	Locate bool   `json:"locate,omitempty"`
}

type Location struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type PolicyRequest struct {
	Source     string  `json:"source,omitempty"`
	Characters []Name  `json:"characters"`
	Claims     []Claim `json:"claims,omitempty"`
}

func (req PolicyRequest) Check() (PublicationPolicy, error) {
	bad := errors.New("invalid story policy input")
	if len(req.Claims) > 500 || len(req.Characters) > 500 || utf8.RuneCountInString(req.Source) > 100000 {
		return PublicationPolicy{}, bad
	}
	known := names{}
	for _, c := range req.Characters {
		if !validName(c) {
			return PublicationPolicy{}, bad
		}
		known.register(c)
	}
	policy := Policy(req.Characters)
	policy.Cautions = map[string]string{}
	policy.Locations = map[string]Location{}
	seen := map[string]bool{}
	for _, c := range req.Claims {
		if seen[c.ID] || len(c.ID) > 128 || c.ID == "" || utf8.RuneCountInString(c.Quote) > 160 || strings.TrimSpace(c.Type) == "" || len(c.Type) > 100 || c.From == "" || c.To == "" || !strings.Contains(c.Quote, c.From) || !strings.Contains(c.Quote, c.To) {
			return PublicationPolicy{}, bad
		}
		seen[c.ID] = true
		if problem := claimCaution(c, known); problem != "" {
			policy.Cautions[c.ID] = problem
		} else if c.Locate {
			if loc, ok := locate(req.Source, c.Quote); ok {
				policy.Locations[c.ID] = loc
			}
		}
	}
	return policy, nil
}

// Relocate only a unique literal sentence. Never normalize, paraphrase or
// take a positive-looking substring out of a denial, quotation or question.
func locate(text, quote string) (Location, bool) {
	var none Location
	if utf8.RuneCountInString(quote) < 4 || strings.TrimSpace(quote) != quote || strings.ContainsAny(quote, "“”‘’「」『』？?\"\n\r") || doubtful.MatchString(quote) {
		return none, false
	}
	start := strings.Index(text, quote)
	if start < 0 || start != strings.LastIndex(text, quote) {
		return none, false
	}
	before := strings.TrimRight(text[:start], " \t　")
	if before != "" {
		left, _ := utf8.DecodeLastRuneInString(before)
		if !strings.ContainsRune("。！!?？；\r\n", left) {
			return none, false
		}
	}
	after := strings.TrimLeft(text[start+len(quote):], " \t　")
	last, _ := utf8.DecodeLastRuneInString(quote)
	if strings.ContainsAny(strings.TrimRight(quote, "。！!；"), "。！!；") {
		return none, false
	}
	if after != "" && !strings.ContainsRune("。！!；", last) {
		right, _ := utf8.DecodeRuneInString(after)
		if !strings.ContainsRune("。！!；\r\n", right) {
			return none, false
		}
	}
	// An exact literal inside surrounding dialogue is still spoken text.
	for _, pair := range [][2]string{{"“", "”"}, {"「", "」"}, {"『", "』"}} {
		if strings.LastIndex(before, pair[0]) > strings.LastIndex(before, pair[1]) {
			return none, false
		}
	}
	if strings.Count(before, "\"")%2 == 1 {
		return none, false
	}
	i := utf8.RuneCountInString(text[:start])
	return Location{Start: i, End: i + utf8.RuneCountInString(quote)}, true
}

// Only flag literal, single-clause counterevidence. A lack of a match is
// inconclusive. Never infer an affirmative fact from negation or a question.
func claimCaution(c Claim, known names) string {
	clause := strings.TrimSpace(c.Quote)
	if pairs[c.Type] != "" && historical.MatchString(clause) {
		return "historical"
	}
	question := strings.HasSuffix(clause, "？") || strings.HasSuffix(clause, "?")
	clause = strings.TrimRight(clause, "，。：；！？,.:;!?")
	if len(clause) == 0 || strings.ContainsAny(clause, "，。：；！？,.:;!?“”\n") {
		return ""
	}
	from, to := known.resolve(c.From), known.resolve(c.To)
	if from == "" || to == "" || from == to {
		return ""
	}
	negative := false
	for _, cue := range []string{"并不是", "并非", "不是", "没有", "不曾", "从未", "未曾", "并未", "没能", "未能", "没", "不"} {
		if prefix, rest, ok := strings.Cut(clause, cue); ok && (prefix == c.From || prefix == c.To || strings.HasSuffix(prefix, c.Type) ||
			strings.HasSuffix(prefix, c.From) && strings.Contains(prefix, c.To) || strings.HasSuffix(prefix, c.To) && strings.Contains(prefix, c.From)) {
			if strings.HasSuffix(cue, "是") || cue == "并非" {
				rest = "是" + rest
			}
			clause = prefix + rest
			negative = true
			break
		}
	}
	parsed, ok := parseClause(clause, known)
	if !ok || !(parsed.Type == c.Type || rescue(parsed.Type) && rescue(c.Type)) {
		return ""
	}
	left, right := known.resolve(parsed.From), known.resolve(parsed.To)
	forward, reverse := from == left && to == right, from == right && to == left
	if !forward && !reverse {
		return ""
	}
	if question {
		return "question"
	}
	if negative {
		return "negative"
	}
	if !reverse {
		return ""
	}
	// Bilateral states and other symmetric predicates have no reversed claim.
	switch parsed.Type {
	case "同门", "同学", "同事", "朋友", "好友", "兄弟", "姐妹", "夫妻", "仇人", "敌人", "合伙人":
		return ""
	}
	if pairs[parsed.Type] != "" {
		return ""
	}
	return "direction"
}
func rescue(s string) bool {
	switch s {
	case "救下", "救过", "救了", "救出", "救助", "救起", "救":
		return true
	}
	return false
}
func validName(c Name) bool {
	if strings.TrimSpace(c.Canonical) == "" || len(c.Canonical) > 512 || len(c.Aliases) > 64 {
		return false
	}
	for _, a := range c.Aliases {
		if len(a) > 512 {
			return false
		}
	}
	return true
}
