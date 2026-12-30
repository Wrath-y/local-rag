package storygraph

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// A single literal direction of payment, never a balance. Values retain the
// written numeral and unit. No exchange rates or net income are inferred.
type Payment struct {
	Pool    string   `json:"pool,omitempty"`
	Receipt *Receipt `json:"receipt,omitempty"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Amount  string   `json:"amount"`
	Action  string   `json:"action"`
	Quote   string   `json:"quote"`
	Start   int      `json:"start"`
	End     int      `json:"end"`
	NearEnd bool     `json:"near_end,omitempty"`
}

// A receipt is an observed action after a named payment, never a second sum.
type Receipt struct {
	Quote string `json:"quote"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

var receivedMoney = regexp.MustCompile(`^(?:伸手|双手|低头)?(?:接过|收下|接住|收好|接下)(?:了)?(?:那|这)?(?:一)?(?:笔|叠|袋|把|串|堆)?(?:零钱|铜钱|现金|银子|钱袋|银币|金币|钱)(?:[，,]|$)`)

func receiptIn(body []rune, to string, after, before int) *Receipt {
	if after >= before || after < 0 || after >= len(body) {
		return nil
	}
	var found *Receipt
	narratedLines(body, func(line string, start, _ int) {
		if start < after || start >= before || found != nil || !strings.HasPrefix(line, to) || refusedPayment.MatchString(line) {
			return
		}
		if m := receivedMoney.FindString(line[len(to):]); m != "" {
			q := to + strings.TrimRight(m, "，,")
			found = &Receipt{q, start, start + utf8.RuneCountInString(q)}
		}
	})
	return found
}

const maxPayments = 4
const payName = `([\p{Han}·]{2,6}?)`
const moneySum = `(?:[1-9][0-9]{0,8}|[一二三四五六七八九十百千零两万〇]{1,12})(?:文钱?|元钱?|块钱|两银子|两白银|枚铜钱|枚金币|枚银币|金币|银币|灵石|银元)`
const payVerb = `(?:分给|交给|还给|递给|转给|付给|给了|塞给|借给|送给|支付给|交还给|转交给)`

var (
	paymentPool     = regexp.MustCompile(`从(?:那|这)?(` + moneySum + `)(?:的钱|的收入)?[中里]`)
	paid            = regexp.MustCompile(`^` + payName + `(?:亲手|立即|当场|立刻|随即|直接|终于|又|再)?(?:把|将)(?:剩下的|那|这|整整|仅有的|手里的|手中的|一共)?(` + moneySum + `)(?:现金|学费|工钱|租金|银子|酬金|定钱|货款)?(?:直接|亲手|悄悄|轻轻地?)?(` + payVerb + `|推到|塞进|塞到|交到|放到|递到|放在)(?:了)?` + payName + `(手上|手里|手中|怀里|掌心|掌心里|口袋里)?$`)
	counted         = regexp.MustCompile(`^` + payName + `(?:收回手|低下头|点了点头|点点头)?[，,]?(?:从(?:那|这)?` + moneySum + `(?:的钱|的收入)?[中里][，,]?)?(?:仔细地?|精确地?|慢慢地?)?(?:掏出|取出|数出|拿出|点出)(?:了)?(` + moneySum + `)(?:现金)?[，,]?(` + payVerb + `)(?:了)?` + payName + `$`)
	frontPay        = regexp.MustCompile(`^` + payName + `(?:已经|已|当场|亲手|又|再)?(` + payVerb + `)(?:了)?` + payName + `(?:整整)?(` + moneySum + `)(?:现金|学费|工钱|房租|货款|定金|酬金)?$`)
	accepted        = regexp.MustCompile(`^` + payName + `从` + payName + `(?:手中|手里|那里|处)(接过|收下|拿到|收到|领到)(?:了)?(` + moneySum + `)(?:现金|工钱|酬金)?$`)
	nonPayment      = regexp.MustCompile("传言|以为|声称|会不会|起初|原先|原本|本该|本来|上次|前天|昨日|昨天|先前|刚才|估算|约好|假设|应该|明天|明日|看似|作势|如果|开价|打算|没有|拒收|没收下|不收|没接|未接|推回|还没|没给|收回去|曾把|曾将")
	distinctPayment = regexp.MustCompile("另一|另外|下一笔|第二|第三|下笔|这回|这次|再度|再次|接着|翌日|次日|隔日|几天后|后来|新一|新单|又|每月|每天|每次|还款|归还|退款|尾款|分期|定金|预付|退回|退还|继续|过后|重新|上回|回想|想起|回忆|补给|补上|补偿|随后|夜里|次月")
	paymentTerms    = regexp.MustCompile("钱|分账|收入|还款|给付|交付|退还|欠债|工钱|货款|学费|路费|剩余|结算|余款|报酬|利润|费用|开支|收支|支出|筹款|酬金|银子|灵石|金币|银币|" + moneySum)
)

func payee(label, premise string, n names) bool {
	if id, exists := n[label]; exists {
		return id != ""
	}
	return possibleName(label, n) && strings.Contains(premise, label)
}

// Each expression is anchored to both ends. A bare price quote or a vague
// recipient such as a pronoun must not become a transfer.
func parsePayment(line, premise string, n names) (Payment, bool) {
	var p Payment
	if misuse.MatchString(line) || pendingAction(line) || nonPayment.MatchString(line) || strings.ContainsAny(line, "？?") {
		return p, false
	}
	switch {
	case paid.MatchString(line):
		m := paid.FindStringSubmatch(line)
		if m[5] == "" && (strings.HasSuffix(m[3], "到") || m[3] == "塞进" || m[3] == "放在") {
			return p, false
		}
		p.From, p.Amount, p.Action, p.To = m[1], m[2], m[3], m[4]
	case counted.MatchString(line):
		m := counted.FindStringSubmatch(line)
		p.From, p.Amount, p.Action, p.To = m[1], m[2], m[3], m[4]
		if origin := paymentPool.FindStringSubmatch(line); origin != nil {
			p.Pool = origin[1]
		}
	case frontPay.MatchString(line):
		m := frontPay.FindStringSubmatch(line)
		p.From, p.Action, p.To, p.Amount = m[1], m[2], m[3], m[4]
	case accepted.MatchString(line):
		m := accepted.FindStringSubmatch(line)
		p.To, p.From, p.Action, p.Amount = m[1], m[2], m[3], m[4]
	default:
		return p, false
	}
	p.Quote = line
	return p, payee(p.From, premise, n) && payee(p.To, premise, n) && n.resolve(p.From) != n.resolve(p.To)
}

// A negative reaction is only relevant if it concerns this transfer.
// "没有多余的寒暄" after a completed payment is not a refusal.
var refusedPayment = regexp.MustCompile(`(?:拒绝|不肯|没(?:有)?|并未|未曾|不愿|不敢|不想|未能|不曾|不)(?:伸手|真的|肯|愿意|立即)?(?:接|收|领|拿|交|付|给|要)|拒收|退(?:给|还|回)|(?:推|塞|退)了?回|收回去|原来是假的|佯装|只是假设|并非事实`)

var unrelatedReply = regexp.MustCompile(`接(?:过)?(?:他|她|我|你|对方)?的?(?:话|电话|话茬|话头)|退回(?:了)?(?:街|屋|门|原地|原位|座位|铺|人群|墙|角落|身边)`)

// Share the same refusal boundary for a payment, an item and a fulfilled
// promise. An unrelated character's reply doesn't cancel this handoff.
func declinedTransfer(reply, to string, n names) bool {
	reply = strings.TrimLeft(reply, " ，,\t\n\r")
	match := refusedPayment.FindStringIndex(reply)
	if match == nil || unrelatedReply.MatchString(reply) {
		return false
	}
	actor := ""
	for label := range n {
		if len(label) > len(actor) && strings.HasPrefix(reply[:match[0]], label) {
			actor = label
		}
	}
	return actor == "" || n.resolve(actor) == n.resolve(to)
}

func declinedNext(body []rune, end int, to string, n names) bool {
	if end < 0 || end >= len(body) {
		return false
	}
	reply := strings.TrimSpace(string(body[end+1 : min(end+43, len(body))]))
	if i := strings.IndexAny(reply, "。！？；;!?\n"); i >= 0 {
		reply = reply[:i]
	}
	return declinedTransfer(reply, to, n)
}

func paymentUses(text string, n names, premise string) ([]Payment, bool) {
	if !paymentTerms.MatchString(text) {
		return nil, false
	}
	rs := []rune(text)
	var out []Payment
	clipped := false
	narratedLines(rs, func(line string, start, end int) {
		if start > 0 && strings.ContainsRune("：:", rs[start-1]) || !paymentTerms.MatchString(line) {
			return
		}
		// The actual handoff may precede a second subject's reaction.
		var p Payment
		var ok bool
		for i, r := range line + "。" {
			if !strings.ContainsRune("，,。", r) {
				continue
			}
			if p, ok = parsePayment(line[:i], premise, n); ok {
				break
			}
		}
		if !ok || declinedTransfer(line[len(p.Quote):], p.To, n) || declinedNext(rs, end, p.To, n) {
			return
		}
		p.Start, p.End = start, start+utf8.RuneCountInString(p.Quote)
		p.NearEnd = len(rs)-p.End <= 360
		if len(out) == maxPayments {
			out = out[1:]
			clipped = true
		}
		out = append(out, p)
	})
	if len(out) > 0 {
		latest := &out[len(out)-1]
		if latest.NearEnd {
			latest.Receipt = receiptIn(rs, latest.To, latest.End, min(latest.End+180, len(rs)))
		}
	}
	return out, clipped
}

type paymentPoint struct {
	ref    DraftRef
	number int
	p      Payment
}
type paymentTrail []paymentPoint

func (t *paymentTrail) add(s DraftSource, body string, n names, premise string, check bool, out *DraftResult) bool {
	if len(s.Payments) > maxPayments || s.PaymentsClipped && !s.Truncated {
		return false
	}
	last := -1
	for i, p := range s.Payments {
		if p.Start < 0 || p.Start < last || p.End <= p.Start || p.End > 100000 || p.End-p.Start > 140 || p.End-p.Start != utf8.RuneCountInString(p.Quote) {
			return false
		}
		last = p.End
		if r := p.Receipt; r != nil {
			if !p.NearEnd || i != len(s.Payments)-1 || r.Start < p.End || r.Start >= p.End+180 || r.End <= r.Start || r.End > 100000 || r.End-r.Start != utf8.RuneCountInString(r.Quote) || r.End-r.Start > 32 || !strings.HasPrefix(r.Quote, p.To) || receivedMoney.FindString(r.Quote[len(p.To):]) == "" {
				return false
			}
		}
		if body == "" {
			parsed, ok := parsePayment(p.Quote, premise, n)
			if !ok || parsed.From != p.From || parsed.To != p.To || parsed.Action != p.Action || parsed.Amount != p.Amount || parsed.Pool != p.Pool {
				return false
			}
		}
		ref := DraftRef{Version: s.Version, Index: i}
		for _, label := range []string{p.From, p.To} {
			if canonical := n.resolve(label); canonical != "" && canonical != label {
				out.Aliases[label] = canonical
			}
		}
		if !check {
			*t = append(*t, paymentPoint{ref, s.Number, p})
			continue
		}
		if i > 0 || s.PaymentsClipped || p.Start >= 240 || body == "" || len(*t) == 0 {
			continue
		}
		prior := (*t)[len(*t)-1]
		if prior.number+1 != s.Number || !prior.p.NearEnd || n.resolve(p.From) != n.resolve(prior.p.From) || n.resolve(p.To) != n.resolve(prior.p.To) || p.Amount != prior.p.Amount {
			continue
		}
		if distinctPayment.MatchString(string([]rune(body)[:p.End])) {
			continue
		}
		out.PaymentRepeats = append(out.PaymentRepeats, Conflict{Previous: prior.ref, Current: ref})
	}
	if check && body != "" && len(*t) > 0 && len(out.PaymentRepeats) == 0 && !s.PaymentsClipped {
		prior := (*t)[len(*t)-1]
		if prior.number+1 == s.Number && prior.p.Receipt != nil {
			rs := []rune(body)
			limit := min(len(rs), 160)
			if len(s.Payments) > 0 {
				limit = min(limit, s.Payments[0].Start)
			}
			if receipt := receiptIn(rs, prior.p.To, 0, limit); receipt != nil && !distinctPayment.MatchString(string(rs[:receipt.End])) {
				out.ReceiptEcho = receipt
			}
		}
	}
	return true
}

func (t paymentTrail) selectRefs(query, task string, n names, through int) ([]DraftRef, bool) {
	if len(t) == 0 {
		return nil, false
	}
	text := query + " " + task
	mentionsAmount := paymentTerms.MatchString(text)
	var result []DraftRef
	for i := len(t) - 1; i >= 0; i-- {
		point := t[i]
		p := point.p
		if point.number == through || mentionsAmount && (strings.Contains(text, p.Amount) || strings.Contains(text, n.resolve(p.From)) || strings.Contains(text, n.resolve(p.To)) || strings.Contains(text, p.From) || strings.Contains(text, p.To)) {
			if len(result) == 3 {
				return result, true
			}
			result = append(result, point.ref)
		}
	}
	return result, false
}
