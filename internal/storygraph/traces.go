package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Traces keep event roles and each person's knowledge separate. Every string
// that can be quoted to an author is an exact substring of the same version.
type Trace struct {
	Kind  string `json:"kind"`
	Actor string `json:"actor"`
	Topic string `json:"topic"`
	Quote string `json:"quote"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type RoleAnswer struct {
	Index int    `json:"index"`
	Term  string `json:"term"`
}

const maxTraces = 6
const personalAct = `买(?:了|的|下)?(?:这张|今早的|明早的|明天的|今晚的|昨天的)?(?:回程|船|机|车)?票|签了这份合同|付了这笔钱|寄了这封信|签收了这份包裹`
const roleTerm = `购票人|买票人|订票人|购票者|买票者|持票人|乘船人|乘客|旅客|证件持有人|证件持有者|持证人|身份证持有人|付款人|收款人|汇款人|签收人|寄件人|收件人|寄信人|收信人|发件人|经手人|委托人|受托人|买方|卖方|卖家|买家|承租人|出租人|签字人|签约人|担保人|受益人|报案人|证人|死者|被害人|嫌疑人|目击者|真凶|凶手|来信人|写信人|换契人|换纸人`

var (
	roleWords       = regexp.MustCompile(roleTerm)
	roleStatement   = regexp.MustCompile(`(` + roleTerm + `)(?:的(?:真名|姓名|名字))?(?:[ \t]*[：:][ \t]*|(?:正?是|就是|名叫|叫做|叫))([\p{Han}·]{2,6})(?:[，。！、；;.,!\n”」』"]|$)`)
	documentSignal  = regexp.MustCompile("写着|印着|登记|单据|记录|票据|票面|纸条|字条|回执|凭条|档案|名单|清单|签名|账单|信封|证词|屏幕|显示|保单|登记簿|报表|合同")
	unsafeTrace     = regexp.MustCompile("不再|不得|不能|不要|禁止|如果|要是|万一|传说|据说|原本|曾经|回想|曾说|回忆|前任|也许|可能|假如|似乎|冒充|假冒|伪造|假名|虚构|不一定|不是|并非|打算|推测|误认|猜测|会不会|否认|例子|假设|更名|撤销|作废|上一张|另一|换了|改签|另买|下一张|第.{1,4}张|[？?]")
	notPerson       = regexp.MustCompile("别人|另一|谁|什么|不是|某|无名|未知|不详|待查|待定|保密|真人|假名|失踪|这个|那个|公司|集团|物流|机构|部门|组织|名字|姓名|真凶|身份|乘客|匿名|空白|不明|老板|一个|线索|本人|幕后|他人|实际|当时|人名|[我你他她它们]")
	billingSpeech   = regexp.MustCompile(`[“「"]我(` + personalAct + `)(?:[，。！,!.]|[”」"])[^\n“「"]{0,65}?[”」"]([\p{Han}·]{2,5}?)(?:低声|大声|小声|开口|随即|轻声)?(?:说|答道|承认)`)
	roleTagBoundary = regexp.MustCompile("不知|听说|以为|误以为|猜|听见|梦里|怀疑|想知道|询问|确认一下|在问|早年|之前|是不是|尚未|没能|不是|应该|其实并|并不知道|似乎|伪|冒名|消息称|声称")
)

func roleKey(label string) string {
	switch label {
	case "买票人", "订票人", "购票者", "买票者":
		return "购票人"
	case "证件持有者", "身份证持有人", "持证人":
		return "证件持有人"
	case "寄信人", "来信人":
		return "寄信人"
	case "签了这份合同":
		return "签约人"
	case "付了这笔钱":
		return "付款人"
	case "寄了这封信":
		return "寄信人"
	case "签收了这份包裹":
		return "签收人"
	}
	if strings.HasPrefix(label, "买") && strings.HasSuffix(label, "票") {
		return "购票人"
	}
	return label
}
func (c Trace) role() bool {
	return c.Kind == "listed" || c.Kind == "role" || c.Kind == "claim" || c.Kind == "introduction"
}
func knownActor(label string, n names) bool {
	return !notPerson.MatchString(label) && possibleName(label, n)
}

func traceRange(line string, start, end, offset int, kind, actor, topic string) Trace {
	a := offset + utf8.RuneCountInString(line[:start])
	return Trace{Kind: kind, Actor: actor, Topic: topic, Quote: line[start:end], Start: a, End: a + utf8.RuneCountInString(line[start:end])}
}

func roleTraces(line string, offset int, n names, visit func(Trace)) {
	if roleWords.MatchString(line) {
		for _, m := range roleStatement.FindAllStringSubmatchIndex(line, 12) {
			actor, topic := line[m[4]:m[5]], line[m[2]:m[3]]
			if !knownActor(actor, n) {
				continue
			}
			before := line[:m[2]]
			if idx := strings.LastIndexAny(before, "。！？；;.!?"); idx >= 0 {
				before = before[idx:]
			}
			if unsafeTrace.MatchString(before) || roleTagBoundary.MatchString(before) {
				continue
			}
			clause, _, _ := strings.Cut(line[m[5]:], "。")
			if strings.ContainsAny(clause, "？?") || strings.HasPrefix(clause, "、") || strings.HasPrefix(clause, "，但") {
				continue
			}
			between := line[m[3]:m[4]]
			kind := "role"
			if documentSignal.MatchString(before) && strings.ContainsAny(between, "：:") && !strings.Contains(before, "说") {
				kind = "listed"
			} else if strings.ContainsAny(before, "“「『\"") || strings.Contains(before, "说") {
				kind = "claim"
			}
			visit(traceRange(line, m[2], m[5], offset, kind, actor, topic))
		}
	}
	if !strings.Contains(line, "我") {
		return
	}
	spokenRoles(line, offset, n, visit)
	for _, m := range billingSpeech.FindAllStringSubmatchIndex(line, 6) {
		actor, topic := line[m[4]:m[5]], line[m[2]:m[3]]
		// "不是为了…" can disclaim a motive without disclaiming the act.
		clause := strings.ReplaceAll(line[:m[5]], "不是为了", "")
		if !knownActor(actor, n) || unsafeTrace.MatchString(clause) || strings.ContainsAny(line[m[3]:m[5]], "假骗") {
			continue
		}
		visit(traceRange(line, m[0], m[1], offset, "claim", actor, topic))
	}
}

type knowledgeRule struct {
	kind      string
	indicator *regexp.Regexp
}

var knowledgeRules = []knowledgeRule{
	{"unaware", regexp.MustCompile(`^(?:仍然|依旧|还|并|始终|依然|根本|压根|仍|一直|全然)?(?:不知晓|不知道|不知情|不清楚|不知|没听说过|没听过|未曾听说|尚未得知)`)},
	{"hearsay", regexp.MustCompile(`^(?:才|只是|只|刚|也|曾|早就)?(?:听说|听闻|听人说|听人提过)`)},
	{"guess", regexp.MustCompile(`^(?:只|也|开始|一直|暗自)?(?:怀疑|猜测|猜想|推测|猜到|以为)`)},
	{"witness", regexp.MustCompile(`^(?:亲眼看见|亲眼看到|亲眼目睹|亲耳听见|亲耳听到|目睹了)`)},
	{"learned", regexp.MustCompile(`^(?:(?:这才|刚刚|终于|刚|才|刚才|现在才|第一次|首次)(?:得知|知道|发现|弄清|查明|获悉|听到|读到|看见|看清)|从[^，。！？]{2,18}(?:获悉|得知|查明|看出|知道))了?`)},
	{"prior_knowledge", regexp.MustCompile(`^(?:早已|早就|一直|从一开始就|一早就|原本就)(?:知道|知晓|清楚|得知|明白)`)},
	{"knows", regexp.MustCompile(`^(?:已经|已)?(?:知道|知晓|得知|查明)了?`)},
}
var knowledgeVerb = regexp.MustCompile("知道|不知|知晓|听|看到|目睹|看见|怀疑|以为|明白|得知|猜|推测|弄清|查明|获悉|看出|看清|清楚|发现|读到")
var badTopic = regexp.MustCompile("自己|对方|这个|那个|什么也|并非|应该|可能|明天|也许|他[们的]|她[们的]|此刻|这些|那些|已经|原来|好像|仿佛|[“”「」{}<>]")

var actorJob = regexp.MustCompile(`^(?:夜班|白班|值班|当班|年轻的|退休的|老|小)?(?:验票员|检票员|售票员|办事员|调查员|店员|乘务员|售货员|柜员|职员|警官|警察|侦探|记者|律师|医生|老师|老板|掌柜|锁匠|木匠|灯匠|船长|摆渡人|学生|学徒|师父|徒弟|母亲|父亲|妹妹|哥哥|姐姐|弟弟)`)

func knowledgeTrace(line string, n names, premise string, labels []string) (Trace, bool) {
	if !knowledgeVerb.MatchString(line) || strings.ContainsAny(line, "？?") || strings.Contains(line, "如果") {
		return Trace{}, false
	}
	actor := namedPrefix(line, labels)
	if actor == "" {
		if prefix := actorJob.FindString(line); prefix != "" {
			line = line[len(prefix):]
			actor = namedPrefix(line, labels)
		}
	}
	if actor == "" {
		for i := 2; i <= 4; i++ {
			runes := []rune(line)
			if len(runes) <= i {
				break
			}
			term := string(runes[:i])
			if strings.Contains(premise, term) && knownActor(term, n) {
				for _, rule := range knowledgeRules {
					if rule.indicator.MatchString(line[len(term):]) {
						actor = term
						break
					}
				}
				if actor != "" {
					break
				}
			}
		}
	}
	if actor == "" || n.resolve(actor) == "" {
		return Trace{}, false
	}
	rest := line[len(actor):]
	for _, r := range knowledgeRules {
		match := r.indicator.FindStringIndex(rest)
		if match == nil {
			continue
		}
		topic := strings.TrimSpace(strings.TrimLeft(rest[match[1]:], "了，,：: "))
		if length := utf8.RuneCountInString(topic); length < 3 || length > 40 || badTopic.MatchString(topic) || strings.ContainsAny(topic, "，,；;：:") {
			return Trace{}, false
		}
		return Trace{Actor: actor, Topic: topic, Kind: r.kind, Quote: line}, true
	}
	return Trace{}, false
}

func traces(text string, n names, premise string, authored bool) ([]Trace, bool) {
	if !knowledgeVerb.MatchString(text) && !roleWords.MatchString(text) && !strings.Contains(text, "我") {
		return nil, false
	}
	var found []Trace
	clipped := false
	add := func(c Trace) {
		if len(found) >= maxTraces*3 {
			clipped = true
			return
		}
		if c.End-c.Start <= 160 {
			found = append(found, c)
		}
	}
	labels, _ := n.labels()
	offset := 0
	for _, line := range strings.Split(text, "\n") {
		if !authored && utf8.RuneCountInString(line) <= 1600 {
			roleTraces(line, offset, n, add)
		}
		offset += utf8.RuneCountInString(line) + 1
	}
	rs := []rune(text)
	narratedLines(rs, func(line string, left, right int) {
		if left > 0 && strings.ContainsRune("：:", rs[left-1]) {
			return
		}
		if authored && futureCue.MatchString(line) {
			return
		}
		pos := left
		for i := left; i <= right; i++ {
			if i < right && rs[i] != '，' && rs[i] != ',' {
				continue
			}
			begin, end := pos, i
			pos = i + 1
			for begin < end && unicode.IsSpace(rs[begin]) {
				begin++
			}
			for end > begin && unicode.IsSpace(rs[end-1]) {
				end--
			}
			c, ok := knowledgeTrace(string(rs[begin:end]), n, premise, labels)
			if !ok {
				continue
			}
			c.Start, c.End = end-utf8.RuneCountInString(c.Quote), end
			add(c)
		}
	})
	sort.SliceStable(found, func(i, j int) bool { return found[i].Start < found[j].Start })
	if len(found) > maxTraces {
		return found[len(found)-maxTraces:], true
	}
	return found, clipped
}
