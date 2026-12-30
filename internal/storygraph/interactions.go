package storygraph

import (
	"regexp"
	"strings"
)

// 只在两端都有明确名字的叙述中识别物品交接、求助等有向动作。
// 记录的谓词保留原文。这里的赠予、托付不推导亲疏、阵营或所有权。
var (
	handover = regexp.MustCompile("^" + person + "(?:把|将)([^的把将被给未不让想，。！？]{1,16}?)(递给|还给|交给|转交给|借给|让给|送给|托付给|卖给|留给|塞给|递还给)(?:了)?" + person + "$")
	address  = regexp.MustCompile("^" + person + "(向|对|朝)" + person + "(求救|求助|道歉|认错|行礼|求饶|求婚|发誓|借钱|表白|点头|摇头)(?:了)?$")
	exchange = regexp.MustCompile("^" + person + "(从)" + person + "((?:手中|手里|那里)(?:接过|接回|拿走|抢走|夺走|买下|取回|借来))(?:了)?[^，。！？]{1,16}$")
	kinName  = regexp.MustCompile("^" + person + "的" + kin + person + "(?:走来|进门|开口|说|问|来了|站起身|点头|摇头)?$")
	contact  = regexp.MustCompile("^" + person + "(?:轻轻|悄悄|亲手|一把|紧紧|连忙|低声)?(拉住|抓住|抱住|拦住|抱起|扶住|扶起|拽住|拍了拍|握住|推开|牵住|挡住|叫住|唤住|追上|质问|追问|劝住|威胁|提醒|安慰|叫醒|搀扶|搀住)(?:了)?" + person + "(?:的(?:手|手腕|肩膀|肩|胳膊|衣袖|衣角|袖子))?$")
)

func interaction(s string, known names) (Link, bool) {
	var link Link
	switch {
	case strings.ContainsAny(s, "把将") && strings.Contains(s, "给"):
		if m := handover.FindStringSubmatch(s); m != nil && !strings.ContainsAny(m[2], "他她你我") {
			link = Link{m[1], m[3], m[4]}
		}
	case strings.Contains(s, "从"):
		if m := exchange.FindStringSubmatch(s); m != nil {
			link = Link{m[1], m[2] + "…" + m[4], m[3]}
		}
	case strings.ContainsAny(s, "向对朝"):
		if m := address.FindStringSubmatch(s); m != nil {
			link = Link{m[1], m[2] + "…" + m[4], m[3]}
		}
	default:
		if m := kinName.FindStringSubmatch(s); m != nil && known[m[3]] != "" {
			link = Link{m[1], m[2], m[3]}
		} else if m := contact.FindStringSubmatch(s); m != nil {
			link = Link{m[1], m[2], m[3]}
		}
	}
	return link, link.From != "" && known[link.From] != "" && known[link.To] != "" && known[link.From] != known[link.To]
}
