package storygraph

import (
	"strings"
	"testing"
)

func TestVerifiedClaimsRejectReversalDenialAndQuestions(t *testing.T) {
	in := PolicyRequest{Characters: []Name{{"顾青", []string{"阿青"}}, {"唐梨", nil}}}
	for _, tc := range []struct{ from, kind, to, quote, code string }{
		{"唐梨", "救助", "顾青", "顾青救下唐梨。", "direction"},
		{"顾青", "救助", "唐梨", "顾青救下唐梨。", ""},
		{"顾青", "救助", "唐梨", "顾青从未救下唐梨。", "negative"},
		{"顾青", "徒弟", "唐梨", "顾青的徒弟不是唐梨。", "negative"},
		{"顾青", "徒弟", "唐梨", "唐梨是顾青的徒弟？", "question"},
		{"顾青", "生父", "唐梨", "顾青是唐梨的生父。", "direction"},
		{"唐梨", "结盟", "顾青", "顾青与唐梨结盟。", ""},
		{"唐梨", "结盟", "顾青", "顾青与唐梨曾经结盟。", "historical"},
		{"唐梨", "结盟", "顾青", "顾青与唐梨没有结盟。", "negative"},
		{"顾青", "救下", "唐梨", "“顾青救下唐梨了？”", ""},
		{"顾青", "救助", "唐梨", "顾青救下唐梨。唐梨救下顾青。", ""},
	} {
		in.Claims = []Claim{{ID: "f", Link: Link{tc.from, tc.kind, tc.to}, Quote: tc.quote}}
		p, e := in.Check()
		if e != nil || p.Cautions["f"] != tc.code {
			t.Errorf("%q: %v %v", tc.quote, p.Cautions, e)
		}
	}
	in.Claims = append(in.Claims, in.Claims[0])
	if _, err := in.Check(); err == nil {
		t.Fatal("duplicate id")
	}
}
func TestPossibleDebtReversalIsOnlyAHint(t *testing.T) {
	known := names{"唐梨": "唐梨", "柳泉": "柳泉"}
	for _, tc := range []struct {
		text string
		warn bool
	}{
		{"🪶\n十年前，她救下柳泉，他那时正被那些人逼得走投无路。她救他，不是为了让他继续被那些人压榨。她欠他的，是救命之恩。", true},
		{"唐梨救了柳泉，唐梨欠柳泉一份救命之恩。", true},
		{"唐梨救了柳泉，柳泉欠唐梨一份救命之恩。", false},
		{"她救他，他欠她的，是救命之恩。", false},
		{"她救了他。她欠他十两银子。", false},
		{"她没有救他。她欠他救命之恩。", false},
		{"“她救他，她欠他救命之恩。”", false},
		{"听说她救他，她欠他救命之恩。", false},
	} {
		hints := rescueCues(tc.text, known)
		if (len(hints) > 0) != tc.warn {
			t.Errorf("%q: %+v", tc.text, hints)
		}
		if len(hints) > 0 && (!validEvidence(hints[0]) || string([]rune(tc.text)[hints[0].Start:hints[0].End]) != hints[0].Quote || !strings.Contains(hints[0].Quote, "救命之恩")) {
			t.Fatal(hints)
		}
	}
}

func TestUniqueQuoteLocatorRequiresCompleteSafeEvidence(t *testing.T) {
	const line = "林舟师承叶岚。"
	for _, tc := range []struct {
		source, quote string
		start         int
	}{
		{"🪶。" + line + "叶岚救下杜衡。", line, 2},
		{"🪶。" + line, "林舟师承叶岚", 2},
		{"  " + line, line, 2},
		{line + line, line, -1},
		{"林舟师承叶岚。", "林舟师承李岚。", -1},
		{"据说，" + line, line, -1},
		{"有人说“消息属实。" + line + "”", line, -1},
		{"不确定林舟师承叶岚。", line, -1},
		{"林舟师承叶岚？", "林舟师承叶岚", -1},
		{"林舟师承叶岚是假消息。", "林舟师承叶岚", -1},
		{"林舟师承叶岚。叶岚救下杜衡。", "林舟师承叶岚。叶岚救下杜衡。", -1},
	} {
		loc, ok := locate(tc.source, tc.quote)
		if ok != (tc.start >= 0) || ok && (loc.Start != tc.start || string([]rune(tc.source)[loc.Start:loc.End]) != tc.quote) {
			t.Error(tc, loc, ok)
		}
	}
	p, err := (PolicyRequest{Source: line, Claims: []Claim{
		{ID: "reverse", Link: Link{"叶岚", "师承", "林舟"}, Quote: line, Locate: true},
		{ID: "normal", Link: Link{"林舟", "师承", "叶岚"}, Quote: line},
	}}).Check()
	if err != nil || len(p.Locations) != 0 || p.Cautions["reverse"] != "direction" {
		t.Fatal(err, p)
	}
}
