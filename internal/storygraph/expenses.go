package storygraph

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// An expense names the person the charge belongs to. Someone else may
// supply the money. Never accumulate a wallet balance from these observations.
type Expense struct {
	Kind    string `json:"kind"`
	Person  string `json:"person"`
	Agent   string `json:"agent,omitempty"`
	Purpose string `json:"purpose"`
	Period  string `json:"period,omitempty"`
	Amount  string `json:"amount"`
	Quote   string `json:"quote"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

const maxExpenses = 4
const feePurpose = `学费|房租|药费|医药费|诊金|诊费|手术费|路费|船费|赎金|欠款|货款|尾款|定金|账款`
const feePeriod = `(本期|这期|本月|这个月|这次|本学期|这学期|那笔|这笔|今年|本年|第[一二三四五六七八九十0-9]{1,3}期|[一二三四五六七八九十0-9]{1,3}月)?`
const feeAction = `(攒够|凑够|筹齐|凑齐|备齐|存够|攒足|交清|缴清|付清|还清|结清|收回|拿回|退回|退还|没交|未交|没缴|未缴|未付|没付|没还|未还|尚欠)`
const feeSubject = `^(?:` + payName + `(?:替|帮|为))?` + payName
const feeAmount = `(` + moneySum + `)(?:的)?(` + feePurpose + `)`

var (
	feeTerms       = regexp.MustCompile(feePurpose)
	feeState       = regexp.MustCompile(feeSubject + `的` + feePeriod + `(?:的)?(` + feePurpose + `)(?:一共|总共|总计|合计)?(是|要|需|为|还差|只差|差|还缺|还欠|欠|尚欠)(?:了)?(` + moneySum + `)$`)
	feeActionFirst = regexp.MustCompile(feeSubject + `(?:已经|终于|刚刚|刚|已|现已|仍然|还|尚|确实)?` + feeAction + `(?:了)?` + feePeriod + `(?:的)?` + feeAmount + `$`)
	feeActionLast  = regexp.MustCompile(feeSubject + `的` + feePeriod + `(?:的)?` + feeAmount + `(?:已经|终于|刚刚|刚|已|现已|仍然|还|尚|被)?` + feeAction + `(?:了)?$`)
)

func feeKind(action string) string {
	switch action {
	case "凑够", "攒够", "筹齐", "凑齐", "备齐", "存够", "攒足":
		return "funded"
	case "交清", "缴清", "付清", "还清", "结清":
		return "settled"
	case "收回", "拿回", "退回", "退还":
		return "returned"
	case "未交", "没交", "没缴", "未缴", "未付", "没付", "没还", "未还":
		return "unpaid"
	case "还差", "只差", "差", "还缺", "还欠", "欠", "尚欠":
		return "shortfall"
	case "是", "要", "需", "为":
		return "amount"
	}
	return ""
}

func expenseLine(line, premise string, n names) (Expense, bool) {
	var e Expense
	if !feeTerms.MatchString(line) || pendingAction(line) || misuse.MatchString(strings.ReplaceAll(strings.ReplaceAll(line, "还没交", "未交"), "还没付", "未付")) || utf8.RuneCountInString(line) > 100 {
		return e, false
	}
	if m := feeState.FindStringSubmatch(line); m != nil {
		e.Agent, e.Person, e.Period, e.Purpose, e.Kind, e.Amount = m[1], m[2], m[3], m[4], feeKind(m[5]), m[6]
		if e.Agent != "" {
			return e, false
		}
	} else if m := feeActionFirst.FindStringSubmatch(line); m != nil {
		e.Agent, e.Person, e.Kind, e.Period, e.Amount, e.Purpose = m[1], m[2], feeKind(m[3]), m[4], m[5], m[6]
	} else if m := feeActionLast.FindStringSubmatch(line); m != nil {
		e.Agent, e.Person, e.Period, e.Amount, e.Purpose, e.Kind = m[1], m[2], m[3], m[4], m[5], feeKind(m[6])
		if e.Agent != "" {
			return e, false
		}
	} else {
		return e, false
	}
	e.Quote = line
	return e, e.Kind != "" && payee(e.Person, premise, n) && (e.Agent == "" || payee(e.Agent, premise, n) && n.resolve(e.Agent) != n.resolve(e.Person))
}
func expenses(text, premise string, n names) ([]Expense, bool) {
	if !feeTerms.MatchString(text) || !paymentTerms.MatchString(text) {
		return nil, false
	}
	rs := []rune(text)
	var out []Expense
	narratedLines(rs, func(line string, a, b int) {
		if len(out) > maxExpenses || a > 0 && strings.ContainsRune("：:", rs[a-1]) {
			return
		}
		if e, ok := expenseLine(line, premise, n); ok {
			e.Start, e.End = a, b
			out = append(out, e)
		}
	})
	return out[:min(len(out), maxExpenses)], len(out) > maxExpenses
}

// The amount due and the shortfall answer different questions. A statement
// about one never overwrites the other. An explicit refund ends a settlement.
type feeKey struct{ person, purpose, period string }
type expensePoint struct {
	ref    DraftRef
	number int
	event  Expense
}
type expenseRecord struct{ price, status expensePoint }
type expenseHistory map[feeKey]expenseRecord

func (h expenseHistory) add(s DraftSource, n names, premise string, candidate bool, out *DraftResult) bool {
	if len(s.Expenses) > maxExpenses || s.ExpensesClipped && (!s.Truncated || len(s.Expenses) != maxExpenses) {
		return false
	}
	// A clipped chapter may have returned or replaced a prior charge.
	// Do not compare a future payment across this blind spot.
	if s.ExpensesClipped && !candidate {
		clear(h)
	}
	recovered := map[feeKey]bool{}
	for i, e := range s.Expenses {
		if e.Start < 0 || e.End <= e.Start || e.End > 100000 || e.End-e.Start != utf8.RuneCountInString(e.Quote) || i > 0 && s.Expenses[i-1].End > e.Start {
			return false
		}
		parsed, ok := expenseLine(e.Quote, premise, n)
		parsed.Start, parsed.End = e.Start, e.End
		if !ok || parsed != e {
			return false
		}
		if s.ExpensesClipped {
			continue
		}
		person := n.resolve(e.Person)
		if person != e.Person {
			out.Aliases[e.Person] = person
		}
		if e.Agent != "" && n.resolve(e.Agent) != e.Agent {
			out.Aliases[e.Agent] = n.resolve(e.Agent)
		}
		k := feeKey{person, e.Purpose, e.Period}
		r := h[k]
		ref := DraftRef{Version: s.Version, Index: i}
		cur := expensePoint{ref, s.Number, e}
		if e.Kind == "amount" {
			if !candidate {
				r.price = cur
				h[k] = r
			}
			continue
		}
		if candidate {
			// Compare only the same person, explicitly scoped bill, exact amount
			// and currency. A shortfall is not a bill or a financial assertion.
			prior := r.status
			if e.Kind == "returned" {
				recovered[k] = true
			}
			if !recovered[k] && e.Period != "" && prior.event.Kind == "settled" && prior.event.Amount == e.Amount && (e.Kind == "settled" || e.Kind == "unpaid") && prior.number+12 >= s.Number && prior.number < s.Number && len(out.ExpenseChecks) < 2 {
				out.ExpenseChecks = append(out.ExpenseChecks, Conflict{Previous: prior.ref, Current: ref})
			}
			continue
		}
		r.status = cur
		h[k] = r
	}
	return true
}
func (h expenseHistory) refs(query, task string, through int) ([]DraftRef, bool) {
	if len(h) == 0 {
		return nil, false
	}
	type scored struct {
		expensePoint
		score int
	}
	text := query + " " + task
	var rows []scored
	for k, row := range h {
		for _, p := range []expensePoint{row.status, row.price} {
			if p.ref.Version == "" {
				continue
			}
			score := 0
			if p.number == through {
				score++
			}
			if strings.Contains(text, k.purpose) {
				score += 4
			}
			if strings.Contains(task, k.purpose) {
				score += 5
			}
			if score == 0 {
				continue
			}
			if strings.Contains(text, k.person) {
				score += 2
			}
			if p.event.Kind != "amount" {
				score++
			}
			rows = append(rows, scored{p, score})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.number != b.number {
			return a.number > b.number
		}
		return a.ref.Index > b.ref.Index
	})
	var out []DraftRef
	for _, p := range rows[:min(3, len(rows))] {
		out = append(out, p.ref)
	}
	return out, len(rows) > 3
}
