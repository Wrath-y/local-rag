package storygraph

import (
	"strings"
	"testing"
)

func TestClosingOnlyLocatesTheRequestedActor(t *testing.T) {
	const ask = "第十二章交代学费的归宿，用妹妹的行动收尾"
	req := DraftRequest{
		ChapterTask: ask, Premise: "周砚打算让妹妹周芹上学。", Characters: []Name{{Canonical: "周芹"}, {Canonical: "周砚"}},
		Sources: []DraftSource{version(1, "妹妹回来。🪶周芹把笔放下。")}, CheckLast: true,
	}
	out, err := Draft(t.Context(), "test", req)
	if err != nil || out.Closing == nil || *out.Closing != (ClosingActor{Task: "用妹妹的行动收尾", Actor: "妹妹", Name: "周芹", Start: 6, End: 8}) || len(out.Aliases) > 0 || len(out.Premise) > 0 {
		t.Fatal(out.Closing, err)
	}
	req.CheckLast = false
	if out, err = Draft(t.Context(), "test", req); err != nil || out.Closing != nil {
		t.Fatal(out.Closing, err)
	}
	req.CheckLast = true
	req.Sources = out.Updates
	if out, err = Draft(t.Context(), "test", req); err != nil || out.Closing != nil {
		t.Fatal("a projection has no body", out.Closing, err)
	}
	req.Sources = []DraftSource{version(1, "周芹收下纸条。")}
	req.Premise = "妹妹周芹和妹妹周蓝都要报名。"
	if out, err = Draft(t.Context(), "test", req); err != nil || out.Closing == nil || out.Closing.Name != "" || out.Closing.End != 0 {
		t.Fatal(out.Closing, err)
	}
	for _, task := range []string{"第十二章不用妹妹的动作收尾", "第一章如果用妹妹的动作收尾就别写她哥哥", "不能用周砚的对白收尾", "以他们的行动收尾", "用妹妹的行动收尾；用周砚的选择收尾", "用她的行动收尾", "用明天的约定收尾", "写清灯笼的裂纹"} {
		if got := locateClosing(task, "", "周砚说完，妹妹从门外进来。", names{"周砚": "周砚"}); got != nil {
			t.Errorf("%s: %+v", task, got)
		}
	}
	if got := locateClosing("第一章以顾青的一句台词结尾", "", "顾青松了手。", names{"顾青": ""}); got != nil {
		t.Fatal("ambiguous name", got)
	}
	if got := locateClosing("第一章以顾青的一句台词结尾", "", "顾青松了手。", names{}); got == nil || got.End != 2 {
		t.Fatal(got)
	}
}

func TestClosingDistinguishesAnExpenseFromThePerson(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"他知道，周芹的学费已经付清了。", "周芹的学费"},
		{"他放心了，妹妹的病情已经好转。", "妹妹的病情"},
		{"周芹把收条还给他。他这才放下妹妹的学费。", ""},
		{"妹妹的手从窗外伸进来，一把捞走纸笔。", ""},
		{"妹妹的名字" + strings.Repeat("雨", 400), ""},
	} {
		c := locateClosing("用妹妹的行动收尾", "为了妹妹周芹上学", tc.body, names{"周芹": "周芹"})
		if c == nil || c.Possessive != tc.want {
			t.Error(tc.body, c)
		}
	}
}

func TestClosingActorWithoutCastRequiresPremiseAndRepeatedSubjects(t *testing.T) {
	const task = "用妹妹的行动收尾"
	const goal = "他得让妹妹周芹上镇学。"
	const body = "周芹正坐在窗下。\n\n周芹推开门走了。"
	for _, tc := range []struct{ goal, text, name string }{
		{goal, body, "周芹"}, {goal, "周芹推开门走了。", ""},
		{goal, "“周芹说了。”\n“周芹说了。”", ""},
		{"让妹妹明天上学。", "明天说话。\n明天去上学。", ""},
		{"让妹妹周蓝入学。", body, ""},
	} {
		c := locateClosing(task, tc.goal, tc.text, names{})
		if c == nil || c.Name != tc.name {
			t.Error(tc, c)
		}
	}
}
