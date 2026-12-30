package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PledgeEvent records a future undertaking or a literal, completed action.
// The clock expression is quoted as-is. A chapter number is not elapsed time.
type PledgeEvent struct {
	Kind     string `json:"kind"`
	Actor    string `json:"actor"`
	Receiver string `json:"receiver"`
	Item     string `json:"item"`
	Action   string `json:"action"`
	Family   string `json:"family"`
	When     string `json:"when,omitempty"`
	Quote    string `json:"quote"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
}

type Pledge struct {
	Opened    DraftRef  `json:"opened"`
	Fulfilled *DraftRef `json:"fulfilled,omitempty"`
	Task      string    `json:"task,omitempty"`
	Uncertain bool      `json:"uncertain,omitempty"`
}

const maxPledges = 4
const pledgeTime = `(?:今晚|今夜|今早|明早|明晚|明天(?:一早|早上|晚上|中午)?|明日(?:一早|清晨|午时)?|明晨|后天|后日|下次|下月|月底|天亮前|入夜前|日落前|[一二三四五六七八九十两0-9]{1,3}(?:天|日|月)(?:后|之内|内))`
const pledgeVerb = `(还给|归还给|交还给|递还给|退还给|退给|交给|转交给|递给|送给|借给|付给|支付给)`
const pledgeTag = `(?:答应|承诺|保证|许诺|应允|立誓|发誓)`

var (
	prospective    = regexp.MustCompile(pledgeTag + `|明天|明日|明早|明晚|明晨|后天|后日|下次|下月|计划|约好|说好|打定主意|将会|将要|要把|会把|会将|本想|准备|打算|试图|企图|差点|想要|要求|嘱咐|吩咐`)
	pledgeObject   = `(?:把|将)(?:(?:那|这)(?:一)?(?:把|件|本|封|枚|张|串|只|份|柄|笔)?|手里[的]?|手中[的]?|整整)?(` + itemName.String() + "|" + moneySum + `)(?:亲手|当面)?` + pledgeVerb
	pledgeMade     = regexp.MustCompile(`^` + payName + `(?:郑重|当场|亲口|一口)?` + pledgeTag + `(?:了)?[，,]?(` + pledgeTime + `)?(?:一定|会|要|一定会|亲手|如数|亲自)?` + pledgeObject + payName + `$`)
	pledgeSaid     = regexp.MustCompile(`^` + payName + `(?:对|向)` + payName + `(?:低声说|说|保证|承诺|许诺)(?:道)?[：:]“我(?:` + pledgeTag + `[，,]?|一定)(` + pledgeTime + `)?(?:一定|会|要|一定会|亲自)?` + pledgeObject + `你[。！]”$`)
	pledgeDone     = regexp.MustCompile(`^` + payName + `(?:终于|当场|随即|亲手|亲自|立刻|已经|如约|依约|按约|履行了承诺，|兑现了承诺，|按约定|当面|果然)?(?:亲手|如数)?` + pledgeObject + `(?:了)?` + payName + `$`)
	pledgeDue      = regexp.MustCompile("兑现|履行|完成约定|按约归还|按约交还|如约归还|如约交还|如约交付")
	pledgeDeferred = regexp.MustCompile("没有|暂缓|没能|未|别|下章|以后|将要|如果|准备|打算|是否|想要|等到|可能|[？?]")
)

var fulfilledClause = strings.NewReplacer("履行了承诺，", "", "兑现了承诺，", "")

func pendingAction(line string) bool {
	if !prospective.MatchString(line) {
		return false
	}
	return !strings.Contains(line, "了承诺，") || prospective.MatchString(fulfilledClause.Replace(line))
}

func actionFamily(verb string) string {
	switch verb {
	case "还给", "归还给", "交还给", "递还给", "退还给", "退给":
		return "return"
	case "交给", "递给":
		return "deliver"
	case "付给", "支付给":
		return "pay"
	case "转交给":
		return "forward"
	case "送给":
		return "gift"
	case "借给":
		return "lend"
	}
	return ""
}

func parsePledge(line, premise string, n names) (PledgeEvent, bool) {
	var p PledgeEvent
	if !strings.Contains(line, "给") || !strings.ContainsAny(line, "把将") || utf8.RuneCountInString(line) > 140 {
		return p, false
	}
	if m := pledgeMade.FindStringSubmatch(line); m != nil {
		p.Kind, p.Actor, p.When, p.Item, p.Action, p.Receiver = "promise", m[1], m[2], m[3], m[4], m[5]
	} else if m := pledgeSaid.FindStringSubmatch(line); m != nil {
		p.Kind, p.Actor, p.Receiver, p.When, p.Item, p.Action = "promise", m[1], m[2], m[3], m[4], m[5]
	} else if m := pledgeDone.FindStringSubmatch(line); m != nil && !pendingAction(line) && !misuse.MatchString(line) {
		p.Kind, p.Actor, p.Item, p.Action, p.Receiver = "delivery", m[1], m[2], m[3], m[4]
	} else {
		return p, false
	}
	p.Quote, p.Family = line, actionFamily(p.Action)
	return p, p.Family != "" && payee(p.Actor, premise, n) && payee(p.Receiver, premise, n) && n.resolve(p.Actor) != n.resolve(p.Receiver)
}

func pledgeEvents(text string, n names, premise string) ([]PledgeEvent, bool) {
	if !strings.Contains(text, "给") || !strings.ContainsAny(text, "把将") {
		return nil, false
	}
	body := []rune(text)
	var out []PledgeEvent
	add := func(line string, a, b int) {
		if len(out) > maxPledges {
			return
		}
		p, ok := parsePledge(line, premise, n)
		if !ok {
			return
		}
		if p.Kind == "delivery" && declinedNext(body, b, p.Receiver, n) {
			return
		}
		p.Start, p.End = a, b
		out = append(out, p)
	}
	narratedLines(body, func(line string, a, b int) {
		prev := a - 1
		for prev >= 0 && unicode.IsSpace(body[prev]) && body[prev] != '\n' {
			prev--
		}
		if prev >= 0 && strings.ContainsRune("：:", body[prev]) {
			return
		}
		// Only a named speaker addressing a named recipient directly may
		// open a promise in dialogue. Speech alone never closes one.
		if b < len(body) && strings.ContainsRune("：:", body[b]) && b+1 < len(body) && body[b+1] == '“' {
			for j := b + 2; j < len(body) && j < a+140; j++ {
				if body[j] == '”' {
					add(string(body[a:j+1]), a, j+1)
					break
				}
				if body[j] == '“' || body[j] == '\n' {
					break
				}
			}
			return
		}
		add(line, a, b)
	})
	if len(out) > maxPledges {
		return out[:maxPledges], true
	}
	return out, false
}

// Reconstruction uses only the selected versions in this call, in story
// order. There is no shared, mutable per-book promise list to rewind.
type pledgeKey struct{ actor, receiver, item, family string }
type openPledge struct {
	Pledge
	key    pledgeKey
	number int
}
type pledgeHistory struct {
	active map[pledgeKey]*openPledge
	closed []*openPledge
}

func (h *pledgeHistory) add(s DraftSource, n names, premise string, candidate bool, out *DraftResult) bool {
	if len(s.PledgeEvents) > maxPledges || s.PledgesClipped && (!s.Truncated || len(s.PledgeEvents) != maxPledges) {
		return false
	}
	if s.PledgesClipped {
		// A missed action could have closed any earlier promise.
		for _, p := range h.active {
			p.Uncertain = true
		}
	}
	for i, e := range s.PledgeEvents {
		if e.Start < 0 || e.End > 100000 || e.End <= e.Start || e.End-e.Start != utf8.RuneCountInString(e.Quote) || i > 0 && s.PledgeEvents[i-1].End > e.Start {
			return false
		}
		same, ok := parsePledge(e.Quote, premise, n)
		same.Start, same.End = e.Start, e.End
		if !ok || same != e {
			return false
		}
		k := pledgeKey{n.resolve(e.Actor), n.resolve(e.Receiver), e.Item, e.Family}
		if k.actor != e.Actor {
			out.Aliases[e.Actor] = k.actor
		}
		if k.receiver != e.Receiver {
			out.Aliases[e.Receiver] = k.receiver
		}
		ref := DraftRef{Version: s.Version, Index: i}
		prior := h.active[k]
		if e.Kind == "promise" {
			if prior == nil {
				if h.active == nil {
					h.active = map[pledgeKey]*openPledge{}
				}
				h.active[k] = &openPledge{key: k, number: s.Number, Pledge: Pledge{Opened: ref, Uncertain: s.PledgesClipped}}
			}
			continue
		}
		if prior == nil || s.PledgesClipped {
			continue
		}
		delete(h.active, k)
		if candidate && !prior.Uncertain {
			prior.Fulfilled = &ref
			h.closed = append(h.closed, prior)
		}
	}
	return true
}

// Task matching is deliberately narrow. A future date in the prose is not a
// deadline for a particular chapter. Do not pick among competing promises.
func (h pledgeHistory) selectRefs(query, task string, n names, through int) ([]Pledge, bool) {
	if len(h.active)+len(h.closed) == 0 {
		return nil, false
	}
	all := append([]*openPledge(nil), h.closed...)
	for _, p := range h.active {
		all = append(all, p)
	}
	for _, q := range strings.Split(task, "；") {
		if !pledgeDue.MatchString(q) || avoidReveal.MatchString(q) || pledgeDeferred.MatchString(q) || strings.Contains(q, "另一") || utf8.RuneCountInString(q) > 160 {
			continue
		}
		var found *openPledge
		for _, p := range all {
			if p.number > through || !strings.Contains(q, p.key.item) {
				continue
			}
			if found != nil {
				found = nil
				break
			}
			found = p
		}
		if found == nil || found.Uncertain {
			continue
		}
		if found.key.matches(q, n) {
			found.Task = q
		}
	}
	score := func(p *openPledge) int {
		s := 0
		if p.Task != "" {
			s += 32
		}
		if p.Fulfilled != nil {
			s += 16
		}
		if strings.Contains(query, p.key.item) {
			s += 8
		}
		if p.number > through {
			s += 4
		}
		if strings.Contains(query, p.key.actor) || strings.Contains(query, p.key.receiver) {
			s += 2
		}
		if !p.Uncertain {
			s++
		}
		return s
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if sa, sb := score(a), score(b); sa != sb {
			return sa > sb
		}
		if a.number != b.number {
			return a.number < b.number
		}
		return a.Opened.Index < b.Opened.Index
	})
	var selected []Pledge
	for _, p := range all {
		if p.number < through-2 && score(p) < 2 {
			continue
		}
		if len(selected) >= maxPledges {
			return selected, true
		}
		selected = append(selected, p.Pledge)
	}
	return selected, false
}

var pledgeActions = map[string]*regexp.Regexp{
	"return": regexp.MustCompile("归还|退还|交还|还给|退给|还清"),
	"lend":   regexp.MustCompile("借给|出借"), "pay": regexp.MustCompile("付给|支付"),
	"deliver": regexp.MustCompile("交给|递给|交付"), "forward": regexp.MustCompile("转交"), "gift": regexp.MustCompile("送给|赠送"),
}

func (k pledgeKey) matches(q string, n names) bool {
	for family, verb := range pledgeActions {
		if family != k.family && verb.MatchString(strings.ReplaceAll(q, "转交给", "转交")) {
			return false
		}
	}
	due := pledgeDue.FindStringIndex(q)[0]
	check := func(label, owner string) bool {
		i := strings.Index(q, label)
		if i < 0 {
			return true
		}
		if owner == "" || owner != k.actor && owner != k.receiver {
			return false
		}
		before := q[:i]
		if strings.HasSuffix(before, "给") || strings.HasSuffix(before, "向") || strings.HasSuffix(before, "对") {
			return owner == k.receiver
		}
		return i >= due || owner == k.actor
	}
	if !check(k.actor, k.actor) || !check(k.receiver, k.receiver) {
		return false
	}
	for label, owner := range n {
		if !check(label, owner) {
			return false
		}
	}
	return true
}
