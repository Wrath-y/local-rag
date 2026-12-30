package storygraph

import (
	"maps"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ObjectCheck is local to one chapter task. An opportunity to handle an
// object is neither an action nor a relationship. Never add it to the graph.
type ObjectCheck struct {
	Kind   string       `json:"kind"`
	Task   string       `json:"task"`
	Item   string       `json:"item"`
	Action string       `json:"action,omitempty"`
	Proof  *ObjectProof `json:"proof,omitempty"`
}

type ObjectProof struct {
	Version string `json:"version"`
	Name    string `json:"name"`
	Quote   string `json:"quote"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

const askObject = "(?:指出|点明|写出|写清|说清|说明|交代|查明|讲清|揭晓|确认)"
const hasAccess = "(?:能够|能|有机会|有条件|有权|可以)"
const demonstrative = "(?:(?:这|那)(?:一?[把张本枚件封支册块柄只副串颗])?)?"

var askAccess = regexp.MustCompile(askObject + "谁" + hasAccess + "(调换|替换|偷换|换掉|换走|换|取走|拿走|带走|接触|打开|偷走|改动|修改|伪造|接近|动用)" + demonstrative + "(" + itemName.String() + ")")
var askDestination = regexp.MustCompile(askObject + demonstrative + "(" + itemName.String() + ")的(?:最终)?(?:去处|下落|归宿|去向)")
var conditionalObject = regexp.MustCompile("假如|如果|除非|视情况|能否|一旦|否则|允许|可以考虑|只要|尝试|是否|暂时|可选|尽量|若是|倘若")
var uncertainAccess = regexp.MustCompile("不知道|不清楚|不确定|没说|没提|并非|不是|谎称|误以为|也许|可能|未必|假如|如果|或许|据说|听说|猜测|怀疑|谁能|能否|是否|否认|[？?]")
var accessModal = regexp.MustCompile("^(?:才|方|也)?" + hasAccess)
var accessLead = regexp.MustCompile("(?:只有|唯独|唯有|仅有|证明|说明|表明|可见|所以|就是|只剩|理由是|[：:，,\\s“「『\"])$")

var objectSubject = regexp.MustCompile(`(?:^|[。！？；，：,;:\s“「『”」』"])(?:只有|唯独|唯有|仅有)?` + person + `(?:才?` + hasAccess + "|" + take.String() + "|把|将)")
var objectRecipient = regexp.MustCompile(give.String() + "了?" + person + `(?:保管|带走|收好|手里|手中)?(?:[。！；，,;\n]|$)`)

// With no cast sheet, a name in the premise must also be the explicit
// subject or recipient of a clause in this source. Do not teach the alias
// table these guesses or reuse them on another source in this request.
func objectNames(text, premise string, known names) names {
	if premise == "" || !itemName.MatchString(text) {
		return known
	}
	var local names
	for _, re := range []*regexp.Regexp{objectSubject, objectRecipient} {
		for _, m := range re.FindAllStringSubmatch(text, 64) {
			name := m[1]
			if _, exists := known[name]; exists || !strings.Contains(premise, name) || !knownActor(name, known) || itemName.MatchString(name) {
				continue
			}
			if local == nil {
				local = maps.Clone(known)
			}
			local[name] = name
		}
	}
	if local != nil {
		return local
	}
	return known
}

// A seventh question makes the client's six-item review visibly incomplete.
const maxObjectChecks = 7

func objectChecks(task string) ([]ObjectCheck, bool) {
	if !strings.Contains(task, "谁") && !strings.Contains(task, "去处") && !strings.Contains(task, "下落") && !strings.Contains(task, "去向") && !strings.Contains(task, "归宿") {
		return nil, false
	}
	var out []ObjectCheck
	seen := map[string]bool{}
	for _, s := range strings.FieldsFunc(task, func(r rune) bool { return strings.ContainsRune("。！；;!\n\r", r) }) {
		if conditionalObject.MatchString(s) || strings.ContainsAny(s, "“”「」『』\"？?") {
			continue
		}
		for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '，' || r == ',' }) {
			if avoidReveal.MatchString(part) || strings.ContainsAny(part, "别未没") {
				break
			}
			for _, match := range []*regexp.Regexp{askAccess, askDestination} {
				for _, m := range match.FindAllStringSubmatch(part, -1) {
					if seen[m[0]] || utf8.RuneCountInString(m[0]) > 80 {
						continue
					}
					if len(out) == maxObjectChecks {
						return out, true
					}
					seen[m[0]] = true
					c := ObjectCheck{Kind: "destination", Task: m[0], Item: m[len(m)-1]}
					if match == askAccess {
						c.Kind, c.Action = "opportunity", m[1]
					}
					out = append(out, c)
				}
			}
		}
	}
	return out, false
}

func (c ObjectCheck) destination(s DraftSource, n names) *ObjectProof {
	if s.ItemsClipped {
		return nil
	}
	// The last observation must itself show actual collection or receipt. A
	// later unclear handling is never filled in using an earlier recipient.
	for i := len(s.Items) - 1; i >= 0; i-- {
		x := s.Items[i]
		if x.Item != c.Item {
			continue
		}
		holder := x.Receiver
		if holder == "" {
			switch x.Action {
			case "收好", "收下", "收起", "拿走", "带走", "取回", "接过", "接到", "收进", "揣进":
				holder = x.Actor
			default:
				return nil
			}
		}
		if n[holder] == "" || x.Actor != "" && x.Receiver != "" && n[x.Actor] == n[x.Receiver] {
			return nil
		}
		body := []rune(s.Text)
		if x.End > len(body) || x.End <= 0 || strings.Contains(string(body[x.End:]), c.Item) {
			return nil
		}
		return &ObjectProof{Version: s.Version, Name: holder, Quote: x.Quote, Start: x.Start, End: x.End}
	}
	return nil
}

// The cited name must immediately govern an ability phrase about the
// requested action and specific item. Dialogue can point out an opportunity,
// but it can never prove actual custody. Two answers remain inconclusive.
func (c ObjectCheck) opportunity(s DraftSource, labels []string) *ObjectProof {
	var hit *ObjectProof
	offset := 0
	for _, line := range strings.FieldsFunc(s.Text, func(r rune) bool { return strings.ContainsRune("。！!；;\n\r", r) }) {
		at := strings.Index(s.Text[offset:], line) + offset
		offset = at + len(line)
		if !strings.Contains(line, c.Item) || utf8.RuneCountInString(line) > 160 || uncertainAccess.MatchString(line) {
			continue
		}
		for _, name := range labels {
			before, after, ok := strings.Cut(line, name)
			if !ok || before != "" && !accessLead.MatchString(before) {
				continue
			}
			modal := accessModal.FindString(after)
			if modal == "" {
				continue
			}
			rest := after[len(modal):]
			end := objectActionEnd(rest, c.Action, c.Item)
			if end == 0 || end < len(rest) && !strings.ContainsRune("，,：:”“」』\" ", []rune(rest[end:])[0]) {
				continue
			}
			if hit != nil {
				return nil
			}
			quote := name + modal + rest[:end]
			start := utf8.RuneCountInString(s.Text[:at+len(before)])
			hit = &ObjectProof{Version: s.Version, Name: name, Quote: quote, Start: start, End: start + utf8.RuneCountInString(quote)}
		}
	}
	return hit
}

func objectActionEnd(rest, action, item string) int {
	verbs := []string{action}
	if action == "换" {
		verbs = []string{"换", "换掉", "调换", "替换", "偷换", "换走"}
	}
	for _, v := range verbs {
		for _, word := range []string{"", "这", "那", "那把", "这把", "那张", "这张", "这本", "那本"} {
			if strings.HasPrefix(rest, v+word+item) {
				return len(v + word + item)
			}
		}
	}
	return 0
}

func checkObjects(checks []ObjectCheck, s DraftSource, n names) {
	if len(checks) == 0 || s.Text == "" {
		return
	}
	labels, cut := n.labels()
	for i, c := range checks {
		switch c.Kind {
		case "opportunity":
			if !cut {
				checks[i].Proof = c.opportunity(s, labels)
			}
		case "destination":
			checks[i].Proof = c.destination(s, n)
		}
	}
}
