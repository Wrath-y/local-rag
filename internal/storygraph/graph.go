// Package storygraph selects a bounded neighbourhood from explicit links.
// It never generates new edges by transitivity. A backwards walk still
// cites the original subject and object in their original order.
package storygraph

import (
	"context"
	"sort"
	"strings"
	"unicode/utf8"
)

const Capability = "story_relations_v1"
const ContinuityCapability = "story_continuity_v1"
const MaxResults = 32

type Name struct {
	Canonical string   `json:"canonical"`
	Aliases   []string `json:"aliases,omitempty"`
}

type Link struct {
	From string `json:"from"`
	Type string `json:"type"`
	To   string `json:"to"`
}
type Ref struct {
	EdgeID string `json:"edge_id,omitempty"`
	NodeID string `json:"node_id,omitempty"`
	Hop    int    `json:"hop"`
}
type arc struct {
	Link
	scene  bool
	ref    Ref
	number int
}

type names map[string]string

// Ambiguous aliases are never silently joined.
func (n names) add(label, canonical string) {
	label, canonical = strings.TrimSpace(label), strings.TrimSpace(canonical)
	if label == "" || canonical == "" {
		return
	}
	if old, ok := n[label]; ok && old != canonical {
		n[label] = ""
		return
	}
	n[label] = canonical
}
func (n names) register(c Name) {
	canonical := strings.TrimSpace(c.Canonical)
	if n[canonical] == canonical && canonical != "" {
		// Two different confirmed cards have the same display name. A
		// name-only traversal cannot prove which of them an alias denotes.
		for name, owner := range n {
			if owner == canonical {
				n[name] = ""
			}
		}
	}
	n.add(c.Canonical, c.Canonical)
	for _, a := range c.Aliases {
		if n[canonical] == "" {
			n[strings.TrimSpace(a)] = ""
			continue
		}
		n.add(a, canonical)
	}
}
func (n names) resolve(label string) string {
	label = strings.TrimSpace(label)
	if v, ok := n[label]; ok {
		return v
	}
	return label
}

type pick struct{ index, hop int }
type graph struct {
	names names
	arcs  []arc
}

func (g *graph) add(a arc) {
	a.From = g.names.resolve(a.From)
	a.To = g.names.resolve(a.To)
	if a.From != "" && a.To != "" && a.Type != "" && a.From != a.To {
		g.arcs = append(g.arcs, a)
	}
}

// 给本次明确提及的人物优先权，再使用检索候选。按层遍历原始边的
// 正反两个方向，避免双方都是检索种子时零跳路径挤走关系。
func (g *graph) selectLinks(ctx context.Context, query string, seeds []string, depth, limit int, latest bool) ([]pick, bool, error) {
	if depth == 0 || limit == 0 || len(g.arcs) == 0 {
		return nil, false, nil
	}
	focus := map[string]bool{}
	for word, canonical := range g.names {
		if canonical != "" && g.names.resolve(canonical) != "" && utf8.RuneCountInString(word) > 1 && strings.Contains(query, word) {
			focus[canonical] = true
		}
	}
	for i, a := range g.arcs {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		for _, s := range []string{a.From, a.To} {
			if utf8.RuneCountInString(s) >= 2 && strings.Contains(query, s) {
				focus[s] = true
			}
		}
	}
	if len(focus) == 0 {
		for _, name := range seeds {
			if root := g.names.resolve(name); root != "" {
				focus[root] = true
			}
		}
	}
	if len(focus) == 0 && latest {
		for i := len(g.arcs) - 1; i >= 0 && len(focus) < 3; i-- {
			if g.arcs[i].From != "" {
				focus[g.arcs[i].From] = true
			}
		}
	}
	return g.selectFocused(ctx, query, focus, depth, limit)
}

func (g *graph) selectFocused(ctx context.Context, query string, focus map[string]bool, depth, limit int) ([]pick, bool, error) {
	visited := map[string]bool{}
	for s := range focus {
		visited[s] = true
	}
	seen := map[Link]bool{}
	via := map[string]int{}
	parent := map[int]int{}
	desired := map[string]bool{}
	for _, a := range g.arcs {
		if _, ok := desired[a.Type]; !ok {
			desired[a.Type] = asksFor(query, a.Type)
		}
	}
	emitted := []pick{}
	var mentions, scenes []pick
	for hop := 1; hop <= depth && len(focus) > 0; hop++ {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		ids := []int{}
		for i, a := range g.arcs {
			if a.From != "" && !seen[a.Link] && (focus[a.From] || focus[a.To]) {
				ids = append(ids, i)
			}
		}
		sort.SliceStable(ids, func(i, j int) bool {
			l, r := g.arcs[ids[i]], g.arcs[ids[j]]
			if (l.Type == Mention) != (r.Type == Mention) {
				return l.Type != Mention
			}
			bothL, bothR := focus[l.From] && focus[l.To], focus[r.From] && focus[r.To]
			if bothL != bothR {
				return bothL
			}
			if desired[l.Type] != desired[r.Type] {
				return desired[l.Type]
			}
			return l.number > r.number
		})
		next := map[string]bool{}
		for _, i := range ids {
			a := g.arcs[i]
			if seen[a.Link] {
				continue
			}
			seen[a.Link] = true
			// Weak co-occurrences cannot crowd a second explicit hop out of
			// a small context or lead to another person.
			if a.Type == Mention {
				mentions = append(mentions, pick{i, hop})
				continue
			}
			if a.scene {
				scenes = append(scenes, pick{i, hop})
				continue
			}
			if hop > 1 {
				node := a.From
				if !focus[node] {
					node = a.To
				}
				parent[i] = via[node]
			}
			emitted = append(emitted, pick{i, hop})
			for _, s := range []string{a.From, a.To} {
				if !visited[s] {
					via[s] = i
					next[s] = true
					visited[s] = true
				}
			}
		}
		focus = next
	}
	// A sought second hop can be more important than a large first ring.
	// Keep the path leading to it and never emit an unsupported shortcut.
	ordered := make([]pick, 0, min(limit, len(emitted)))
	included := map[int]bool{}
	var put func(pick)
	put = func(p pick) {
		if included[p.index] || len(ordered) >= limit {
			return
		}
		if prev, ok := parent[p.index]; ok {
			put(pick{prev, p.hop - 1})
		}
		if len(ordered) < limit {
			ordered = append(ordered, p)
			included[p.index] = true
		}
	}
	for _, p := range emitted {
		if desired[g.arcs[p.index].Type] {
			put(p)
		}
		if len(ordered) == limit {
			break
		}
	}
	for _, group := range [][]pick{emitted, scenes, mentions} {
		for _, p := range group {
			if len(ordered) == limit {
				break
			}
			put(p)
		}
	}
	return ordered, len(ordered) < len(emitted)+len(scenes)+len(mentions), nil
}

// Synonyms only affect ranking. Keep the original predicate and orientation.
func asksFor(query, kind string) bool {
	if kind == "" {
		return false
	}
	if strings.Contains(query, kind) {
		return true
	}
	switch kind {
	case "师承", "师父", "师傅", "师尊", "拜师", "拜…为师", "唯一师父":
		return containsWord(query, []string{"师父", "师傅", "师尊", "师承", "拜师", "授业", "师徒", "恩师"})
	case "弟子", "徒弟", "收…为徒":
		return containsWord(query, []string{"徒弟", "弟子", "收徒", "师徒", "徒儿"})
	case "结盟", "盟友", "同盟", "决裂", "解除同盟", "反目":
		return containsWord(query, []string{"结盟", "盟友", "同盟", "决裂", "反目"})
	}
	if rescue(kind) {
		return containsWord(query, []string{"救下", "救过", "救了", "救出", "救命", "救助", "施救", "救谁", "恩人"})
	}
	return false
}
