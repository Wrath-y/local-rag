package storygraph

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const person = `([\p{Han}·]{2,6}?)`
const kin = `(唯一师父|师父|师傅|师尊|徒弟|弟子|师兄|师姐|师弟|师妹|生父|生母|父亲|母亲|哥哥|弟弟|姐姐|妹妹|儿子|女儿|好友|朋友|同门|盟友|合伙人|仇人|丈夫|妻子)`

var (
	possessive = regexp.MustCompile("^" + person + "的" + kin + "是" + person + "$")
	inverse    = regexp.MustCompile("^" + person + "是" + person + "的" + kin + "$")
	pair       = regexp.MustCompile("^" + person + "(?:与|和|跟|、)" + person + "(?:正式|当场|从此|彻底|已经|曾经|结为|成为|是)?(结盟|解除同盟|决裂|和解|反目|绝交|成婚|和离|结婚|离婚|同门|盟友|合伙人|朋友|好友|仇人|夫妻|兄弟|姐妹)(?:了)?$")
	action     = regexp.MustCompile("^" + person + "(?:曾经|曾|当场|亲手|已经|终于)?(师承|救助|救下|救过|救了|收留|救出|帮助|帮过|背叛|刺伤|击败|杀死|杀了|追随|投靠|拜师|保护|护送|收养|掩护|认出|雇佣)(?:了)?" + person + "$")
	apprentice = regexp.MustCompile("^" + person + "拜" + person + "为师$")
	master     = regexp.MustCompile("^" + person + "收" + person + "为徒$")
	doubtful   = regexp.MustCompile("据说|听说|传言|传闻|似乎|也许|传说|可能|怀疑|仿佛|假如|如果|并非|难道|否认|自称|声称|谎称|打算|将要|准备|计划|希望|从未|不是|不曾|没|并未|竟然|似是|或许|梦见|好像|伪装|以为|冒充|试图|想要|差点|险些|几乎|未能|假装|佯装|意图|企图")
)

// 未登记人名只识别受限的中文全名。宁可保留空结果，也不把代词、
// 传言、假设、对白或残缺句子写作人物关系。
func possibleName(s string, known names) bool {
	if name, exists := known[s]; exists {
		return name != ""
	}
	if n := utf8.RuneCountInString(s); n < 2 || n > 4 {
		return false
	}
	if strings.ContainsAny(s, "的了他她你我它在是与和把向被及替让未敢想正曾将却不") {
		return false
	}
	for _, word := range []string{"一个", "先生", "小姐", "女人", "男人", "师父", "师傅", "长老", "公子", "将军", "姑娘", "大人", "老者", "师兄", "师姐", "师弟", "师妹", "当时", "老爷", "之后", "当年", "后来", "昨夜", "那人", "路人", "孩子", "陌生", "众人", "对方", "有人", "大家", "弟子", "徒弟", "掌柜", "忽然", "那天", "年前", "只好", "村民"} {
		if strings.Contains(s, word) {
			return false
		}
	}
	return true
}
func parseClause(s string, known names) (Link, bool) {
	if doubtful.MatchString(s) {
		return Link{}, false
	}
	if len(known) > 1 {
		if item, ok := interaction(s, known); ok {
			return item, true
		}
	}
	var link Link
	switch {
	case strings.Contains(s, "的") && strings.Contains(s, "是"):
		if m := inverse.FindStringSubmatch(s); m != nil {
			link = Link{m[2], m[3], m[1]}
		} else if m := possessive.FindStringSubmatch(s); m != nil {
			link = Link{m[1], m[2], m[3]}
		}
	default:
		if m := pair.FindStringSubmatch(s); m != nil {
			// A later flashback is not a second change of the current state.
			if historical.MatchString(s) {
				return Link{}, false
			}
			link = Link{m[1], m[3], m[2]}
		} else if m := action.FindStringSubmatch(s); m != nil {
			link = Link{m[1], m[2], m[3]}
		} else if m := apprentice.FindStringSubmatch(s); m != nil {
			link = Link{m[1], "拜…为师", m[2]}
		} else if m := master.FindStringSubmatch(s); m != nil {
			link = Link{m[1], "收…为徒", m[2]}
		}
	}
	return link, link.From != "" && link.From != link.To && possibleName(link.From, known) && possibleName(link.To, known)
}

func extract(text string, known names) ([]Evidence, bool) {
	out := []Evidence{}
	runes := []rune(text)
	start := 0
	quote := 0
	uncertain := false
	for i := 0; i <= len(runes); i++ {
		r := '。'
		if i < len(runes) {
			r = runes[i]
		}
		switch r {
		case '“', '「', '『', '‘':
			quote++
			start = i + 1
			continue
		case '”', '」', '』', '’':
			if quote > 0 {
				quote--
			}
			start = i + 1
			continue
		case '"':
			quote = 1 - min(quote, 1)
			start = i + 1
			continue
		}
		if quote > 0 {
			continue
		}
		if !strings.ContainsRune("，。；！？：,.!?;:\r\n", r) {
			continue
		}
		left, right := start, i
		start = i + 1
		for left < right && unicode.IsSpace(runes[left]) {
			left++
		}
		for left < right && unicode.IsSpace(runes[right-1]) {
			right--
		}
		if right > left {
			line := string(runes[left:right])
			uncertain = uncertain || doubtful.MatchString(line)
			if !uncertain && r != '？' && r != '?' && right-left <= 160 {
				if link, ok := parseClause(line, known); ok {
					if len(out) == MaxSourceLinks {
						return out, true
					}
					_, scene := interaction(line, known)
					out = append(out, Evidence{Link: link, Start: left, End: right, Quote: line, Scene: scene && !kinName.MatchString(line)})
				}
			}
		}
		if !strings.ContainsRune("，,：:", r) {
			uncertain = false
		}
	}
	return out, false
}
