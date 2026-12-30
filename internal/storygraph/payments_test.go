package storygraph

import (
	"strings"
	"testing"
)

func TestLiteralPaymentsSeparateMoneyFromIntentAndDirection(t *testing.T) {
	const goal = "青石镇的补灯匠周砚，送炭的沈棠是他的合伙人。"
	for _, test := range []struct{ sentence, from, to, amount string }{
		{"周砚收回手，从那三十八文的钱中，精确地数出二十八文，分给沈棠。", "周砚", "沈棠", "二十八文"},
		{"周砚将二十八文现金推到沈棠手中，沈棠伸手接住。", "周砚", "沈棠", "二十八文"},
		{"周砚将二十八文现金推到沈棠手中，沈棠伸手接住，动作干脆利落，没有多余的寒暄。", "周砚", "沈棠", "二十八文"},
		{"周砚把三十文交给沈棠，沈棠并没有伸手接钱。", "", "", ""},
		{"周砚把三十文交给沈棠，沈棠又当场退回。", "", "", ""},
		{"沈棠付给周砚30元现金。", "沈棠", "周砚", "30元"},
		{"🪶。沈棠从周砚手里接过了两枚金币。", "周砚", "沈棠", "两枚金币"},
		{"沈棠把那十块钱还给了周砚。", "沈棠", "周砚", "十块钱"},
		{"周砚已付给沈棠一百文。", "周砚", "沈棠", "一百文"},
		{"周砚没有给沈棠三十文。", "", "", ""},
		{"周砚将二十八文送给沈棠？", "", "", ""},
		{"“周砚把三十文交给沈棠。”", "", "", ""},
		{"据说周砚把三十文交给沈棠。", "", "", ""},
		{"如果真卖了，他就付给沈棠三十文。", "", "", ""},
		{"周砚把五文递给沈棠，沈棠拒收。", "", "", ""},
		{"周砚把三十文推到沈棠面前。", "", "", ""},
		{"沈棠收了三十文。", "", "", ""},
		{"周砚把三十文递给她。", "", "", ""},
		{"周砚将三十文交给陈平。", "", "", ""},
		{"周砚把五文钱交给周砚。", "", "", ""},
		{"周砚将三十文现金塞进沈棠的衣柜。", "", "", ""},
		{"周砚报出了三十文的价钱。", "", "", ""},
	} {
		got, clipped := paymentUses(test.sentence, names{}, goal)
		if test.from == "" {
			if len(got) != 0 {
				t.Errorf("false transfer %q %+v", test.sentence, got)
			}
			continue
		}
		if clipped || len(got) != 1 || got[0].From != test.from || got[0].To != test.to || got[0].Amount != test.amount ||
			string([]rune(test.sentence)[got[0].Start:got[0].End]) != got[0].Quote {
			t.Error(test, got)
		}
	}
}

func TestDraftRemembersOnlySelectedPaymentsAndFlagsBoundaryEcho(t *testing.T) {
	const cast = "角色：沈棠（合伙人）、周砚（灯匠）"
	const prior = "周砚收回手，从那三十八文的钱中，精确地数出二十八文，分给沈棠。他没有多留。"
	const next = "周砚将二十八文现金推到沈棠手中，沈棠伸手接住。"
	for _, tc := range []struct {
		prev, body string
		warn       bool
	}{
		{prior, next, true},
		{prior, "沈棠把二十八文还给周砚。", false},
		{prior, "次日接了另一单。" + next, false},
		{prior, "这次是第二笔。" + next, false},
		{prior, "周砚将二十八元现金推到沈棠手中。", false},
		{prior, "周砚将二十九文现金推到沈棠手中。", false},
		{prior, strings.Repeat("雨。", 121) + next, false},
		{prior + strings.Repeat("雨。", 181), next, false},
		{prior + "沈棠将二十八文推到周砚手中。", next, false},
	} {
		a, b := version(2, tc.prev), version(3, tc.body)
		r, err := Draft(t.Context(), "main", DraftRequest{Cast: cast, Sources: []DraftSource{a, b}, CheckLast: true})
		if err != nil || len(r.PaymentRefs) == 0 || r.PaymentRefs[0].Version != a.Version || (len(r.PaymentRepeats) > 0) != tc.warn {
			t.Fatalf("%+v %v %+v", tc, err, r)
		}
		// A cached projection of the chosen prior version must give identical hints.
		r, err = Draft(t.Context(), "main", DraftRequest{Cast: cast, Sources: []DraftSource{r.Updates[0], b}, CheckLast: true})
		if err != nil || len(r.Updates) != 1 || (len(r.PaymentRepeats) > 0) != tc.warn {
			t.Fatal(err, r)
		}
	}
}

func TestPaymentProjectionLimitsAliasesAndValidation(t *testing.T) {
	const text = "阿砚把八文钱交给沈棠。"
	req := DraftRequest{Characters: []Name{{Canonical: "周砚", Aliases: []string{"阿砚"}}, {Canonical: "沈棠"}}, Sources: []DraftSource{version(1, strings.Repeat(text, 6)), version(2, "门开了。")}, Query: "周砚曾付过谁钱"}
	r, err := Draft(t.Context(), "main", req)
	if err != nil || len(r.PaymentRefs) != 3 || len(r.Updates[0].Payments) != 4 || !r.Truncated || !r.Updates[0].PaymentsClipped {
		t.Fatal(r, err)
	}
	req.Query = "周砚点灯"
	req.Sources = r.Updates
	r, err = Draft(t.Context(), "main", req)
	if err != nil || len(r.PaymentRefs) > 0 || len(r.Updates) > 0 {
		t.Fatal(r, err)
	}
	req.Sources[0].Payments[0].Amount = "九文"
	if _, err = Draft(t.Context(), "main", req); err == nil {
		t.Fatal("accepted altered amount")
	}
	req.Sources = []DraftSource{version(1, text)}
	req.Characters = append(req.Characters, Name{Canonical: "林庆", Aliases: []string{"阿砚"}})
	if r, err = Draft(t.Context(), "main", req); err != nil || len(r.PaymentRefs) > 0 {
		t.Fatal("ambiguous payee", r, err)
	}
}
