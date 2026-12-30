package storygraph

import (
	"regexp"
	"sort"
	"unicode/utf8"
)

// Only short, repeated narrative mannerisms are eligible. Never propose
// avoiding character names, plot vocabulary, or a speaker's catchphrase.
var habitualProse = regexp.MustCompile("不容置疑|毋庸置疑|干脆利落|毫不犹豫|毫无征兆|没有丝毫|丝毫没有|带着一种|不由自主|情不自禁|下意识地|不动声色|呼吸停滞|心头一紧|倒吸一口|深吸一口|瞳孔骤然收缩|嘴角微微|死死盯着|微微皱眉|缓缓开口|意味深长|若有所思|紧紧攥着|目光|语气|眼神|神色|声音|视线|一丝|仿佛|似乎|微微|缓缓|猛地|低声|沉声|冷冷|点了点头|摇了摇头|沉默了片刻")

const maxStyles = 8
const maxPositions = 12

type StyleUse struct {
	Word      string `json:"word"`
	Positions []int  `json:"positions"`
}

type StyleRepeat struct {
	Word  string     `json:"word"`
	Count int        `json:"count"`
	Refs  []DraftRef `json:"refs"`
}

func styleUses(text string) []StyleUse {
	if !habitualProse.MatchString(text) {
		return nil
	}
	byWord := map[string][]int{}
	narratedLines([]rune(text), func(line string, start, _ int) {
		for _, m := range habitualProse.FindAllStringIndex(line, -1) {
			word := line[m[0]:m[1]]
			if len(byWord[word]) < maxPositions {
				byWord[word] = append(byWord[word], start+utf8.RuneCountInString(line[:m[0]]))
			}
		}
	})
	var result []StyleUse
	for word, p := range byWord {
		result = append(result, StyleUse{word, p})
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if len(a.Positions) != len(b.Positions) {
			return len(a.Positions) > len(b.Positions)
		}
		return a.Positions[0] < b.Positions[0]
	})
	return result[:min(maxStyles, len(result))]
}

func validStyleUses(items []StyleUse) bool {
	if len(items) > maxStyles {
		return false
	}
	seen := map[string]bool{}
	for _, item := range items {
		if item.Word == "" || seen[item.Word] || habitualProse.FindString(item.Word) != item.Word || len(item.Positions) == 0 || len(item.Positions) > maxPositions {
			return false
		}
		seen[item.Word] = true
		next, width := 0, utf8.RuneCountInString(item.Word)
		for _, pos := range item.Positions {
			if pos < next || pos > 100000-width {
				return false
			}
			next = pos + width
		}
	}
	return true
}

// Limit both the observation window and the amount of advice. A chapter can
// contribute many instances but cannot on its own cause a cross-chapter cue.
type styleWindow []DraftSource

func (h *styleWindow) push(s DraftSource) {
	if len(*h) == 4 {
		*h = (*h)[1:]
	}
	*h = append(*h, DraftSource{Number: s.Number, Version: s.Version, StyleUses: s.StyleUses})
}
func (h styleWindow) repeats() []StyleRepeat {
	if len(h) < 2 {
		return nil
	}
	phrases := map[string]StyleRepeat{}
	for _, s := range h {
		if h[len(h)-1].Number-s.Number >= 4 {
			continue
		}
		for i, p := range s.StyleUses {
			row := phrases[p.Word]
			row.Word = p.Word
			row.Count += len(p.Positions)
			row.Refs = append(row.Refs, DraftRef{Version: s.Version, Index: i})
			phrases[p.Word] = row
		}
	}
	score := func(p StyleRepeat) int { return p.Count*utf8.RuneCountInString(p.Word) + 2*len(p.Refs) }
	var out []StyleRepeat
	for _, v := range phrases {
		minCount := 6
		if utf8.RuneCountInString(v.Word) >= 4 {
			minCount = 3
		}
		if len(v.Refs) >= 2 && v.Count >= minCount {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := score(out[i]), score(out[j])
		if a != b {
			return a > b
		}
		return out[i].Word < out[j].Word
	})
	return out[:min(2, len(out))]
}
