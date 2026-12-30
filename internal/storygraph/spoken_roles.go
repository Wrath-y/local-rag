package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// A person introduced by an event role can supply a name without proving
// the identity on a document. Keep that distinct from a narrator's assertion.
const speechTag = `(?:低声|小声|轻声|大声|缓缓|终于|忽然|冷冷|随即|郑重)?(?:说|说道|开口道|开口|答道|应道|回答|回答道|承认|解释)`

var (
	introduction = regexp.MustCompile(`(` + roleTerm + `)(?:` + speechTag + `|(?:点点头|笑了笑|笑了|点了点头|摇了摇头|摇头|抬起头|抬眼|停了一下|顿了顿)(?:[，,](?:笑声|声音|语气|目光|神色|嗓音)[^“”「」:：。！？!?说问答]{0,16})?)[：:，,。][“「"](?:我叫|我名叫|我的名字是|我的姓名是)([\p{Han}·]{2,6})[。！!.][”」"]`)
	// A gaze alone does not attribute speech. Accept a second line of the
	// same speaker only with a voice marker and no switch of speaker.
	priorSpeaker = regexp.MustCompile(`([\p{Han}·]{2,6}?)(?:(?:(?:对|向)[\p{Han}·]{2,6})?` + speechTag + `[：:，,]|(?:直视|看着|盯着|看向|望着)(?:了)?[\p{Han}·]{2,6}[，,](?:语气|声音|嗓音|声调)[^“”「」:：。！？!?说问答他她]{1,30}。)[“「"]我(` + personalAct + `)(?:[，。！,!.][^\n“”「」"]{0,70})?[”」"]`)
	laterTag     = regexp.MustCompile(`^[\p{Han}·]{2,6}?` + speechTag)
	otherSource  = regexp.MustCompile("转述|重复|复述|听说|听见|引用|假装|冒充|谎称|质问|回忆|记起|学着|学了|传来|梦见|写道|念道|读出|作假|模仿|只是猜|还没|并没|骗人|说谎|玩笑|[？?]")
)

func utteranceBoundary(line string, i int) bool {
	if i == 0 {
		return true
	}
	prev, _ := utf8.DecodeLastRuneInString(line[:i])
	return strings.ContainsRune("。！？!?;；”」", prev)
}

func speechClaim(s string, n names) (Trace, bool) {
	if utf8.RuneCountInString(s) > 160 || otherSource.MatchString(s) {
		return Trace{}, false
	}
	if m := introduction.FindStringSubmatch(s); m != nil && m[0] == s && knownActor(m[2], n) {
		return Trace{Kind: "introduction", Actor: m[2], Topic: m[1], Quote: s}, true
	}
	if m := priorSpeaker.FindStringSubmatch(s); m != nil && m[0] == s && knownActor(m[1], n) {
		// Negating a reason does not negate the act itself.
		if strings.Contains(strings.ReplaceAll(s, "不是为了", ""), "不是") || strings.ContainsAny(m[1], "说问答") {
			return Trace{}, false
		}
		return Trace{Kind: "claim", Actor: m[1], Topic: m[2], Quote: s}, true
	}
	return Trace{}, false
}
func spokenRoles(line string, offset int, n names, visit func(Trace)) {
	for _, pattern := range []*regexp.Regexp{introduction, priorSpeaker} {
		for _, m := range pattern.FindAllStringIndex(line, 6) {
			if !utteranceBoundary(line, m[0]) || laterTag.MatchString(line[m[1]:]) {
				continue
			}
			s := line[m[0]:m[1]]
			if pattern == priorSpeaker && strings.ContainsAny(s, "视着望盯") && !strings.ContainsAny(s, "：:") &&
				(m[0] == 0 || !strings.HasSuffix(line[:m[0]], "”") && !strings.HasSuffix(line[:m[0]], "」")) {
				continue
			}
			c, ok := speechClaim(s, n)
			if !ok {
				continue
			}
			visit(traceRange(line, m[0], m[1], offset, c.Kind, c.Actor, c.Topic))
		}
	}
}
