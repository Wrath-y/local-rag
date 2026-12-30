package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

type traceKey struct{ actor, topic string }
type tracePoint struct {
	cue    Trace
	ref    DraftRef
	number int
}
type traceHistory map[traceKey]tracePoint

var roleValue = regexp.MustCompile(`^(?:是(?:谁|[\p{Han}·]{2,6})|的(?:身份|姓名|名字|真名)|究竟是谁|到底是谁|为何人)?$`)

func traceTopic(topic string) string {
	if word := roleWords.FindString(topic); word != "" && strings.HasPrefix(topic, word) && roleValue.MatchString(topic[len(word):]) {
		return roleKey(word)
	}
	return strings.TrimSuffix(topic, "是谁")
}
func (c Trace) key(n names) traceKey {
	if c.role() {
		return traceKey{"", roleKey(c.Topic)}
	}
	return traceKey{n.resolve(c.Actor), traceTopic(c.Topic)}
}
func (c Trace) valid(n names) bool {
	if c.Actor == "" || c.Topic == "" || c.Quote == "" || !strings.Contains(c.Quote, c.Actor) || !strings.Contains(c.Quote, c.Topic) || c.Start < 0 || c.End <= c.Start || c.End > 100000 || utf8.RuneCountInString(c.Quote) != c.End-c.Start || c.End-c.Start > 160 || utf8.RuneCountInString(c.Actor) > 24 || utf8.RuneCountInString(c.Topic) > 40 || n.resolve(c.Actor) == "" {
		return false
	}
	if c.role() {
		if !knownActor(c.Actor, n) {
			return false
		}
		if c.Kind == "claim" || c.Kind == "introduction" {
			if claimed, ok := speechClaim(c.Quote, n); ok {
				return claimed.Kind == c.Kind && claimed.Actor == c.Actor && claimed.Topic == c.Topic
			}
			if c.Kind == "introduction" {
				return false
			}
		}
		if m := roleStatement.FindStringSubmatch(c.Quote); m != nil {
			return m[0] == c.Quote && m[1] == c.Topic && m[2] == c.Actor && (c.Kind != "listed" || strings.ContainsAny(c.Quote, "：:"))
		}
		m := billingSpeech.FindStringSubmatch(c.Quote)
		return c.Kind == "claim" && m != nil && m[0] == c.Quote && m[1] == c.Topic && m[2] == c.Actor
	}
	parsed, ok := knowledgeTrace(c.Quote, n, "", []string{c.Actor})
	return ok && parsed.Kind == c.Kind && parsed.Actor == c.Actor && parsed.Topic == c.Topic
}

func needsTraceCheck(before, now Trace, n names) bool {
	if before.role() {
		// A self-report cannot supersede a named entry in a document.
		return before.Kind != "claim" && n.resolve(before.Actor) != n.resolve(now.Actor)
	}
	if now.Kind == "learned" || now.Kind == "witness" || now.Kind == "guess" || now.Kind == "hearsay" {
		return false
	}
	switch before.Kind {
	case "unaware":
		return now.Kind == "knows" || now.Kind == "prior_knowledge"
	case "hearsay", "guess":
		return now.Kind == "prior_knowledge"
	case "knows", "prior_knowledge", "learned", "witness":
		return now.Kind == "unaware"
	}
	return false
}

func (h traceHistory) add(s DraftSource, n names, task string, candidate bool, out *DraftResult) bool {
	if len(s.Traces) > maxTraces || s.TracesClipped && !s.Truncated {
		return false
	}
	seen := map[traceKey]bool{}
	for i, c := range s.Traces {
		if !c.valid(n) || i > 0 && s.Traces[i-1].Start > c.Start {
			return false
		}
		key := c.key(n)
		ref := DraftRef{Version: s.Version, Index: i}
		if canonical := n.resolve(c.Actor); canonical != c.Actor {
			out.Aliases[c.Actor] = canonical
		}
		prior, exists := h[key]
		if candidate {
			if !seen[key] && !s.TracesClipped && exists && needsTraceCheck(prior.cue, c, n) {
				if len(out.TraceChanges) < 3 {
					out.TraceChanges = append(out.TraceChanges, Conflict{Previous: prior.ref, Current: ref})
				} else {
					out.Truncated = true
				}
			}
			if c.Kind == "learned" || c.Kind == "witness" || exists && needsTraceCheck(prior.cue, c, n) {
				seen[key] = true
			}
			continue
		}
		if exists && (c.Kind == "claim" && prior.cue.Kind != "claim" || c.Kind == "introduction" && (prior.cue.Kind == "listed" || prior.cue.Kind == "role")) {
			continue
		}
		h[key] = tracePoint{cue: c, ref: ref, number: s.Number}
	}
	if candidate && !s.TracesClipped {
		out.RoleAnswers = roleAnswers(task, s.Traces, n)
	}
	if candidate && task != "" {
		out.RoleChecks = roleChecks(task, s.Traces, n, s.TracesClipped)
	}
	return true
}

func roleAnswers(task string, items []Trace, n names) []RoleAnswer {
	if task == "" || !requiredVerb.MatchString(task) || avoidReveal.MatchString(task) {
		return nil
	}
	var result []RoleAnswer
	used := map[string]bool{}
	for _, term := range roleWords.FindAllString(task, 12) {
		key := roleKey(term)
		if used[key] {
			continue
		}
		used[key] = true
		at := -1
		id := ""
		for i, c := range items {
			if !c.role() || roleKey(c.Topic) != key {
				continue
			}
			actor := n.resolve(c.Actor)
			if id != "" && id != actor {
				id = ""
				break
			}
			id = actor
			// Only a single, directly labelled piece of evidence can redirect an
			// identity citation. Different reports or competing records stay open.
			if c.Kind == "listed" {
				if at != -1 {
					id = ""
					break
				}
				at = i
			}
		}
		if id != "" && at >= 0 {
			result = append(result, RoleAnswer{Index: at, Term: term})
		}
	}
	return result
}

func (h traceHistory) selectRefs(query, task string, n names, latest int) ([]DraftRef, bool) {
	if len(h) == 0 {
		return nil, false
	}
	type candidate struct {
		tracePoint
		score int
	}
	var points []candidate
	terms := map[string]bool{}
	for _, word := range roleWords.FindAllString(query+" "+task, -1) {
		terms[roleKey(word)] = true
	}
	for k, p := range h {
		val := 0
		if p.number == latest {
			val++
		}
		if p.number == 0 {
			val++
		}
		if strings.Contains(query, p.cue.Actor) || strings.Contains(query, n.resolve(p.cue.Actor)) || strings.Contains(task, p.cue.Actor) {
			val += 3
		}
		if terms[k.topic] || strings.Contains(query, k.topic) || strings.Contains(task, k.topic) {
			val += 5
		}
		if val > 0 {
			points = append(points, candidate{p, val})
		}
	}
	sort.Slice(points, func(i, j int) bool {
		a, b := points[i], points[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.number != b.number {
			return a.number > b.number
		}
		return a.ref.Index > b.ref.Index
	})
	var result []DraftRef
	for _, p := range points[:min(len(points), 5)] {
		result = append(result, p.ref)
	}
	return result, len(points) > 5
}
