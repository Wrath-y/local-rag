package storygraph

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// OrderCheck is a requested pair of separate actions, not a ledger entry.
// A missing proof means the current text could not be reliably attributed.
type OrderCheck struct {
	Task            string      `json:"task"`
	Item            string      `json:"item"`
	Unit            string      `json:"unit"`
	PaidQuantity    int         `json:"paid_quantity"`
	OrderedQuantity int         `json:"ordered_quantity"`
	Paid            *OrderProof `json:"paid,omitempty"`
	Ordered         *OrderProof `json:"ordered,omitempty"`
}

type OrderProof struct {
	Version string `json:"version"`
	Actor   string `json:"actor"`
	Quote   string `json:"quote"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

const orderNumber = "(?:[1-9][0-9]?|[一二两三四五六七八九]?十[一二三四五六七八九]?|[一二两三四五六七八九])"
const orderUnit = "(碗|份|杯|个|件|盘)"
const orderItem = "(?:面条|面|馄饨|包子|饺子|茶|咖啡|饭|菜|汤|酒)"
const product = "([\\p{Han}]{0,2}?" + orderItem + ")"
const customer = "(?:那位|这位|那名|这名|一位|一个|一名)?(?:客人|顾客|来客|食客|旅客)"
const paidWords = "(?:当场|直接|亲手|先|已经)?(?:付了|付清了|交了|支付了|付清|交清)"
const orderedWords = "(?:只|仅|最终只|最终仅|又|再)?(?:点了|要了|点|要)"
const paidEnd = "(?:的)?(?:钱|费用|价钱)"

var orderTaskPattern = regexp.MustCompile("(?:有)?" + customer + "(?:当场|亲手|直接)?付(?:了)?(" + orderNumber + ")" + orderUnit + product + "(?:的)?钱[，,]?(?:却|但|而)(?:只|仅)点(?:了)?(" + orderNumber + ")" + orderUnit + product + "?(?:$|[，,])")
var orderExplicitName = regexp.MustCompile("^" + customer)
var orderChange = regexp.MustCompile("退钱|退款|拒收|改口|改点|取消订单|账单有误|(?:没有|没|未|不曾)(?:实际|真的|当场)?(?:付钱|付了|付款|点餐|点单|点[过了]?" + orderNumber + ")|(?:钱|款|钞票)[^。！？]{0,8}(?:收回|拿回|退回|找回)|(?:收回|拿回|退回|找回)[^。！？]{0,8}(?:钱|款|钞票)")
var payLine = regexp.MustCompile("^" + paidWords + "(" + orderNumber + ")" + orderUnit + product + paidEnd + "$")
var pickLine = regexp.MustCompile("^" + orderedWords + "(" + orderNumber + ")" + orderUnit + product + "$")
var oneLine = regexp.MustCompile("^" + paidWords + "(" + orderNumber + ")" + orderUnit + product + paidEnd + "[，,](?:却|但|而)?(?:只|仅)点(?:了)?(" + orderNumber + ")" + orderUnit + product + "?$")
var settlement = regexp.MustCompile("找零|小票|钱包|钱盒|零钱|铜钱|钞票|纸币|银子|收下.{0,4}(?:元|文|钱)|找了.{0,4}(?:元|文|钱)")
var notSettlement = regexp.MustCompile("点了|下单|买了|走出|转身|离开|次日|昨天|当年|后来|[“”「」『』\"？！?]")

func orderInteger(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if s == "两" {
		return 2
	}
	digit := func(token string) int {
		if token == "" {
			return 0
		}
		if token == "两" {
			return 2
		}
		for i, ch := range []rune("零一二三四五六七八九") {
			if string(ch) == token {
				return i
			}
		}
		return -1
	}
	if a, b, ok := strings.Cut(s, "十"); ok {
		x := 1
		if a != "" {
			x = digit(a)
		}
		return x*10 + digit(b)
	}
	return digit(s)
}

func orderChecks(task string, source DraftSource, known names) []OrderCheck {
	if !strings.Contains(task, "付") || !strings.Contains(task, "点") {
		return nil
	}
	var out []OrderCheck
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(task, func(r rune) bool { return strings.ContainsRune("。；;!！\n", r) }) {
		if conditionalObject.MatchString(part) || strings.ContainsAny(part, "“”「」『』\"？?") {
			continue
		}
		for _, m := range orderTaskPattern.FindAllStringSubmatch(part, 4) {
			prefix, _, _ := strings.Cut(part, m[0])
			if avoidReveal.MatchString(prefix) || strings.ContainsAny(prefix, "不未勿别没") || m[2] != m[5] || m[6] != "" && m[3] != m[6] {
				continue
			}
			clause := strings.TrimRight(m[0], "，,")
			if seen[clause] {
				continue
			}
			seen[clause] = true
			a, b := orderInteger(m[1]), orderInteger(m[4])
			if a <= 0 || b <= 0 || a == b {
				continue
			}
			c := OrderCheck{Task: clause, Item: m[3], Unit: m[2], PaidQuantity: a, OrderedQuantity: b}
			if source.Text != "" {
				c.Paid, c.Ordered = orderEvidence(c, source, known)
			}
			out = append(out, c)
			if len(out) == 3 {
				return out
			}
		}
	}
	return out
}

// Allow a cashier to make change between a payment and the actual order.
// Do not connect two customers or fill in a price from a menu.
func settlementOnly(text string) bool {
	if utf8.RuneCountInString(text) > 120 {
		return false
	}
	s := strings.Trim(text, "。！；;! \t\n\r")
	if s == "" {
		return strings.Count(text, "\n") <= 2
	}
	if strings.Count(text, "\n") > 2 || utf8.RuneCountInString(s) > 120 || notSettlement.MatchString(s) {
		return false
	}
	for _, clause := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("。；;\n", r) }) {
		if strings.TrimSpace(clause) != "" && !settlement.MatchString(clause) {
			return false
		}
	}
	return true
}
func orderEvidence(c OrderCheck, src DraftSource, known names) (*OrderProof, *OrderProof) {

	labels, clipped := known.labels()
	if clipped {
		return nil, nil
	}
	var paid, ordered *OrderProof
	var payItem, pickItem string
	invalid := false
	body := []rune(src.Text)
	narratedLines(body, func(line string, a, b int) {
		if a > 0 && strings.ContainsRune("：:", body[a-1]) {
			return
		}
		if invalid {
			return
		}
		// Quoted shop policy and other tables' refunds are not cancellations
		// of this transaction. A competing anonymous order is still ambiguous.
		if strings.HasPrefix(line, "另一") || strings.HasPrefix(line, "隔壁桌") || strings.HasPrefix(line, "邻桌") {
			if strings.Contains(line, c.Item) && strings.ContainsAny(line, "点付") {
				invalid = true
			}
			return
		}
		if orderChange.MatchString(line) && !strings.Contains(line, "不退款") && !strings.Contains(line, "不退钱") {
			invalid = true
			return
		}
		if !strings.Contains(line, c.Item) {
			return
		}
		actor := namedPrefix(line, labels)
		if actor == "" {
			actor = orderExplicitName.FindString(line)
		}
		if actor == "" {
			return
		}
		rest := line[len(actor):]
		proof := &OrderProof{Version: src.Version, Actor: actor, Quote: line, Start: a, End: b}
		if m := oneLine.FindStringSubmatch(rest); m != nil {
			if paid != nil || ordered != nil || m[2] != c.Unit || m[5] != c.Unit || orderInteger(m[1]) != c.PaidQuantity || orderInteger(m[4]) != c.OrderedQuantity || m[6] != "" && m[3] != m[6] {
				invalid = true
				return
			}
			paid, ordered = proof, proof
			payItem, pickItem = m[3], m[3]
		} else if m := payLine.FindStringSubmatch(rest); m != nil {
			if paid != nil || m[2] != c.Unit || orderInteger(m[1]) != c.PaidQuantity {
				invalid = true
				return
			}
			paid, payItem = proof, m[3]
		} else if m := pickLine.FindStringSubmatch(rest); m != nil {
			if ordered != nil || m[2] != c.Unit || orderInteger(m[1]) != c.OrderedQuantity {
				invalid = true
				return
			}
			ordered, pickItem = proof, m[3]
		}
	})
	if invalid || paid == nil || ordered == nil || paid.Actor != ordered.Actor || payItem != pickItem || !strings.HasSuffix(payItem, c.Item) {
		return nil, nil
	}
	if paid != ordered {
		a, b := paid, ordered
		if a.Start > b.Start {
			a, b = b, a
		}
		if a.End > b.Start || !settlementOnly(string(body[a.End:b.Start])) {
			return nil, nil
		}
	}
	return paid, ordered
}
