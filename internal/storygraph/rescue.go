package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// A narrative reminder, never a graph edge. Repeated pronouns can switch
// referents, so even a literal match is not a confirmed conflict.
var (
	saved = regexp.MustCompile(`(?:^|[。！；，])((他|她|[\p{Han}·]{2,6}?)(?:曾|当年|曾经)?(?:救过|救了|救下|救出|救)(他|她|[\p{Han}·]{2,6}))[，。；！]`)
	owed  = regexp.MustCompile(`(?:^|[。！；，])((他|她|[\p{Han}·]{2,6}?)欠(他|她|[\p{Han}·]{2,6}?)(?:的|一份|一笔|一个|的是|的，是)?救命之恩)`)
)

func rescueCues(body string, known names) []Evidence {
	if !strings.Contains(body, "救命之恩") {
		return nil
	}
	word := func(s string) bool { return s == "他" || s == "她" || known[s] != "" }
	var out []Evidence
	offset := 0
	for _, p := range strings.Split(body, "\n") {
		base := offset
		offset += utf8.RuneCountInString(p) + 1
		if !strings.Contains(p, "救命之恩") || strings.ContainsAny(p, "“”‘’「」\"？") || uncertainSubject.MatchString(p) {
			continue
		}
		// Compare only two short adjacent clauses. Both actors must recur in
		// the same order. Do not assume a name and a pronoun denote one person.
		for _, d := range owed.FindAllStringSubmatchIndex(p, 4) {
			a, b := p[d[4]:d[5]], p[d[6]:d[7]]
			if !word(a) || !word(b) || known.resolve(a) == known.resolve(b) {
				continue
			}
			last := -1
			for _, s := range saved.FindAllStringSubmatchIndex(p[:d[2]], 8) {
				if p[s[4]:s[5]] == a && p[s[6]:s[7]] == b {
					last = s[2]
				}
			}
			if last < 0 {
				continue
			}
			quote := p[last:d[3]]
			if utf8.RuneCountInString(quote) > 100 {
				continue
			}
			start := base + utf8.RuneCountInString(p[:last])
			out = append(out, Evidence{Link: Link{From: a, Type: "救命之恩", To: b}, Quote: quote, Start: start, End: start + utf8.RuneCountInString(quote)})
			if len(out) >= 2 {
				return out
			}
		}
	}
	return out
}
