package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// ClosingActor only locates the last literal mention of a requested actor.
// Mentioning a name does not establish who acted or whether a task succeeded.
type ClosingActor struct {
	Task       string `json:"task"`
	Actor      string `json:"actor"`
	Name       string `json:"name,omitempty"`
	Possessive string `json:"possessive,omitempty"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
}

var closingTask = regexp.MustCompile(`(?:用|由|以|让)([\p{Han}·]{2,6}?)的(?:一次|一个|最后一个|最后一次|一句)?(?:行动|动作|举动|选择|决定|话|对白|台词)(?:来|作|作为)?(?:收尾|结尾|收束|结束本章)`)
var closingRoles = regexp.MustCompile(`^(?:妹妹|姐姐|哥哥|弟弟|父亲|母亲|儿子|女儿|师父|师傅|徒弟|师兄|师姐|师弟|师妹|妻子|丈夫|老师|学生|伙伴|合伙人|掌柜|学徒|徒儿|外婆|祖母|祖父|爷爷|奶奶)$`)

// Restrict this warning to a possessive phrase about a third party. Avoid
// inferring who acted when a body part, a line of dialogue or a prior mention
// near the ending could already depict the requested action.
var referencedOnly = regexp.MustCompile(`^的(?:学费|医药费|工钱|生活费|名字|姓名|名额|下落|去向|事|债|欠条|学籍|身份|病情|消息|照片|画像|遗物|抚养费)`)

var namedRoleTask = regexp.MustCompile(`^([\p{Han}·]{2,4}?)(?:入学|上[\p{Han}]{0,2}学|报到|读书|进京|赶考|看病|参加|去|报名|回家|出门|出发|回到|搬到|离开|失踪|毕业|退学|入院|出院|赴约)`)
var subjectAction = regexp.MustCompile(`^(?:从|将|把|在|说|正|站|伸|转身|接过|走|拿|抓|拉|推|递|没有|摇头|点头|开口|抬头|放下)`)

// A short replay can have the author's premise but no cast sheet. Require
// independent uses as a subject in the actual chapter before using the
// adjacent name as a search term. This never alters the alias table.
func repeatedSubject(remainder, body string, known names) string {
	m := namedRoleTask.FindStringSubmatch(remainder)
	if m == nil || !possibleName(m[1], known) || strings.ContainsAny(m[1], "昨今明早晚年月日天时次赶快已经刚先才终于总算") {
		return ""
	}
	if _, exists := known[m[1]]; exists {
		return ""
	}
	hits := 0
	for _, line := range strings.Split(body, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), m[1]); ok && subjectAction.MatchString(rest) {
			hits++
			if hits == 2 {
				return m[1]
			}
		}
	}
	return ""
}

func locateClosing(task, premise, body string, known names) *ClosingActor {
	if task == "" || !strings.ContainsAny(task, "结收") {
		return nil
	}
	matches := closingTask.FindAllStringSubmatch(task, 2)
	if len(matches) != 1 {
		return nil
	}
	match := matches[0]
	var part string
	for _, line := range strings.FieldsFunc(task, func(r rune) bool { return strings.ContainsRune("；;\r\n", r) }) {
		if strings.Contains(line, match[0]) {
			part = line
			break
		}
	}
	if part == "" || avoidReveal.MatchString(part) || strings.ContainsAny(part, "“”「」\"？?") {
		return nil
	}
	actor := match[1]
	if strings.ContainsAny(actor, "他的她它你我谁和与或某个们") {
		return nil
	}
	if id, exists := known[actor]; exists && id == "" {
		return nil
	}
	proof := &ClosingActor{Task: match[0], Actor: actor}
	if closingRoles.MatchString(actor) {
		// A role alone is never a stable alias. Only name a character when the
		// author explicitly pairs this role with a single known name.
		labels, clipped := known.labels()
		if !clipped && strings.Count(premise, actor) == 1 {
			matched := false
			for _, label := range labels {
				if !strings.Contains(premise, actor+label) || actor == label {
					continue
				}
				matched = true
				if proof.Name != "" {
					proof.Name = ""
					break
				}
				proof.Name = label
			}
			if !matched {
				_, rest, _ := strings.Cut(premise, actor)
				proof.Name = repeatedSubject(rest, body, known)
			}
		}
	} else if _, ok := known[actor]; !ok && (!possibleName(actor, known) || !strings.Contains(body, actor) && !strings.Contains(premise, actor)) {
		return nil
	}
	for _, s := range []string{actor, proof.Name} {
		if s == "" {
			continue
		}
		if pos := strings.LastIndex(body, s); pos >= 0 {
			start := utf8.RuneCountInString(body[:pos])
			end := start + utf8.RuneCountInString(s)
			if end > proof.End {
				proof.Start, proof.End = start, end
			}
		}
	}
	if proof.End > 0 && utf8.RuneCountInString(body)-proof.Start <= 200 {
		text := []rune(body)
		if noun := referencedOnly.FindString(string(text[proof.End:])); noun != "" {
			tail := string(text[max(0, len(text)-200):proof.Start])
			if !strings.Contains(tail, actor) && (proof.Name == "" || !strings.Contains(tail, proof.Name)) {
				proof.Possessive = string(text[proof.Start:proof.End]) + noun
			}
		}
	}
	return proof
}
