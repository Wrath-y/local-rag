package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PremiseEvidence 是作者原文中的设想，永远不加入既有事实图。Due 只针对
// 作者明确点名本章落实的关系。Unclear 表示未找到对应措辞，不判定剧情真假。
type PremiseEvidence struct {
	Evidence
	Terms   []string `json:"terms,omitempty"`
	Due     bool     `json:"due,omitempty"`
	Unclear bool     `json:"unclear,omitempty"`
}

var (
	futureCue    = regexp.MustCompile("将|未来|终章|结局|日后|打算|最终|最后|随后|后来|有朝一日|接下来|即将|试图|必须|准备|那时才|第.{1,6}章|要让|不要|禁止|不能|冒充|才知道|若是|让.+(?:救|认|拜)")
	pastRelation = regexp.MustCompile("^([\\p{Han}·]{2,13}?)(曾经|曾|早年|当年|[一二三四五六七八九十百零两0-9]{1,5}年前)?(师承|拜师|救过|救下|救了|救出|收留|收养|背叛|帮助过|保护过)(?:了)?([\\p{Han}·]{2,13})$")
	profession   = regexp.MustCompile("^(?:男|女|老|年轻的)?(?:锁匠|木匠|铁匠|工匠|裁缝|掌柜|伙计|店主|老板娘|老板|船夫|船长|摆渡人|剑客|门主|捕快|捕头|镖师|将军|军师|医师|大夫|医生|律师|记者|侦探|警察|老师|师父|师傅|徒弟|学徒|少女|少年|妹妹|哥哥|弟弟|姐姐)([\\p{Han}·]{2,4})$")
	requiredVerb = regexp.MustCompile("交代|讲清|说清|说明|写清|写出|揭晓|认出|展现|体现|揭露|点明|揭开|揭穿|解释|确认|提到")
	avoidReveal  = regexp.MustCompile("不|勿|禁止|避免|隐瞒|保密|暗示|伏笔|暂缓|推迟|不要|以为|未能|尚未|是否|别让|假如|如果")
)

func roleName(term string, known names) string {
	if v, ok := known[term]; ok {
		if v == "" {
			return ""
		}
		return term
	}
	if m := profession.FindStringSubmatch(term); m != nil {
		term = m[1]
	}
	if !possibleName(term, known) || strings.ContainsAny(term, "要为得想会从由被替曾") {
		return ""
	}
	return term
}

func premiseLink(clause string, known names) (Link, bool) {
	if futureCue.MatchString(clause) || doubtful.MatchString(clause) {
		return Link{}, false
	}
	if m := pastRelation.FindStringSubmatch(clause); m != nil {
		if m[2] == "" && m[3] != "师承" && !strings.HasSuffix(m[3], "过") {
			return Link{}, false
		}
		from, to := roleName(m[1], known), roleName(m[4], known)
		return Link{from, m[3], to}, from != "" && to != "" && known.resolve(from) != known.resolve(to)
	}
	if !strings.Contains(clause, "的") || !strings.Contains(clause, "是") {
		return Link{}, false
	}
	l, ok := parseClause(clause, known)
	return l, ok && known.resolve(l.From) != known.resolve(l.To)
}
func variations(kind string) []string {
	switch kind {
	case "师承", "拜师", "徒弟", "弟子", "师父", "师傅", "师尊", "唯一师父":
		return []string{"师承", "师徒", "拜师", "为师", "徒弟", "徒儿", "弟子", "师父", "师傅", "师尊", "师门", "收徒", "为徒", "恩师", "门下"}
	case "救下", "救了", "救过", "救出":
		return []string{"救下", "救起", "救过", "救了", "救命", "救出", "救人", "救援", "救他", "救她", "救我", "搭救", "相救", "拉上岸", "捞上来"}
	}
	return []string{kind}
}
func containsWord(line string, terms []string) bool {
	for _, w := range terms {
		if strings.Contains(line, w) {
			return true
		}
	}
	return false
}
func authorEvidence(req DraftRequest, known names) ([]PremiseEvidence, bool) {
	runes := []rune(req.Premise)
	start := 0
	entries := []PremiseEvidence{}
	seen := map[Link]bool{}
	uncertain := false
	for i := 0; i <= len(runes); i++ {
		r := '。'
		if i < len(runes) {
			r = runes[i]
		}
		if !strings.ContainsRune("，。！？；,.;!?\n", r) {
			continue
		}
		l, end := start, i
		start = i + 1
		for l < end && unicode.IsSpace(runes[l]) {
			l++
		}
		for end > l && unicode.IsSpace(runes[end-1]) {
			end--
		}
		clause := string(runes[l:end])
		uncertain = uncertain || doubtful.MatchString(clause) || futureCue.MatchString(clause) || strings.ContainsAny(clause, "“”‘’「」\\\"")
		skip := uncertain || r == '?' || r == '？' || end-l > 160
		if r != '，' && r != ',' {
			uncertain = false
		}
		if skip || clause == "" {
			continue
		}
		link, ok := premiseLink(clause, known)
		if !ok || seen[link] {
			continue
		}
		seen[link] = true
		for _, s := range []string{link.From, link.To} {
			if _, ok := known[s]; !ok {
				known.add(s, s)
			}
		}
		e := PremiseEvidence{Evidence: Evidence{Link: link, Quote: clause, Start: l, End: end}}
		for _, task := range strings.Split(req.ChapterTask, "；") {
			if !avoidReveal.MatchString(task) && requiredVerb.MatchString(task) && strings.Contains(task, link.From) && strings.Contains(task, link.To) && containsWord(task, variations(link.Type)) {
				e.Due = true
				if req.CheckLast {
					body := req.Sources[len(req.Sources)-1].Text
					// Merely saying “师徒关系” leaves the direction unspecified.
					for _, word := range variations(link.Type) {
						if word != "师徒" && supportsTerm(body, word) && len(e.Terms) < 8 {
							e.Terms = append(e.Terms, word)
						}
					}
					e.Unclear = body != "" && len(e.Terms) == 0
				}
				break
			}
		}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Due != b.Due {
			return a.Due
		}
		uses := func(e PremiseEvidence) bool {
			return strings.Contains(req.Query, e.From) || strings.Contains(req.Query, e.To)
		}
		return uses(a) && !uses(b)
	})
	return entries[:min(4, len(entries))], len(entries) > 4
}

func validPremise(r DraftRequest) bool {
	return utf8.RuneCountInString(r.Premise) <= 8000 && utf8.RuneCountInString(r.ChapterTask) <= 512
}
