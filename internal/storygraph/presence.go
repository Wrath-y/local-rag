package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type Presence struct {
	Actor string `json:"actor"`
	Place string `json:"place"`
	Kind  string `json:"kind"`
	Quote string `json:"quote"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

const maxPresence = 8
const locationWord = "(?:面馆|客栈|酒楼|店铺|铺子|店里|屋里|屋内|院里|院内|房间|书房|船舱|码头|渡口|柜台|大厅)"

var leavePresence = regexp.MustCompile("^(?:离开(?:了)?|走出(?:了)?|出了|走出了|退出(?:了)?|离开了)(" + locationWord + ")(?:$|[，,])")
var insidePresence = regexp.MustCompile("^(?:在|坐在|站在|待在|回到|走进|进入|踏进)(?:了)?(" + locationWord + ")(?:里|内|中)?(?:[，,]|$|坐|站|等|吃|喝|看|说|写|坐下|站定)")
var presentVerbs = regexp.MustCompile("^(?:在|坐在|站在|待在)")
var arrivedVerbs = regexp.MustCompile("^(?:回到|走进|进入|踏进)")
var negPresence = regexp.MustCompile("没有|没|不曾|未曾|并未|从未|不会|尚未|打算|准备|计划|想要|如果|假如|也许|似乎|据说|听说|回忆|当年|从前|曾经|可能|阻止|等到|以后|明天|[？?]")

func presenceUses(body string, n names) ([]Presence, bool) {
	labels, cut := n.labels()
	var out []Presence
	rs := []rune(body)
	narratedLines(rs, func(line string, start, end int) {
		if len(out) > maxPresence || negPresence.MatchString(line) {
			return
		}
		actor := namedPrefix(line, labels)
		if actor == "" {
			return
		}
		rest := line[len(actor):]
		kind := ""
		var loc []string
		if m := leavePresence.FindStringSubmatch(rest); m != nil {
			kind = "leave"
			loc = m
		}
		if m := insidePresence.FindStringSubmatch(rest); m != nil {
			if arrivedVerbs.MatchString(rest) {
				kind = "return"
			} else if presentVerbs.MatchString(rest) {
				kind = "present"
			}
			loc = m
		}
		if kind == "" || len(loc) < 2 {
			return
		}
		head, tail := start <= 300, start >= len(rs)-300
		// A return near the previous ending settles that departure too.
		if kind == "leave" && !tail || kind == "present" && !head || kind == "return" && !head && !tail {
			return
		}
		out = append(out, Presence{Actor: actor, Place: loc[1], Kind: kind, Quote: line, Start: start, End: end})
	})
	if len(out) > maxPresence {
		return out[:maxPresence], true
	}
	return out, cut
}
func validPresenceSource(s DraftSource, n names) bool {
	if len(s.Presence) > maxPresence || s.PresenceClipped && !s.Truncated {
		return false
	}
	last := -1
	for _, p := range s.Presence {
		if p.Start < last || p.Start < 0 || p.End <= p.Start || p.End > 100000 || p.End-p.Start > 140 || p.End-p.Start != utf8.RuneCountInString(p.Quote) || n[p.Actor] == "" || !strings.HasPrefix(p.Quote, p.Actor) || !strings.Contains(p.Quote, p.Place) {
			return false
		}
		// Reparse cached projections to reject fabricated kind, actor and location.
		found, _ := presenceUses(p.Quote, n)
		if len(found) != 1 || found[0].Actor != p.Actor || found[0].Place != p.Place || found[0].Kind != p.Kind {
			return false
		}
		last = p.End
	}
	return true
}
func presenceConflicts(prior, cur DraftSource, n names) []Conflict {
	if prior.PresenceClipped || cur.PresenceClipped {
		return nil
	}
	var out []Conflict
	used := map[string]bool{}
	for i, p := range prior.Presence {
		if p.Kind != "leave" {
			continue
		}
		who := n.resolve(p.Actor)
		if who == "" || used[who] {
			continue
		}
		for j := i + 1; j < len(prior.Presence); j++ {
			q := prior.Presence[j]
			if n.resolve(q.Actor) == who && q.Place == p.Place && q.Start > p.Start {
				who = ""
				break
			}
		}
		if who == "" {
			continue
		}
		for j, q := range cur.Presence {
			if q.Start > 300 || n.resolve(q.Actor) != who || q.Place != p.Place {
				continue
			}
			// A return before the appearance is an explicit bridge.
			if q.Kind == "return" || q.Kind == "leave" {
				break
			}
			if q.Kind == "present" && q.Place == p.Place {
				out = append(out, Conflict{Previous: DraftRef{Version: prior.Version, Index: i}, Current: DraftRef{Version: cur.Version, Index: j}})
				used[who] = true
				break
			}
		}
		if len(out) == 2 {
			break
		}
	}
	return out
}
