package storygraph

import (
	"context"
	"encoding/json"
	"github.com/Wrath-y/local-rag/internal/graphquery"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Wrath-y/local-rag/internal/graphsnapshot"
	"github.com/Wrath-y/local-rag/internal/metadatafilter"
)

// 所有输入来自同一只读快照。先按与检索相同的元数据过滤，再创建
// 邻接关系。返回可回查的标识，避免复制未裁剪的长篇原文。
type Reader interface {
	StoryNodes(context.Context, func(graphsnapshot.Node)) error
	StoryEdges(context.Context, []string, func(graphsnapshot.Edge) bool) error
}
type Published struct {
	Refs      []Ref `json:"refs"`
	Truncated bool  `json:"truncated"`
}

// Materialized fact graphs can also use entity nodes for places, jobs and
// status values. Keep those facts searchable without treating them as people.
func statePredicate(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "role", "life_status", "location", "position", "age", "gender", "occupation", "health", "identity", "status", "name", "身份", "职位", "生存状态", "位置", "地点", "所在地", "住所", "住址", "年龄", "性别", "职业", "状态", "伤势", "名字", "姓名":
		return true
	}
	return false
}

func SelectPublished(ctx context.Context, r Reader, filter metadatafilter.Filter, query string, seeds []string, depth, limit int) (Published, error) {
	out := Published{Refs: []Ref{}}
	if depth == 0 || limit == 0 {
		return out, nil
	}
	g := graph{names: names{}}
	labels := map[string]string{}
	cards := []arc{}
	byCard := map[string]Link{}
	err := r.StoryNodes(ctx, func(n graphsnapshot.Node) {
		switch n.Type {
		case "author_constraint", "world_rule", "chapter", "chapter_summary", "source_excerpt", "location", "event", "foreshadow", "fact":
			return
		}
		p := filter.MatchingProperties(n.Properties)
		if p["confirmation"] != "confirmed" {
			return
		}
		data, _ := p["data"].(map[string]any)
		if n.Type == "relationship" {
			a, _ := data["subject"].(string)
			b, _ := data["target"].(string)
			kind, _ := data["relation"].(string)
			if a != "" && b != "" && kind != "" {
				link := Link{a, kind, b}
				cards = append(cards, arc{Link: link, ref: Ref{NodeID: n.ID}})
				byCard[n.ID] = link
			}
			return
		}
		label := strings.TrimSpace(n.Label)
		if label == "" {
			return
		}
		labels[n.ID] = label
		if n.Type == "character" {
			c := Name{Canonical: label}
			if aliases, ok := data["aliases"].([]any); ok {
				for _, v := range aliases {
					if a, ok := v.(string); ok {
						c.Aliases = append(c.Aliases, a)
					}
				}
			}
			g.names.register(c)
		}
	})
	if err != nil {
		return out, err
	}

	roots := map[string]bool{}
	ambiguous := false
	consider := func(label string) {
		if utf8.RuneCountInString(label) < 2 || !strings.Contains(query, label) {
			return
		}
		value := g.names.resolve(label)
		if value == "" {
			ambiguous = true
			return
		}
		roots[value] = true
	}
	for alias := range g.names {
		consider(alias)
	}
	for _, card := range cards {
		consider(card.From)
		consider(card.To)
	}
	byName := map[string][]string{}
	for id, label := range labels {
		consider(label)
		value := g.names.resolve(label)
		if value != "" {
			byName[value] = append(byName[value], id)
		}
	}
	if len(roots) == 0 && !ambiguous {
		for _, id := range seeds {
			if len(roots) >= 3 {
				break
			}
			if name := g.names.resolve(labels[id]); name != "" {
				roots[name] = true
			}
			if pair, ok := byCard[id]; ok {
				for _, label := range []string{pair.From, pair.To} {
					if name := g.names.resolve(label); name != "" && len(roots) < 3 {
						roots[name] = true
					}
				}
			}
		}
	}
	if len(roots) == 0 {
		return out, nil
	}

	// Expand only after validating the node and both endpoints of every edge.
	// A visible relationship card can supply a bridge even without an edge ID.
	visited, seen := map[string]bool{}, map[string]bool{}
	frontier := roots
	for hop := 1; hop <= depth && len(frontier) > 0; hop++ {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		ids := []string{}
		for name := range frontier {
			visited[name] = true
			ids = append(ids, byName[name]...)
		}
		sort.Strings(ids)
		next := map[string]bool{}
		discover := func(a, b string) {
			if a == "" || b == "" || a == b || !frontier[a] && !frontier[b] {
				return
			}
			if !visited[a] {
				next[a] = true
			}
			if !visited[b] {
				next[b] = true
			}
		}
		for _, card := range cards {
			discover(g.names.resolve(card.From), g.names.resolve(card.To))
		}
		err := r.StoryEdges(ctx, ids, func(e graphsnapshot.Edge) bool {
			if seen[e.ID] || e.RelationKind != "explicit" || statePredicate(e.Type) {
				return true
			}
			from, to := g.names.resolve(labels[e.From]), g.names.resolve(labels[e.To])
			if from == "" || to == "" || from == to || !frontier[from] && !frontier[to] {
				return true
			}
			properties := filter.MatchingProperties(e.Properties)
			if properties["confirmation"] != "confirmed" {
				return true
			}
			if len(seen) >= graphquery.MaxWorkItems {
				out.Truncated = true
				return false
			}
			seen[e.ID] = true
			raw, _ := properties["valid_from_order"].(json.Number)
			number, _ := raw.Int64()
			g.arcs = append(g.arcs, arc{Link: Link{from, e.Type, to}, ref: Ref{EdgeID: e.ID}, number: int(number)})
			discover(from, to)
			return true
		})
		if err != nil {
			return out, err
		}
		if out.Truncated {
			break
		}
		frontier = next
	}
	for _, card := range cards {
		g.add(card)
	}
	picks, truncated, err := g.selectFocused(ctx, query, roots, depth, limit)
	if err != nil {
		return out, err
	}
	out.Truncated = out.Truncated || truncated
	for _, item := range picks {
		ref := g.arcs[item.index].ref
		ref.Hop = item.hop
		out.Refs = append(out.Refs, ref)
	}
	return out, nil
}
