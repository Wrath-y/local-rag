package storygraph

import "testing"

func TestPaymentReceiptIsNotAnotherPayment(t *testing.T) {
	const prior = "周砚收回手，从那三十八文的钱中，精确地数出二十八文，分给沈棠。他没有多留。\n\n沈棠接过钱，掂了掂重量，然后将钱收好。"
	const again = "沈棠接过钱，动作干脆利落，没有多余的寒暄，只是收下了钱。"
	for _, tc := range []struct {
		next string
		warn bool
	}{
		{again, true}, {"沈棠伸手收下这笔钱。", true}, {"沈棠把收好的钱换成了米。", false},
		{"下一笔生意做成了。沈棠接过钱。", false}, {"次日。沈棠接过钱。", false},
		{"“沈棠接过钱。”", false}, {"沈棠没有接钱。", false}, {"周砚接过钱。", false}, {"沈棠接过钱袋里的信。", false},
	} {
		r := DraftRequest{Premise: "周砚与沈棠同去镇上。", CheckLast: true, Sources: []DraftSource{version(1, prior), version(2, tc.next)}}
		res, e := Draft(t.Context(), "test", r)
		if e != nil || len(res.Updates[0].Payments) != 1 || len(res.Updates[1].Payments) != 0 || len(res.PaymentRepeats) != 0 || (res.ReceiptEcho != nil) != tc.warn {
			t.Fatal(tc, e, res)
		}
		receipt := res.Updates[0].Payments[0].Receipt
		if res.Updates[0].Payments[0].Pool != "三十八文" || res.Updates[0].Payments[0].Amount != "二十八文" {
			t.Fatal(res.Updates[0].Payments)
		}
		if receipt == nil || receipt.Quote != "沈棠接过钱" || string([]rune(prior)[receipt.Start:receipt.End]) != receipt.Quote {
			t.Fatal(receipt)
		}
		r.Sources[0] = res.Updates[0]
		res, e = Draft(t.Context(), "test", r)
		if e != nil || (res.ReceiptEcho != nil) != tc.warn {
			t.Fatal(e, res)
		}
		if tc.warn && string([]rune(tc.next)[res.ReceiptEcho.Start:res.ReceiptEcho.End]) != res.ReceiptEcho.Quote {
			t.Fatal(res.ReceiptEcho)
		}
	}
}
