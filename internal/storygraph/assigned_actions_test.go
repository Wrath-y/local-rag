package storygraph

import "testing"

func TestActionAssignmentsRequireExplicitActorsAndActions(t *testing.T) {
	const task = "第一章用叙述交代顾青与唐梨的师徒关系，当场封门"
	const premise = "🗝。顾青师承唐梨。唐梨十年前救下柳泉，柳泉如今在替债主封唐梨的铺子。"
	for _, tc := range []struct{ body, observed string }{
		{"柳泉在门上贴上封条。", "柳泉"},
		{"柳泉站在门外，他没有说话，只是将手中那把沉重的铁锁拿了起来。他将锁头对准门上的锁孔，动作缓慢而稳健。他将一小块黑色的封条，贴在了门板的缝隙上。", "柳泉"},
		{"柳泉站在门外，他没有说话。她将封条贴在门上。", ""},
		{"柳泉站在门外，他没有说话。\n他将封条贴在门上。", ""},
		{"柳泉站在门外，他看着顾青。他将封条贴在门上。", ""},
		{"柳泉站在门外，他没看见那个人。他将封条贴在门上。", ""},
		{"柳泉站在门外，他没有说话。他将封条贴在门上吗？", ""},
		{"柳泉站在门外，他看向掌柜。他将封条贴在门上。", ""},
		{"柳泉站在门外，他把纸展开。他准备将封条贴在门上。", ""},
		{"唐梨走上前，没有看锁，而是直接将一小块黑色的封条贴在了门框上。", "唐梨"},
		{"柳泉走进门，顾青把封条贴在了门上。", ""},
		{"柳泉叫顾青在门上贴上封条。", ""},
		{"柳泉没有贴上封条。", ""},
		{"柳泉决定把封条贴在门上。", ""},
		{"“柳泉贴上了封条。”唐梨说。", ""},
		{"当年柳泉贴上了封条。", ""},
		{"柳泉看着她贴上了封条。", ""},
		{"柳泉把封条贴在门上。唐梨在另一扇门上贴上了封条。", ""},
	} {
		req := DraftRequest{Premise: premise, ChapterTask: task}
		before, err := Draft(t.Context(), "scope", req)
		if err != nil || len(before.AssignedActions) != 1 || before.AssignedActions[0].Observed != nil {
			t.Fatalf("before: %v %v", before.AssignedActions, err)
		}
		req.CheckLast = true
		req.Sources = []DraftSource{version(1, tc.body)}
		out, err := Draft(t.Context(), "scope", req)
		if err != nil || len(out.AssignedActions) != 1 {
			t.Fatal(err, out)
		}
		c := out.AssignedActions[0]
		if c.Actor != "柳泉" || c.Task != "封门" || c.Origin != "premise" || string([]rune(premise)[c.Start:c.End]) != c.Quote {
			t.Fatal(c)
		}
		if tc.observed == "" && c.Observed != nil || tc.observed != "" && (c.Observed == nil || c.Observed.Name != tc.observed || c.Observed.Version != req.Sources[0].Version || c.Observed.Quote != string([]rune(tc.body)[c.Observed.Start:c.Observed.End])) {
			t.Error(tc, c.Observed)
		}
		req.Sources = out.Updates
		cached, err := Draft(t.Context(), "scope", req)
		if err != nil || len(cached.AssignedActions) != 1 || cached.AssignedActions[0].Observed != nil {
			t.Fatal("cached text", err)
		}
	}
	for _, line := range []string{"第二章当场封门", "第一章不要封门", "第一章如果出现追兵，才让顾青封门", "第一章让其他人封门", "第一章提到柳泉打算封门", "第一章柳泉封门吗？", "第一章让柳泉封门，第二章再封门"} {
		out, err := Draft(t.Context(), "scope", DraftRequest{Premise: premise, ChapterTask: line})
		if err != nil || len(out.AssignedActions) != 0 {
			t.Error(line, out.AssignedActions, err)
		}
	}
}

func TestActionAssignmentExplicitChapterOverridesOpening(t *testing.T) {
	for _, tc := range []struct{ task, actor, body string }{
		{"第一章由顾青亲自封门", "顾青", "顾青在门上贴上封条。"},
		{"第二章让顾青打开房门", "顾青", "顾青轻轻推开了门。"},
		{"第二章让唐梨签下文书", "唐梨", "唐梨签下文书。"},
		{"第三章柳泉亲手画押", "柳泉", "柳泉在契纸上画押。"},
	} {
		req := DraftRequest{ChapterTask: tc.task, Premise: "顾青师承唐梨。唐梨十年前救下柳泉。柳泉如今在替债主封唐梨的铺子。", CheckLast: true, Sources: []DraftSource{version(1, tc.body)}}
		out, err := Draft(t.Context(), "scope", req)
		if err != nil || len(out.AssignedActions) != 1 {
			t.Error(tc.task, out.AssignedActions, err)
			continue
		}
		q := out.AssignedActions[0]
		if q.Origin != "chapter_task" || q.Actor != tc.actor || q.Observed == nil || q.Observed.Name != tc.actor || q.Quote != string([]rune(tc.task)[q.Start:q.End]) {
			t.Error(q)
		}
	}
}

func TestAssignedSigningBeforeACastSheet(t *testing.T) {
	req := DraftRequest{ChapterTask: "第二章让许青签字。", Premise: "许青要在末班船到港前找到父亲许安。", CheckLast: true, Sources: []DraftSource{version(2, "许青签下了自己的名字。")}}
	out, err := Draft(t.Context(), "scope", req)
	if err != nil || len(out.AssignedActions) != 1 || out.AssignedActions[0].Observed == nil || out.AssignedActions[0].Observed.Name != "许青" {
		t.Fatal(out, err)
	}
	req.Characters = []Name{{Canonical: "柳泉", Aliases: []string{"许青"}}, {Canonical: "唐梨", Aliases: []string{"许青"}}}
	out, err = Draft(t.Context(), "scope", req)
	if err != nil || len(out.AssignedActions) != 0 {
		t.Fatal("ambiguous name inferred", out, err)
	}
}

func TestOpeningActionDoesNotTurnASpeculationIntoAnInstruction(t *testing.T) {
	for _, line := range []string{"如果对方不还钱，柳泉如今在替债主封唐梨的铺子。", "听说，柳泉如今在封门。", "“柳泉如今在封门。”", "柳泉如今在封门。唐梨如今在封店。"} {
		req := DraftRequest{ChapterTask: "第一章当场封门", Premise: "唐梨十年前救下柳泉。" + line}
		out, err := Draft(t.Context(), "scope", req)
		if err != nil || len(out.AssignedActions) != 0 {
			t.Fatal(line, out.AssignedActions, err)
		}
	}
}
