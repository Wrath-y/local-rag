package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 名单只帮助定位正文中共同出现的人名。人物设想、别名或章节摘要本身
// 不生成关系。共现只作原文线索，不向下一跳扩散，也不参与身份冲突判定。
const Mention = "同段出现"

var castName = regexp.MustCompile(`(?:^|[，、；：,;\n])\s*([\p{Han}·]{2,6})[（(]`)

func includeCast(cast string, known names) {
	for _, line := range strings.Split(cast, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "角色：") {
			continue
		}
		for _, m := range castName.FindAllStringSubmatch(line, 24) {
			if _, exists := known[m[1]]; !exists {
				known.add(m[1], m[1])
			}
		}
	}
}

func mentions(body string, known names, links []Evidence) ([]Evidence, bool) {
	if len(known) < 2 {
		return links, false
	}
	type match struct {
		name       string
		start, end int
	}
	type pairKey struct{ a, b string }
	key := func(a, b string) pairKey {
		a, b = known.resolve(a), known.resolve(b)
		if a > b {
			a, b = b, a
		}
		return pairKey{a, b}
	}
	covered := map[pairKey]bool{}
	for _, e := range links {
		covered[key(e.From, e.To)] = true
	}
	labels, clipped := known.labels()
	start, count := 0, 0
	for _, line := range strings.Split(body, "\n") {
		base := start
		start += utf8.RuneCountInString(line) + 1
		var present []match
		for _, name := range labels {
			pos := strings.Index(line, name)
			if pos < 0 {
				continue
			}
			present = append(present, match{name, pos, pos + len(name)})
		}
		if len(present) < 2 {
			continue
		}
		sort.SliceStable(present, func(i, j int) bool {
			if present[i].start == present[j].start {
				return present[i].end > present[j].end
			}
			return present[i].start < present[j].start
		})
		kept := present[:0]
		for _, m := range present {
			if len(kept) == 0 || kept[len(kept)-1].end <= m.start {
				kept = append(kept, m)
			}
		}
		for i := 1; i < len(kept); i++ {
			a, b := kept[i-1], kept[i]
			k := key(a.name, b.name)
			if k.a == k.b || covered[k] {
				continue
			}
			if count >= 4 || len(links) >= MaxSourceLinks {
				return links, true
			}
			left := utf8.RuneCountInString(line[:a.start])
			right := left + utf8.RuneCountInString(line[a.start:b.end])
			if right-left > 120 {
				continue
			}
			text := []rune(line)
			left = max(0, left-10)
			right = min(len(text), right+20)
			for left < right && unicode.IsSpace(text[left]) {
				left++
			}
			for left < right && unicode.IsSpace(text[right-1]) {
				right--
			}
			links = append(links, Evidence{Link: Link{a.name, Mention, b.name}, Quote: string(text[left:right]), Start: base + left, End: base + right})
			covered[k] = true
			count++
		}
	}
	return links, clipped
}
