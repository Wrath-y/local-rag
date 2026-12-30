package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ItemUse is a literal handling event. A witness or a nearby name does not
// establish ownership. A recipient must be named directly after a transfer.
type ItemUse struct {
	Item     string `json:"item"`
	Action   string `json:"action"`
	Actor    string `json:"actor,omitempty"`
	Receiver string `json:"receiver,omitempty"`
	Quote    string `json:"quote"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
}

const MaxItems = 4

var (
	itemName = regexp.MustCompile(`(?:[两三四五六七八九十双][把盏张本枚件封支册块柄只副串颗])?(?:红|白|黑|蓝|青|金|银|铜|铁|玉|木|石|旧|新)?(?:钥匙|账本|账簿|账册|契纸|契约|印章|令牌|玉佩|铜钱|银票|欠条|借据|票据|收据|船票|车票|封信|信封|密信|药瓶|盒子|箱子|灯笼|长剑|短刀|手机|钱包|手枪|戒指|U盘|证件|照片|公章|地图|图纸|两把锁|锁具|铜锁|铁锁|木锁|印信)`)
	give     = regexp.MustCompile(`(?:交给|转交给|递给|递还给|还给|交还给|借给|塞给|送给|抛给|扔给)`)
	take     = regexp.MustCompile(`收下|收好|收起|拿到|拿走|带走|拿起|接过|取回|接到|捡起|抢走|夺走|收进|揣进|装进|放进|攥紧|握住|取出|掏出`)
	misuse   = regexp.MustCompile("从未|没有|还没|未能|并未|不曾|不肯|拒绝|打算|试图|似乎|本想|差点|险些|假如|如果|也许|不能|可能|正要|想要|打算|据说|传闻|听说|准备|决定|将要|劝他|劝她|阻止|梦里|梦中|曾经|当年|年前|回忆")
)

func namedPrefix(s string, labels []string) string {
	best := ""
	for _, label := range labels {
		if len(label) > len(best) && strings.HasPrefix(s, label) {
			best = label
		}
	}
	return best
}
func handling(line string, labels []string) []ItemUse {
	if misuse.MatchString(line) || pendingAction(line) || strings.ContainsAny(line, "？?") {
		return nil
	}
	var out []ItemUse
	actor := namedPrefix(line, labels)
	if actor != "" && strings.HasPrefix(line[len(actor):], "的") {
		actor = ""
	}
	// Use the same actor across a short introductory clause only if there
	// is no intervening personal name, pronoun or subject-changing verb.
	for _, where := range itemName.FindAllStringIndex(line, 6) {
		left, right := line[:where[0]], line[where[1]:]
		owner := actor
		if owner != "" && strings.HasPrefix(left, owner) {
			rest := left[len(owner):]
			if strings.ContainsAny(rest, "他她我你被与和跟让由替") {
				owner = ""
			}
			for _, label := range labels {
				if strings.Contains(rest, label) {
					owner = ""
					break
				}
			}
		} else {
			owner = ""
		}
		before := left
		if i := strings.LastIndexAny(before, "，,"); i >= 0 {
			_, width := utf8.DecodeRuneInString(before[i:])
			before = before[i+width:]
		}
		after, _, _ := strings.Cut(right, "，")
		after, _, _ = strings.Cut(after, ",")
		if strings.ContainsAny(before, "未不没想") || strings.ContainsAny(after, "未不没想") {
			continue
		}
		entry := ItemUse{Item: line[where[0]:where[1]], Actor: owner, Quote: line}
		if pos := give.FindStringIndex(after); pos != nil && pos[0] <= 12 && strings.ContainsAny(before, "把将") {
			entry.Action = after[pos[0]:pos[1]]
			to := strings.TrimPrefix(after[pos[1]:], "了")
			entry.Receiver = namedPrefix(to, labels)
			if entry.Receiver == "" || !recipientEnd.MatchString(to[len(entry.Receiver):]) {
				continue
			}
		} else if pos := take.FindStringIndex(before); pos != nil && len(before)-pos[1] <= 12 {
			entry.Action = before[pos[0]:pos[1]]
		} else if pos := take.FindStringIndex(after); pos != nil && (pos[0] == 0 || strings.ContainsAny(before, "把将") && pos[0] <= 42) {
			entry.Action = after[pos[0]:pos[1]]
		} else {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func itemUses(text string, n names) ([]ItemUse, bool) {
	if !itemName.MatchString(text) {
		return nil, false
	}
	labels, _ := n.labels()
	var items []ItemUse
	body := []rune(text)
	narratedLines(body, func(line string, left, right int) {
		for _, use := range handling(line, labels) {
			if use.Receiver != "" {
				_, after, _ := strings.Cut(line, use.Action)
				if declinedTransfer(strings.TrimPrefix(strings.TrimPrefix(after, "了"), use.Receiver), use.Receiver, n) || declinedNext(body, right, use.Receiver, n) {
					continue
				}
			}
			use.Start, use.End = left, right
			items = append(items, use)
		}
	})
	if len(items) > MaxItems {
		return items[len(items)-MaxItems:], true
	}
	return items, false
}

// A name prefix in "交给柳泉的侄子" doesn't identify the receiver.
var recipientEnd = regexp.MustCompile("^(?:手里|手中|保管|带走|收好|之后|后)?$")

// Shared quote and offset handling. Never promote the characters' dialogue
// or a question into a record of a completed handoff.
func narratedLines(rs []rune, visit func(string, int, int)) {
	start, depth := 0, 0
	for i := 0; i <= len(rs); i++ {
		ch := '。'
		if i < len(rs) {
			ch = rs[i]
		}
		switch ch {
		case '“', '‘', '「', '『':
			depth++
			start = i + 1
			continue
		case '”', '’', '」', '』':
			if depth > 0 {
				depth--
			}
			start = i + 1
			continue
		case '"':
			depth = 1 - min(1, depth)
			start = i + 1
			continue
		}
		if depth != 0 || !strings.ContainsRune("。！？；：.!?;:\n\r", ch) {
			continue
		}
		left, right := start, i
		start = i + 1
		if right-left > 140 || ch == '?' || ch == '？' {
			continue
		}
		for left < right && unicode.IsSpace(rs[left]) {
			left++
		}
		for right > left && unicode.IsSpace(rs[right-1]) {
			right--
		}
		if left < right {
			visit(string(rs[left:right]), left, right)
		}
	}
}

func validItem(f ItemUse) bool {
	return f.Start >= 0 && f.End > f.Start && f.End <= 100000 && f.End-f.Start == utf8.RuneCountInString(f.Quote) && f.End-f.Start <= 140 &&
		f.Item != "" && f.Action != "" && strings.Contains(f.Quote, f.Item) && strings.Contains(f.Quote, f.Action) && strings.Contains(f.Quote, f.Actor) && strings.Contains(f.Quote, f.Receiver)
}

type itemPoint struct {
	ref    DraftRef
	owner  string
	number int
}
type itemTrail map[string]itemPoint

func (trail itemTrail) add(source DraftSource, n names, check bool, out *DraftResult) bool {
	used := map[string]bool{}
	for i, item := range source.Items {
		if !validItem(item) {
			return false
		}
		ref := DraftRef{Version: source.Version, Index: i}
		if check {
			prior, exists := trail[item.Item]
			actor := n.resolve(item.Actor)
			if !used[item.Item] && !source.ItemsClipped && exists && prior.number+1 == source.Number && prior.owner != "" && actor != "" && actor != prior.owner &&
				item.Action != "接过" && item.Action != "收到" && item.Action != "接到" && item.Action != "收下" && len(out.ItemChanges) < 2 {
				out.ItemChanges = append(out.ItemChanges, Conflict{Previous: prior.ref, Current: ref})
			}
			used[item.Item] = true
			continue
		}
		holder := item.Receiver
		if holder == "" {
			holder = item.Actor
		}
		trail[item.Item] = itemPoint{ref: ref, owner: n.resolve(holder), number: source.Number}
	}
	return true
}
func (trail itemTrail) selectRefs(query string, latest int) []DraftRef {
	var keys []string
	for item, p := range trail {
		if strings.Contains(query, item) || p.number == latest {
			keys = append(keys, item)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if strings.Contains(query, a) != strings.Contains(query, b) {
			return strings.Contains(query, a)
		}
		if trail[a].number != trail[b].number {
			return trail[a].number > trail[b].number
		}
		return trail[a].ref.Index > trail[b].ref.Index
	})
	var out []DraftRef
	for _, k := range keys[:min(3, len(keys))] {
		out = append(out, trail[k].ref)
	}
	return out
}
