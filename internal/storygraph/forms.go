package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Form 是段首具名主体对应的叙述用字。它不描述性别，也不形成关系边。
// 只比较前稿中两处独立原句都支持、且没有相反例证的写法。
type Form struct {
	Name  string `json:"name"`
	Word  string `json:"word"`
	Quote string `json:"quote"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

const MaxSourceForms = 8

// 否定动作本身不影响代词。假设、转述、视角切换仍不用于统计。
var uncertainSubject = regexp.MustCompile("据说|听说|传言|传闻|似乎|也许|可能|假如|如果|仿佛|据称|自称|声称|谎称|梦见|以为|冒充|好像|并非|伪装|难道")

// “小满的母亲” introduces a different person, while “小满的呼吸滞了一下”
// can still refer to the same subject. Only use a narrow set of physical
// reactions. A second person, role, or ambiguous reference still wins.
var ownReaction = regexp.MustCompile("^的(?:动作(?:停住|一顿|顿住|慢了|僵住)|指尖(?:在|沿着|颤|轻轻|停|一抖)|脚步(?:停|顿|慢|一滞)|呼吸(?:一滞|停|滞|变|急促|慢)|心跳(?:开始|加快|加速|慢|停)|心(?:沉|头一|里一|一紧)|脸色(?:一变|变|发白|有些)|肩膀(?:抖|一颤|垮)|眉头(?:一皱|皱|紧锁))")
var reactionAmbiguity = regexp.MustCompile("让|告诉|碰到|靠在|看向|盯着|被|一位|一名|另一个|那位|那名|身旁|身边|身后|怀里|旁边|对面|新来|食客|学徒|师傅|师姐|师兄|伙伴|同事")

func validForm(f Form, labels names) bool {
	return f.Start >= 0 && f.End > f.Start && f.End <= 100000 && f.End-f.Start == utf8.RuneCountInString(f.Quote) &&
		f.End-f.Start <= 80 && labels[f.Name] != "" && strings.HasPrefix(f.Quote, f.Name) &&
		(f.Word == "他" || f.Word == "她") && (strings.Contains(f.Quote, "，"+f.Word) || strings.Contains(f.Quote, "。"+f.Word))
}

// 取形如“沈棠合上账本。她向窗外看去”的段首原句。出现第二个名字、
// 代词、人物称谓、引号或转述时不猜主语。跳过“他人”“他们”等词。
func forms(text string, known names) ([]Form, bool) {
	if len(known) == 0 {
		return nil, false
	}
	labels, clipped := known.labels()
	var found []Form
	offset := 0
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		at := offset
		offset += utf8.RuneCountInString(line) + 1
		trimmed := strings.TrimLeftFunc(line, unicode.IsSpace)
		// 段首可以有一段完整对白。只看闭引号之后重新起头的具名叙述。
		for _, delimiters := range []struct{ left, right string }{{"“", "”"}, {"「", "」"}, {"『", "』"}, {"\"", "\""}} {
			if rest, ok := strings.CutPrefix(trimmed, delimiters.left); ok {
				if line, tail, closed := strings.Cut(rest, delimiters.right); closed && !strings.Contains(line, delimiters.left) {
					trimmed = strings.TrimLeftFunc(tail, unicode.IsSpace)
				}
				break
			}
		}
		if trimmed == "" {
			continue
		}
		name := ""
		for _, n := range labels {
			if len(n) > len(name) && strings.HasPrefix(trimmed, n) {
				name = n
			}
		}
		if name == "" {
			continue
		}
		start := at + utf8.RuneCountInString(line[:len(line)-len(trimmed)])
		runes := []rune(trimmed)
		first := utf8.RuneCountInString(name)
		if len(runes) <= first+3 || strings.ContainsRune("，。叫和与跟向对被给把让替问说看听喊", runes[first]) {
			continue
		}
		reaction := runes[first] == '的'
		if reaction && !ownReaction.MatchString(trimmed[len(name):]) {
			continue
		}
		for i := first + 1; i < min(len(runes)-1, first+48); i++ {
			if runes[i] != '他' && runes[i] != '她' {
				continue
			}
			if i < first+3 || runes[i-1] != '，' && runes[i-1] != '。' || strings.ContainsRune("们人的俩国乡方处日，。？", runes[i+1]) {
				break
			}
			before := string(runes[first:i])
			if reaction && reactionAmbiguity.MatchString(before) {
				break
			}
			if strings.ContainsAny(before, "“”‘’「」『』：\"！？；") || strings.Count(before, "。") > 1 || uncertainSubject.MatchString(before) {
				break
			}
			ambiguous := false
			for _, person := range labels {
				if strings.Contains(before, person) {
					ambiguous = true
					break
				}
			}
			for _, title := range []string{"有人", "对方", "那人", "一个人", "孩子", "先生", "父亲", "母亲", "伙计", "掌柜", "妹妹", "弟弟", "姐姐", "哥哥", "老者", "师父", "姑娘", "男人", "女人", "朋友", "客人", "旁人", "眼前人"} {
				if strings.Contains(before, title) {
					ambiguous = true
					break
				}
			}
			if ambiguous {
				break
			}
			end := i + 2
			for end < min(len(runes), i+14) && !strings.ContainsRune("，。！？；：“”\r", runes[end]) {
				end++
			}
			if end > 80 {
				break
			}
			key := known[name] + "/" + string(runes[i])
			quote := string(runes[:end])
			if seen[quote] || counts[key] >= 2 {
				break
			}
			if len(found) == MaxSourceForms {
				// Never present a partial sample as a stable style.
				return nil, true
			}
			found = append(found, Form{Name: name, Word: string(runes[i]), Quote: quote, Start: start, End: start + end})
			counts[key]++
			seen[quote] = true
			break
		}
	}
	return found, clipped
}

func (known names) labels() ([]string, bool) {
	var labels []string
	for name, canon := range known {
		if canon != "" && utf8.RuneCountInString(name) >= 2 && utf8.RuneCountInString(name) <= 24 {
			labels = append(labels, name)
		}
	}
	sort.Strings(labels)
	return labels[:min(128, len(labels))], len(labels) > 128
}

type styleSample struct {
	ref                DraftRef
	number             int
	word, quote        string
	independent, mixed bool
}
type styleSamples map[string]styleSample

func (styles styleSamples) add(f Form, id string, r DraftRef, number int, checking bool, out *DraftResult) {
	prior, exists := styles[id]
	if checking {
		if prior.independent && !prior.mixed && prior.word != f.Word && len(out.Shifts) < 4 {
			for _, s := range out.Shifts {
				if s.Previous == prior.ref {
					return
				}
			}
			out.Shifts = append(out.Shifts, Conflict{Previous: prior.ref, Current: r})
		}
		return
	}
	if exists {
		prior.mixed = prior.mixed || prior.word != f.Word
		prior.independent = prior.independent || prior.quote != f.Quote
	}
	prior.ref, prior.number, prior.word, prior.quote = r, number, f.Word, f.Quote
	styles[id] = prior
}

func (styles styleSamples) selectRefs(query string) []DraftRef {
	var labels []string
	for id, s := range styles {
		if s.independent && !s.mixed {
			labels = append(labels, id)
		}
	}
	sort.Slice(labels, func(i, j int) bool {
		a, b := labels[i], labels[j]
		if strings.Contains(query, a) != strings.Contains(query, b) {
			return strings.Contains(query, a)
		}
		if styles[a].number != styles[b].number {
			return styles[a].number > styles[b].number
		}
		return a < b
	})
	var refs []DraftRef
	for _, id := range labels[:min(len(labels), 3)] {
		refs = append(refs, styles[id].ref)
	}
	return refs
}
