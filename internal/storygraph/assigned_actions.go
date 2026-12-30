package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// AssignedAction keeps an author's direction apart from what the selected
// prose actually says. Neither creates a published relationship.
type AssignedAction struct {
	Task     string       `json:"task"`
	Origin   string       `json:"origin"`
	Actor    string       `json:"actor"`
	Quote    string       `json:"quote"`
	Start    int          `json:"start"`
	End      int          `json:"end"`
	Observed *ObjectProof `json:"observed,omitempty"`
}

type actionRule struct {
	request, done *regexp.Regexp
}

var assignedActions = []actionRule{
	{regexp.MustCompile("封门|封店|封铺|查封店铺|贴上封条"), regexp.MustCompile("贴上了?.{0,6}封条|封条.{0,5}(?:贴上|贴在|贴到|压在|封住|贴住)|(?:把|将).{0,7}门.{0,5}封(?:了|住|上|死)|封住.{0,5}门|封上.{0,5}门|封了.{0,5}(?:门|铺)|查封了|当场封门")},
	{regexp.MustCompile("打开房门|撬开门锁|解开门锁"), regexp.MustCompile("打开了?.{0,5}门|推开了?.{0,4}门|撬开.{0,5}锁|解开了?.{0,4}门锁")},
	{regexp.MustCompile("签下|签署|签字|签约|画押"), regexp.MustCompile("签下|签署|签了|签字|签上|签好|画押|落款|按下.{0,4}手印")},
}
var assignTo = regexp.MustCompile("(?:让|由|请)([\\p{Han}·]{2,6}?)(?:亲手|亲自|当场|立刻|马上|随即|负责|出面)*$")
var actorAtStart = regexp.MustCompile("^(?:第[一二三四五六七八九十百千零0-9]+章[：: ]*)?([\\p{Han}·]{2,6}?)(?:亲手|亲自|当场|立刻|马上|随即|负责|出面)*$")
var atOpening = regexp.MustCompile("^第[1一]章")
var noNamedActor = regexp.MustCompile("^(?:第[1一]章)?(?:当场|立即|立刻|马上|随即|亲手|亲自)?$")
var sealingNow = regexp.MustCompile(`^([\p{Han}·]{2,6}?)(?:如今|正在|眼下|现在|此刻)(?:正在|在|正)?(?:替[\p{Han}·]{2,6}?)?(?:查封|封)(?:了)?(?:[\p{Han}·]{2,6}的)?(?:门|铺|店|店铺|铺子|大门)$`)
var assignsOther = regexp.MustCompile("让|叫|吩咐|命令|要求|嘱咐|看着|看见|听见|听说|拦住|阻止|逼|劝|提醒|被|据说|希望|必须|想|等到|只要|再去|得去|拒绝")
var noAction = regexp.MustCompile("没|未|不|将要|应当|应该|本该|可能|打算|准备|能否|是否|差点|假如|如果|想要|尝试|试图|正要|刚要|才会|需要|答应|承诺|约好|说好|决定|即将|负责")

func assignment(task, origin, text string, from, to int, actor string) AssignedAction {
	start := utf8.RuneCountInString(text[:from])
	return AssignedAction{Task: task, Origin: origin, Actor: actor, Quote: text[from:to], Start: start, End: start + utf8.RuneCountInString(text[from:to])}
}

// A premise in the present tense can locate the actor only in the opening
// chapter. Later chapters may have a different actor doing the same thing.
func openingAssignment(req DraftRequest, task string, n names) *AssignedAction {
	if !atOpening.MatchString(req.ChapterTask) || len(req.Sources) > 0 && (!req.CheckLast || len(req.Sources) != 1 || req.Sources[0].Number != 1) {
		return nil
	}
	var found *AssignedAction
	var consumed int
	for _, part := range strings.FieldsFunc(req.Premise, func(r rune) bool { return strings.ContainsRune("，,。！；!;\n", r) }) {
		at := consumed + strings.Index(req.Premise[consumed:], part)
		consumed = at + len(part)
		m := sealingNow.FindStringSubmatch(part)
		if m == nil {
			continue
		}
		context := req.Premise[:at]
		if mark := strings.LastIndexAny(context, "。！；;!?？\n"); mark >= 0 {
			context = context[mark:]
		}
		if speculative.MatchString(context) || conditionalObject.MatchString(context) || strings.ContainsAny(context, "“”‘’「」『』\"") {
			continue
		}
		if found != nil || n[m[1]] == "" {
			return nil
		}
		cue := assignment(task, "premise", req.Premise, at, consumed, m[1])
		found = &cue
	}
	return found
}

func actionAssignments(req DraftRequest, n names) []AssignedAction {
	text := req.ChapterTask
	if text == "" || strings.ContainsAny(text, "？?“”「」『』\"") || conditionalObject.MatchString(text) {
		return nil
	}
	var out []AssignedAction
	for i, r := range assignedActions {
		matches := r.request.FindAllStringIndex(text, 2)
		if len(matches) != 1 {
			continue
		}
		a, b := matches[0][0], matches[0][1]
		task := text[a:b]
		left := text[:a]
		if at := strings.LastIndexAny(left, "。；;\n"); at >= 0 {
			_, w := utf8.DecodeRuneInString(left[at:])
			left = left[at+w:]
		}
		if avoidReveal.MatchString(left) || noAction.MatchString(left) || strings.Contains(left, "别") {
			continue
		}
		if at := strings.LastIndexAny(left, "，,"); at >= 0 {
			_, w := utf8.DecodeRuneInString(left[at:])
			left = left[at+w:]
		}
		if i == 0 && noNamedActor.MatchString(left) {
			if a := openingAssignment(req, task, n); a != nil {
				out = append(out, *a)
			}
			continue
		}
		pos := assignTo.FindStringSubmatchIndex(left)
		if pos == nil {
			pos = actorAtStart.FindStringSubmatchIndex(left)
		}
		if pos != nil {
			name := left[pos[2]:pos[3]]
			if !noNamedActor.MatchString(name) && (n[name] != "" || knownActor(name, n) && strings.Contains(req.Premise, name)) {
				out = append(out, assignment(task, "chapter_task", text, a-len(left)+pos[2], b, name))
			}
		}
	}
	return out
}

func observeActions(checks []AssignedAction, source DraftSource, n names) {
	if len(checks) == 0 || source.Text == "" {
		return
	}
	labels, clipped := n.labels()
	if clipped {
		return
	}
	for _, c := range checks {
		if _, ok := n[c.Actor]; !ok {
			labels = append(labels, c.Actor)
		}
	}
	for i, c := range checks {
		var done *regexp.Regexp
		for _, rule := range assignedActions {
			if rule.request.MatchString(c.Task) {
				done = rule.done
				break
			}
		}
		if done == nil {
			continue
		}
		count := 0
		narratedLines([]rune(source.Text), func(line string, start, end int) {
			action := done.FindStringIndex(line)
			if action == nil || historical.MatchString(line) || uncertainSubject.MatchString(line) {
				return
			}
			actor := namedPrefix(line, labels)
			if actor == "" || action[0] < len(actor) {
				return
			}
			before := line[len(actor):action[0]]
			if strings.HasPrefix(before, "的") || assignsOther.MatchString(before) || strings.ContainsAny(before, "他她我你") {
				return
			}
			for _, label := range labels {
				if strings.Contains(before, label) {
					return
				}
			}
			clause := before
			if k := strings.LastIndexAny(before, "，,"); k >= 0 {
				clause = before[k:]
			}
			if noAction.MatchString(clause) {
				return
			}
			count++
			if count > 1 || actor != c.Actor && n.resolve(actor) == n.resolve(c.Actor) {
				checks[i].Observed = nil
				return
			}
			checks[i].Observed = &ObjectProof{Version: source.Version, Name: actor, Quote: line, Start: start, End: end}
		})
		if count == 0 {
			checks[i].Observed = continuedAction(source, labels, done)
		}
	}
}

var actingSubject = regexp.MustCompile("^(?:站在|走到|走近|上前|抬手|伸手|俯身|转身|拿起|取出|掏出|从|把|将)")
var otherParticipant = regexp.MustCompile("别人|旁人|对方|那人|那位|有人|一个人|另一|几人|两人|众人|他人|一起|一同|身边|跟前|面前|同伴|伙计|掌柜|男人|女人|姑娘|少年|身后|转述|告诉|问道")

// A local pronoun chain is only usable when the paragraph opens with a
// single named subject performing an action and continues with the same
// pronoun. Never borrow the subject of a previous paragraph or dialogue.
func continuedAction(s DraftSource, labels []string, done *regexp.Regexp) *ObjectProof {
	var proof *ObjectProof
	offset := 0
	for _, line := range strings.Split(s.Text, "\n") {
		base := offset
		offset += utf8.RuneCountInString(line) + 1
		if utf8.RuneCountInString(line) > 140 || !done.MatchString(line) || strings.ContainsAny(line, "“”\"『』「」！!？?：:；;我你们") || historical.MatchString(line) || uncertainSubject.MatchString(line) || assignsOther.MatchString(line) || otherParticipant.MatchString(line) {
			continue
		}
		name := namedPrefix(line, labels)
		if name == "" || !actingSubject.MatchString(line[len(name):]) {
			continue
		}
		rest := line[len(name):]
		if containsWord(rest, labels) || strings.Contains(rest, "他") == strings.Contains(rest, "她") {
			continue
		}
		pronoun := "他"
		if strings.Contains(rest, "她") {
			pronoun = "她"
		}
		sentences := strings.Split(strings.TrimSuffix(line, "。"), "。")
		if len(sentences) < 2 || len(sentences) > 3 || strings.Count(rest, pronoun) < 2 || done.MatchString(sentences[0]) {
			continue
		}
		ok := true
		for _, sentence := range sentences[1:] {
			if !strings.HasPrefix(sentence, pronoun) || !actingSubject.MatchString(sentence[len(pronoun):]) {
				ok = false
				break
			}
		}
		last := sentences[len(sentences)-1]
		if !ok || !done.MatchString(last) || noAction.MatchString(last) || len(done.FindAllStringIndex(line, 2)) != 1 {
			continue
		}
		if proof != nil {
			return nil
		}
		quote := strings.TrimSuffix(line, "。")
		proof = &ObjectProof{Version: s.Version, Name: name, Quote: quote, Start: base, End: base + utf8.RuneCountInString(quote)}
	}
	return proof
}
