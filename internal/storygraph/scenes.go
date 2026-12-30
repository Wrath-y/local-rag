package storygraph

import (
	"regexp"
	"strings"
	"unicode"
)

// 场景动作只表达句中当下的互动。两人必须具名，主语从分句开头
// 明确引入，遇到推测、否定、换主语或对白即放弃，不据此继续走图。
var (
	scenePosition = regexp.MustCompile(`(挡在|拦在|站在|走到|退到|护在|站到|走近|跑到)([\p{Han}·]{2,6}?)(面前|跟前|身边|身前|身旁|身后|背后|旁边|眼前)$`)
	sceneObject   = regexp.MustCompile(`(塞回|递到|放到|放在|推到|交到|塞进|塞到)([\p{Han}·]{2,6}?)(手里|手中|掌心|面前|眼前|脚边|怀里)$`)
	sceneGaze     = regexp.MustCompile(`^(?:的目光|的视线|的眼神)?(?:抬眼|转头|抬头|转身|侧头|低头|扭头|回头|抬起头|回过头|转过头|忽然|立刻|静静地|紧紧|只是|又)?(看向|望向|看着|望着|盯着|紧盯着|直视着|直视|扫过|转向|瞥向|瞪着|看了看|紧盯|看了眼)(?:了)?([\p{Han}·]{2,6}?)(?:的(?:手|脸|侧脸|背影|手腕|眼睛)|一眼)?$`)
	sceneDirected = regexp.MustCompile(`(递给|推向|交给|塞给|还给|留给|举向|抛给|扔给|送到|扶起|拉住|抓住|拽住|叫住|护住|推开|按住|抱住|搀住|搀扶|拦住|拍了拍|扶住|拉起|推了推|拽了拽|拉了拉|提醒|警告|问起|质问)(?:了)?([\p{Han}·]{2,6}?)(?:的(?:手|手背|胳膊|手腕|衣角|衣袖|袖口|肩膀|肩|肩头))?$`)
	switchCue     = regexp.MustCompile("他|她|它|别人|有人|那人|对方|掌柜|伙计|姑娘|少年|师父|师傅|师兄|师弟|妹妹|哥哥|忽听|只见|看见|听见|想到|听到|试图|似要|阻止|拒绝|不肯|不能|未能|打算|想要|差点|不敢|不曾|并不|并没|并未|准备|过后|恰好有")
)

func sceneProse(line string, labels []string, n names) (Link, bool) {
	from := ""
	for _, who := range labels {
		if len(who) > len(from) && strings.HasPrefix(line, who) {
			from = who
		}
	}
	if from == "" || doubtful.MatchString(line) {
		return Link{}, false
	}
	rest := line[len(from):]
	if switchCue.MatchString(rest) || strings.ContainsAny(rest, "未不想被让假却无曾敢或") || pendingAction(rest) {
		return Link{}, false
	}
	for _, pattern := range []*regexp.Regexp{scenePosition, sceneObject, sceneDirected, sceneGaze} {
		idx := pattern.FindStringSubmatchIndex(rest)
		if idx == nil {
			continue
		}
		prefix := rest[:idx[0]]
		// A possessive phrase or a new named actor can make the original
		// subject ambiguous. Restrict longer prefixes to continuing actions.
		if prefix != "" && (strings.HasPrefix(prefix, "的") || strings.ContainsAny(prefix, "和与跟向请") || !strings.ContainsAny(prefix, "，把将") && len([]rune(prefix)) > 6) {
			continue
		}
		other := false
		for _, name := range labels {
			if strings.Contains(prefix, name) {
				other = true
				break
			}
		}
		if other {
			continue
		}
		to := rest[idx[4]:idx[5]]
		if n[to] == "" || n[from] == n[to] {
			continue
		}
		typ := rest[idx[2]:idx[3]]
		if len(idx) > 6 {
			typ += "…" + rest[idx[6]:idx[7]]
		}
		return Link{from, typ, to}, true
	}
	return Link{}, false
}

func sceneInteractions(text string, n names, links []Evidence) ([]Evidence, bool) {
	if len(n) < 2 {
		return links, false
	}
	labels, clipped := n.labels()
	type key struct{ a, b string }
	seen := map[key]bool{}
	for _, e := range links {
		seen[key{n.resolve(e.From), n.resolve(e.To)}] = true
	}
	runes := []rune(text)
	start, quotes, count := 0, 0, 0
	for i := 0; i <= len(runes); i++ {
		ch := '。'
		if i < len(runes) {
			ch = runes[i]
		}
		switch ch {
		case '“', '‘', '「', '『':
			quotes++
			start = i + 1
			continue
		case '”', '’', '」', '』':
			if quotes > 0 {
				quotes--
			}
			start = i + 1
			continue
		case '"':
			quotes = 1 - min(1, quotes)
			start = i + 1
			continue
		}
		if quotes > 0 || !strings.ContainsRune("。！？；：\n\r.!?;:，,", ch) {
			continue
		}
		left, right := start, i
		if ch != '，' && ch != ',' {
			start = i + 1
		}
		if right-left < 5 || right-left > 100 || ch == '?' || ch == '？' {
			continue
		}
		for left < right && unicode.IsSpace(runes[left]) {
			left++
		}
		for right > left && unicode.IsSpace(runes[right-1]) {
			right--
		}
		line := string(runes[left:right])
		link, ok := sceneProse(line, labels, n)
		if !ok {
			continue
		}
		k := key{n[link.From], n[link.To]}
		if seen[k] {
			continue
		}
		if count >= 4 || len(links) >= MaxSourceLinks {
			return links, true
		}
		seen[k] = true
		count++
		links = append(links, Evidence{Link: link, Start: left, End: right, Quote: line, Scene: true})
	}
	return links, clipped
}
