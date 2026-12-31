package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type SceneCue struct {
	Label string `json:"label"`
	Quote string `json:"quote"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

var genericPerson = regexp.MustCompile("男人|女人|顾客|客人|食客|来客|访客")
var approachesDoor = regexp.MustCompile("(?:他|她)(?:没有多说|没再说话|不再说话|沉默片刻)?[，,]?(?:转身)?(?:走向|走到|迈向)(?:了)?门口")
var closesDoor = regexp.MustCompile("(?:门被(?:轻轻|缓缓|慢慢)?带上|门(?:在身后)?(?:被)?(?:轻轻|缓缓|慢慢)?关上|门(?:被)?(?:轻轻|缓缓|慢慢)?合上)")
var visitorMotion = regexp.MustCompile("^(?:男人|女人|顾客|客人|食客|来客|访客)(?:没有动|没动|仍在|还在|站在|坐在|拿出|掏出|看向|抬眼|抬头|开口|点头|摇头)")
var breaksScene = regexp.MustCompile("次日|第二天|翌日|天亮|后来|过了(?:一|两|几|半|数)|当天晚上|重新进|再次进|折返回|返回|回到|走进|进了门|再次走|另一(?:个|位|名)|两个(?:男人|女人|客人)|两(?:名|位)(?:男人|女人|客人)|梦见|假如|如果|可能|据说|以为|似乎|不曾|并未|没有离开|没走|不走|[？?]")

const sceneWindow = 500

func sceneCues(body string) ([]SceneCue, []SceneCue, bool) {
	rs := []rune(body)
	exits, visitors := []SceneCue{}, []SceneCue{}
	offset := max(0, len(rs)-sceneWindow)
	tailWindow := string(rs[offset:])
	headWindow := string(rs[:min(len(rs), 441)])
	// Last adjacent paragraph pair only. The pronoun is a possible reference,
	// and the result must never be promoted to a named identity.
	for _, m := range genericPerson.FindAllStringIndex(tailWindow, -1) {
		start := offset + utf8.RuneCountInString(tailWindow[:m[0]])
		// Only an unambiguous paragraph-initial label, never a substring of
		// another name or quoted speech. The source paragraph may be indented.
		lineStart := strings.LastIndex(tailWindow[:m[0]], "\n") + 1
		if start > 0 && lineStart == 0 && offset > 0 || strings.TrimSpace(tailWindow[lineStart:m[0]]) != "" {
			continue
		}
		tail := tailWindow[m[0]:]
		boundary := strings.Index(tail, "\n\n")
		if boundary < 0 {
			continue
		}
		head := tail[:boundary]
		after := tail[boundary+2:]
		end := strings.Index(after, "\n\n")
		if end < 0 {
			end = len(after)
		}
		paragraph := after[:end]
		all := head + "\n\n" + paragraph
		if utf8.RuneCountInString(all) > 300 || strings.ContainsAny(all, "“”「」『』\"") || breaksScene.MatchString(all) || len(genericPerson.FindAllStringIndex(all, 2)) != 1 || !approachesDoor.MatchString(paragraph) || !closesDoor.MatchString(paragraph) || breaksScene.MatchString(after[end:]) {
			continue
		}
		exits = append(exits, SceneCue{Label: tailWindow[m[0]:m[1]], Quote: all, Start: start, End: start + utf8.RuneCountInString(all)})
	}
	narratedLines([]rune(headWindow), func(line string, start, end int) {
		if start > 300 || !visitorMotion.MatchString(line) || breaksScene.MatchString(line) || breaksScene.MatchString(string(rs[:start])) {
			return
		}
		if start > 0 && !strings.ContainsRune("。！？；\n", rs[start-1]) {
			return
		}
		visitors = append(visitors, SceneCue{Label: genericPerson.FindString(line), Quote: line, Start: start, End: end})
	})
	clipped := len(exits) > 2 || len(visitors) > 2
	if len(exits) > 2 {
		exits = exits[:2]
	}
	if len(visitors) > 2 {
		visitors = visitors[:2]
	}
	return exits, visitors, clipped
}
func validSceneCues(s DraftSource) bool {
	if len(s.SceneExits) > 2 || len(s.SceneVisitors) > 2 || s.SceneClipped && !s.Truncated {
		return false
	}
	for i, list := range [][]SceneCue{s.SceneExits, s.SceneVisitors} {
		for _, x := range list {
			limit := 140
			if i == 0 {
				limit = 300
			}
			if x.Label == "" || x.Start < 0 || x.End <= x.Start || x.End > 100000 || x.End-x.Start > limit || x.End-x.Start != utf8.RuneCountInString(x.Quote) || !strings.HasPrefix(x.Quote, x.Label) {
				return false
			}
			a, b, c := sceneCues(x.Quote)
			if c {
				return false
			}
			if i == 0 && (len(a) != 1 || a[0].Label != x.Label || a[0].Quote != x.Quote) {
				return false
			}
			if i == 1 && (len(b) != 1 || b[0].Label != x.Label || b[0].Quote != x.Quote) {
				return false
			}
		}
	}
	return true
}
func compareSceneCues(prev, now DraftSource) []Conflict {
	if prev.SceneClipped || now.SceneClipped {
		return nil
	}
	var out []Conflict
	for i, a := range prev.SceneExits {
		for j, b := range now.SceneVisitors {
			if a.Label == b.Label {
				out = append(out, Conflict{Previous: DraftRef{Version: prev.Version, Index: i}, Current: DraftRef{Version: now.Version, Index: j}})
				break
			}
		}
		if len(out) == 2 {
			break
		}
	}
	return out
}
