package storygraph

import (
	"strings"
	"testing"
)

func TestPremiseNotMistakenForPriorOrPublishedFacts(t *testing.T) {
	req := DraftRequest{Premise: "女锁匠顾青师承唐梨。女掌柜唐梨十年前救下摆渡人柳泉，柳泉如今在替债主封铺。顾青将要背叛唐梨。第二章，顾青的生父是林勇。据说，柳泉的生父是陈石。",
		ChapterTask: "第一章用叙述交代顾青与唐梨的师徒关系，当场封门。"}
	got, err := Draft(t.Context(), "book", req)
	if err != nil || len(got.Premise) != 2 || !got.Premise[0].Due || got.Premise[0].Unclear || got.Premise[1].Due || len(got.Selected) != 0 || len(got.Updates) != 0 {
		t.Fatal(got, err)
	}
	if a, b := got.Premise[0].Link, got.Premise[1].Link; a != (Link{"顾青", "师承", "唐梨"}) || b != (Link{"唐梨", "救下", "柳泉"}) {
		t.Fatal(got)
	}
	for _, e := range got.Premise {
		if !validEvidence(e.Evidence) || string([]rune(req.Premise)[e.Start:e.End]) != e.Quote {
			t.Fatal(e)
		}
	}
	req.CheckLast = true
	for _, s := range []string{"顾青看了看唐梨。", "“师父，你先坐。”顾青递了盏茶过去。"} {
		req.Sources = []DraftSource{version(1, s)}
		out, err := Draft(t.Context(), "book", req)
		if err != nil || out.Premise[0].Unclear == strings.Contains(s, "师父") || len(out.Conflicts) > 0 || len(out.Selected) > 0 {
			t.Fatal(out, err)
		}
		if !out.Premise[0].Unclear && strings.Join(out.Premise[0].Terms, ",") != "师父" {
			t.Fatal(out.Premise)
		}
	}
	req.ChapterTask = "第一章不要交代顾青与唐梨的师徒关系。"
	out, err := Draft(t.Context(), "book", req)
	if err != nil || out.Premise[0].Due {
		t.Fatal(out, err)
	}
}
func TestPremiseNeverInventsPlans(t *testing.T) {
	cases := []string{"唐梨救下柳泉。", "如果顾青师承唐梨。", "最后，顾青的父亲是周武。", "顾青冒充唐梨的妹妹。", "顾青的徒弟是柳泉？", "“顾青的生父是周武。”", "顾青没有救过柳泉。"}
	for _, s := range cases {
		got, e := Draft(t.Context(), "book", DraftRequest{Premise: s})
		if e != nil || len(got.Premise) != 0 {
			t.Errorf("%s: %v %v", s, got, e)
		}
	}
}

func TestOnlyGroundedRoleMentionsAndAttributableDialogue(t *testing.T) {
	for _, q := range []string{"唐梨没有救下柳泉。", "唐梨救下柳泉？", "她未曾救下柳泉。", "唐梨没能救下柳泉。"} {
		if supportsTerm(q, "救下") {
			t.Errorf("unsupported %s", q)
		}
	}
	if !supportsTerm("她救下柳泉？真是她救下柳泉。", "救下") {
		t.Fatal("lost a later unambiguous mention")
	}
	if supportsTerm("她拉着顾青的手，像是在拉一个熟识的徒弟。", "徒弟") || supportsTerm("不是我救他。", "救他") || !supportsTerm("我救他，是为了让他回家。", "救他") {
		t.Fatal("incorrect literal support")
	}
	in := DraftRequest{Premise: "唐梨十年前救下柳泉。", ChapterTask: "第二章写出唐梨救下柳泉的旧事。", CheckLast: true}
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"“他当时救了我，不是我救他。”唐梨的指尖在契纸边缘摩挲了一下。", true},
		{"“他当时救了我。”顾青停下来。", false},
		{"“我救过他。”唐梨说。", false},
		{"“我欠她十两银子。”唐梨说。", false},
	} {
		in.Sources = []DraftSource{version(2, tc.line)}
		out, err := Draft(t.Context(), "scope", in)
		if err != nil || (len(out.DirectionCues) > 0) != tc.want {
			t.Fatal(tc, out, err)
		}
		if tc.want && !validEvidence(out.DirectionCues[0]) {
			t.Fatal(out.DirectionCues)
		}
	}
}
func TestDuePremiseExcludesExplicitlyReversedAccounts(t *testing.T) {
	for _, tc := range []struct {
		premise, task, body string
		opposite            bool
	}{
		{"顾青师承唐梨。", "第一章交代顾青与唐梨的师徒关系。", "唐梨师承顾青。", true},
		{"顾青师承唐梨。", "第一章交代顾青与唐梨的师徒关系。", "顾青是唐梨的师父。", true},
		{"顾青师承唐梨。", "第一章交代顾青与唐梨的师徒关系。", "顾青是唐梨的徒弟。", false},
		{"顾青师承唐梨。", "第一章交代顾青与唐梨的师徒关系。", "唐梨收顾青为徒。", false},
		{"顾青师承唐梨。", "第一章交代顾青与唐梨的师徒关系。", "顾青收唐梨为徒。", true},
		{"唐梨十年前救下柳泉。", "写出唐梨救下柳泉的旧事。", "🪶。柳泉救了唐梨。", true},
		{"唐梨十年前救下柳泉。", "写出唐梨救下柳泉的旧事。", "唐梨救了柳泉。", false},
		{"唐梨十年前救下柳泉。", "写出唐梨救下柳泉的旧事。", "唐梨救过柳泉。柳泉救了唐梨。", false},
		{"唐梨十年前救下柳泉。", "写出唐梨救下柳泉的旧事。", "她说：“柳泉救了唐梨。”", false},
		{"唐梨十年前救下柳泉。", "不要交代唐梨救下柳泉的旧事。", "柳泉救了唐梨。", false},
		{"许青的生父是许安。", "交代许青的生父是许安。", "许安的生父是许青。", true},
	} {
		req := DraftRequest{Premise: tc.premise, ChapterTask: tc.task, CheckLast: true, Sources: []DraftSource{version(1, tc.body)}}
		out, err := Draft(t.Context(), "scope", req)
		if err != nil || len(out.Premise) != 1 || (len(out.DirectionCues) > 0) != tc.opposite {
			t.Errorf("%s: %s got %+v %+v %v", tc.premise, tc.body, out.Premise, out.DirectionCues, err)
			continue
		}
		if !tc.opposite {
			continue
		}
		e := out.DirectionCues[0]
		if !out.Premise[0].Unclear || len(out.Premise[0].Terms) > 0 || !validEvidence(e) || e.Quote != string([]rune(tc.body)[e.Start:e.End]) || len(out.Conflicts) > 0 {
			t.Fatal("invalid or inflated direction cue", out)
		}
	}
}
