package storygraph

import (
	"sort"
	"unicode/utf8"
)

const maxDenials = 3

func readDenials(body string) ([]RoleDenial, bool) {
	var items []RoleDenial
	for _, m := range deniedRole.FindAllStringSubmatchIndex(body, maxDenials+1) {
		start := utf8.RuneCountInString(body[:m[2]])
		items = append(items, RoleDenial{Topic: body[m[4]:m[5]], Quote: body[m[2]:m[3]], Start: start, End: start + utf8.RuneCountInString(body[m[2]:m[3]])})
	}
	if len(items) > maxDenials {
		return items[:maxDenials], true
	}
	return items, false
}

type denialPoint struct {
	ref    DraftRef
	number int
}
type denialHistory map[string]denialPoint

// Remember a literal objection without assigning the speaker's identity.
// Only a later, unambiguous assertion can retire the reminder. An old ticket,
// a different character's claim, or mere silence cannot settle the question.
func (h denialHistory) add(s DraftSource, current bool, n names) bool {
	if len(s.Denials) > maxDenials || s.DenialsClipped && (!s.Truncated || len(s.Denials) != maxDenials) {
		return false
	}
	for i, d := range s.Denials {
		if d.Start < 0 || d.End <= d.Start || d.End > 100000 || d.End-d.Start != utf8.RuneCountInString(d.Quote) || d.End-d.Start > 32 || i > 0 && d.Start < s.Denials[i-1].End {
			return false
		}
		m := deniedRole.FindStringSubmatch("“" + d.Quote + "”")
		if m == nil || m[1] != d.Quote || m[2] != d.Topic {
			return false
		}
		if !current {
			h[roleKey(d.Topic)] = denialPoint{ref: DraftRef{Version: s.Version, Index: i}, number: s.Number}
		}
	}
	if current || s.TracesClipped || s.DenialsClipped || len(h) == 0 {
		return true
	}
	resolved := map[string]string{}
	for _, event := range s.Traces {
		if event.Kind != "role" {
			continue
		}
		key := roleKey(event.Topic)
		prev, ok := h[key]
		if !ok || prev.ref.Version == s.Version && s.Denials[prev.ref.Index].End > event.Start {
			continue
		}
		name := n.resolve(event.Actor)
		if old, seen := resolved[key]; seen && old != name {
			resolved[key] = ""
		} else {
			resolved[key] = name
		}
	}
	for key, name := range resolved {
		if name != "" {
			delete(h, key)
		}
	}
	return true
}

func (h denialHistory) refs(query, task string, latest int) ([]DraftRef, bool) {
	if len(h) == 0 {
		return nil, false
	}
	focus := map[string]bool{}
	for _, role := range roleWords.FindAllString(query+" "+task, -1) {
		focus[roleKey(role)] = true
	}
	var keys []string
	for k, item := range h {
		if focus[k] || item.number == latest {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		x, y := keys[i], keys[j]
		if focus[x] != focus[y] {
			return focus[x]
		}
		a, b := h[x], h[y]
		if a.number != b.number {
			return a.number > b.number
		}
		return a.ref.Index > b.ref.Index
	})
	var refs []DraftRef
	for _, k := range keys[:min(2, len(keys))] {
		refs = append(refs, h[k].ref)
	}
	return refs, len(keys) > 2
}
