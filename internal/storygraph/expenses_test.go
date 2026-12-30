package storygraph

import (
	"strings"
	"testing"
)

var feeNames = []Name{{Canonical: "周芹", Aliases: []string{"阿芹"}}, {Canonical: "周砚"}, {Canonical: "沈棠"}}

func TestExpenseStatusDistinguishesBillShortfallAndSettlement(t *testing.T) {
	const intro = "🪶。周芹的本学期学费是三十文。周芹的本学期学费还差十文。"
	q := DraftRequest{Characters: feeNames, ChapterTask: "查清周芹学费的进度", Sources: []DraftSource{version(1, intro)}}
	r, err := Draft(t.Context(), "n", q)
	if err != nil || len(r.ExpenseRefs) != 2 || len(r.Updates[0].Expenses) != 2 {
		t.Fatal(err, r)
	}
	price, short := r.Updates[0].Expenses[0], r.Updates[0].Expenses[1]
	if price.Kind != "amount" || short.Kind != "shortfall" || price.Amount != "三十文" || short.Amount != "十文" || string([]rune(intro)[short.Start:short.End]) != short.Quote || price.Period != "本学期" || price.Person != "周芹" || r.ExpenseRefs[0].Index != 1 {
		t.Fatal(price, short, r.ExpenseRefs)
	}
	history := append([]DraftSource(nil), r.Updates...)
	q.Sources = append(history, version(3, "周砚替周芹凑齐了本学期三十文学费。"))
	r, err = Draft(t.Context(), "n", q)
	if err != nil || len(r.ExpenseRefs) != 2 || len(r.Updates) != 1 || len(r.Updates[0].Expenses) != 1 || r.Updates[0].Expenses[0].Kind != "funded" || r.Updates[0].Expenses[0].Agent != "周砚" {
		t.Fatal("raising money does not settle a bill", r, err)
	}
	history = append(history, r.Updates...)
	q.Sources = append(history, version(5, "阿芹交清了本学期三十文学费。"))
	r, err = Draft(t.Context(), "n", q)
	if err != nil || len(r.ExpenseRefs) != 2 || r.Updates[0].Expenses[0].Kind != "settled" || r.Aliases["阿芹"] != "周芹" {
		t.Fatal(r, err)
	}
	paid := append(append([]DraftSource{}, history...), r.Updates...)
	q.CheckLast = true
	for _, c := range []struct {
		body string
		warn bool
	}{
		{"周芹还没交本学期三十文学费。", true},
		{"周砚替周芹付清了本学期三十文学费。", true},
		{"沈棠交清了本学期三十文学费。", false}, {"周芹交清了三十文学费。", false},
		{"周芹交清了本月三十文房租。", false}, {"周芹交清了本学期三十元学费。", false},
		{"周芹交清了本学期十五文学费。", false},
		{"周芹收回了本学期三十文学费。周芹交清了本学期三十文学费。", false},
		{"“周芹交清了本学期三十文学费。”周砚说。", false},
	} {
		q.Sources = append(paid, version(12, c.body))
		got, err := Draft(t.Context(), "n", q)
		if err != nil || (len(got.ExpenseChecks) > 0) != c.warn || len(got.ExpenseRefs) != 2 || got.ExpenseRefs[0].Version != paid[2].Version {
			t.Errorf("%s: %v %+v %+v", c.body, err, got.ExpenseChecks, got.Updates)
		}
	}
	q.Sources = append(history, version(5, "周芹还没交本学期三十文学费。"))
	got, err := Draft(t.Context(), "n", q)
	if err != nil || len(got.ExpenseChecks) != 0 || got.ExpenseRefs[0].Version != history[1].Version {
		t.Fatal("rewind", got)
	}
	q.Sources = append(paid, version(6, "周芹的本学期三十文学费已经退回。"), version(7, "周芹交清了本学期三十文学费。"))
	got, err = Draft(t.Context(), "n", q)
	if err != nil || len(got.ExpenseChecks) != 0 || len(got.Updates[0].Expenses) == 0 || got.Updates[0].Expenses[0].Kind != "returned" {
		t.Fatal("returned", got, err)
	}
}
func TestExpenseRejectsWishRumourAndTamperedProjection(t *testing.T) {
	for _, s := range []string{"周芹说：“周芹付清了三十文学费。”", "周砚希望周芹交清三十文学费。", "如果周芹交清了三十文学费。", "周芹答应明天交清三十文学费。", "周芹准备交清三十文学费。", "周芹交清了三十文学费吗？", "周芹交清了三十文学费，但钱是假的。", "周芹把三十文放到了桌上。"} {
		got, err := Draft(t.Context(), "n", DraftRequest{Characters: feeNames, Sources: []DraftSource{version(1, s)}})
		if err != nil || len(got.Updates[0].Expenses) > 0 {
			t.Error(s, err, got.Updates)
		}
	}
	r, err := Draft(t.Context(), "n", DraftRequest{Characters: feeNames, Sources: []DraftSource{version(1, strings.Repeat("周芹交清了三十文学费。", 5))}})
	if err != nil || !r.Truncated || !r.Updates[0].ExpensesClipped || len(r.ExpenseRefs) > 0 {
		t.Fatal("clipping", err, r)
	}
	src := r.Updates[0]
	src.Expenses[0].Amount = "四十文"
	if _, err = Draft(t.Context(), "n", DraftRequest{Characters: feeNames, Sources: []DraftSource{src}}); err == nil {
		t.Fatal("changed amount")
	}
}
