package storygraph

import (
	"strings"
	"testing"
)

const passengerRecord = "许青展开纸条，上面写着：“购票人：张建国。证件获取途径：通过利用许海的旧身份信息，在某地下渠道获取了临时通行证。”"
const declaration = "“我买明天的票，不是为了验证，而是为了证明。”许青说。"
const ticketGoal = "验票员许青在码头等候父亲许海。许青还不知道购票人是谁。"

func TestKnowledgeSubjectAfterOccupationKeepsExactOffsets(t *testing.T) {
	for _, p := range []string{"岛上只有一个码头。验票员许青还不知道购票人是谁。许海是许青的父亲。", "🪶。夜班验票员许青还不知道购票人是谁。", "验票员张晓云不知道购票人是谁。"} {
		r, err := Draft(t.Context(), "n", DraftRequest{Premise: p})
		if err != nil || len(r.AuthorTraces) != 1 {
			t.Fatal(p, r, err)
		}
		c := r.AuthorTraces[0]
		if c.Actor != "许青" && c.Actor != "张晓云" || !strings.HasPrefix(c.Quote, c.Actor) || string([]rune(p)[c.Start:c.End]) != c.Quote {
			t.Fatal(c)
		}
	}
}

func TestRoleEvidenceIsOneRecordNotKnowledgeOrAnotherRole(t *testing.T) {
	const body = "🪶雪停了。票面写着“持证人：许海”。\n" + passengerRecord + "\n名单写着“乘客：林舟”。"
	req := DraftRequest{Premise: ticketGoal, Query: "谁买票", ChapterTask: "第三章揭晓真正买票人的姓名并交代他取得证件的途径", Sources: []DraftSource{version(3, body)}, CheckLast: true}
	r, err := Draft(t.Context(), "n", req)
	if err != nil || len(r.RoleAnswers) != 1 || len(r.AuthorTraces) != 1 || len(r.Updates[0].Traces) != 3 || len(r.TraceRefs) != 1 || r.TraceRefs[0].Version != "" {
		t.Fatal(err, r)
	}
	c := r.Updates[0].Traces[r.RoleAnswers[0].Index]
	if c.Kind != "listed" || c.Topic != "购票人" || c.Actor != "张建国" || r.RoleAnswers[0].Term != "买票人" || string([]rune(body)[c.Start:c.End]) != "购票人：张建国" {
		t.Fatal(c, r)
	}
	req.CheckLast = false
	req.Sources = r.Updates
	r, err = Draft(t.Context(), "n", req)
	if err != nil || len(r.Updates) != 0 || len(r.RoleAnswers) != 0 || len(r.TraceRefs) != 4 || len(r.TraceChanges) != 0 {
		t.Fatal(err, r)
	}
	// Never infer a passenger or the protagonist knows an identity from the slip.
	for _, e := range req.Sources[0].Traces {
		if !e.role() {
			t.Fatal("a record became a person's knowledge", e)
		}
	}
}
func TestAuthorUnknownClosesOnlyForTheSamePersonAndSubject(t *testing.T) {
	const learned = "许青从售票账本上得知购票人是周明。"
	for _, tc := range []struct {
		prev, body string
		warn       bool
	}{
		{"", "许青早已知道购票人是周明。", true},
		{"", "许青知道买票人是周明。", true},
		{"", "许青猜测购票人是张三。许青早已知道购票人是李四。", true},
		{"", "许海知道购票人是周明。", false},
		{"", "许青知道持证人是周明。", false},
		{"", "许青猜测买票人是周明。", false},
		{"", "如果许青知道购票人是周明。", false},
		{"", "“许青知道购票人是周明。”许海说。", false},
		{"", learned, false},
		{learned, "许青知道购票人是周明。", false},
		{learned, "许青不知道购票人是谁。", true},
		{"许青听说购票人是周明。", "许青早就知道购票人是周明。", true},
		{"许青还不知道购票人是谁。", learned + "许青已经知道购票人是周明。", false},
	} {
		req := DraftRequest{Premise: ticketGoal, Query: "许青查船票", ChapterTask: "第二章查清线索", CheckLast: true}
		if tc.prev != "" {
			req.Sources = append(req.Sources, version(1, tc.prev))
		}
		req.Sources = append(req.Sources, version(2, tc.body))
		r, err := Draft(t.Context(), "n", req)
		if err != nil || (len(r.TraceChanges) > 0) != tc.warn {
			t.Errorf("%+v err %v result %+v", tc, err, r)
		}
		if tc.warn && tc.prev == "" && len(r.TraceChanges) > 0 && r.TraceChanges[0].Previous.Version != "" {
			t.Error("author anchor became prior", r)
		}
	}
}
func TestRoleClaimsCannotOverwriteRecordedIdentity(t *testing.T) {
	q := DraftRequest{Premise: ticketGoal, Query: "买票人是谁", CheckLast: true, Sources: []DraftSource{version(1, passengerRecord), version(2, declaration)}}
	out, err := Draft(t.Context(), "scope", q)
	if err != nil || len(out.TraceChanges) != 1 || out.Updates[1].Traces[0].Kind != "claim" || out.Updates[1].Traces[0].Actor != "许青" {
		t.Fatal(err, out)
	}
	q.Sources = append(out.Updates, version(3, "她回到码头。"))
	out, err = Draft(t.Context(), "scope", q)
	if err != nil || len(out.TraceChanges) != 0 || len(out.TraceRefs) != 2 {
		t.Fatal(err, out)
	}
	for _, ref := range out.TraceRefs {
		if ref.Version == "v2" {
			t.Fatal("dialogue displaced record")
		}
	}
	q.Sources = []DraftSource{version(1, passengerRecord), version(2, "许青拿出另一张船票，票面写着“购票人：陈南”。")}
	if out, err = Draft(t.Context(), "scope", q); err != nil || len(out.TraceChanges) > 0 {
		t.Fatal("another ticket", out, err)
	}
}
func TestRoleAnswersRejectUncertainOrCompetingClaims(t *testing.T) {
	for _, text := range []string{"他猜购票人是林舟。", "他问：“购票人是林舟？”", "他伪造了单据，写着“购票人：顾西”。", "票面写着“购票人：某人”。", "“购票人是许海。”小满说。", passengerRecord + "\n另一份记录之前被删了。\n票面写着“购票人：陈南”。", "购票人：张建国、李青。", "票面写着“购票人：未知”。"} {
		req := DraftRequest{ChapterTask: "揭秘并揭晓买票人的名字", Sources: []DraftSource{version(1, text)}, CheckLast: true}
		out, err := Draft(t.Context(), "n", req)
		if err != nil || len(out.RoleAnswers) != 0 {
			t.Error(text, err, out)
		}
	}
}
func TestTracesAreBoundedAndValidateReusedClaims(t *testing.T) {
	r, err := Draft(t.Context(), "test", DraftRequest{Sources: []DraftSource{version(1, strings.Repeat(passengerRecord+"\n", 10))}})
	if err != nil || len(r.Updates[0].Traces) != 6 || !r.Updates[0].TracesClipped || !r.Truncated {
		t.Fatal(err, r)
	}
	for _, typ := range []string{"wrong-kind", "actor", "quote", "start", "unknown"} {
		s := r.Updates[0]
		s.Traces = append([]Trace{}, s.Traces...)
		switch typ {
		case "wrong-kind":
			s.Traces[0].Kind = "witness"
		case "actor":
			s.Traces[0].Actor = "李甲"
		case "quote":
			s.Traces[0].Quote = "购票人：李甲"
		case "start":
			s.Traces[0].Start++
		case "unknown":
			s.Traces[0].Kind = "none"
		}
		if _, e := Draft(t.Context(), "n", DraftRequest{Sources: []DraftSource{s}}); e == nil {
			t.Error("invalid cache accepted", typ)
		}
	}
}
func TestRebindingRequiresAnOriginalDocumentInThisCall(t *testing.T) {
	req := DraftRequest{ChapterTask: "第三章揭晓真正买票人的姓名", Sources: []DraftSource{version(3, passengerRecord)}, CheckLast: true}
	out, err := Draft(t.Context(), "n", req)
	if err != nil || len(out.RoleAnswers) != 1 {
		t.Fatal(err, out)
	}
	req.Sources = out.Updates
	cached, err := Draft(t.Context(), "n", req)
	if err != nil || len(cached.RoleAnswers) > 0 {
		t.Fatal("a cached string cannot prove the surrounding context", cached, err)
	}
}
func TestEventRoleIntroductionAndClaimBeforeSpeech(t *testing.T) {
	const intro = "购票人笑了，笑声干涩而冷硬。“我叫林建国。”"
	const said = "许青直视林建国，语气不再试探，而是带着一种不容置疑的命令。“我买明天的票，不是为了逃跑，是为了确认我父亲留下的东西，能让我走得更远。”"
	const body = "“这张票是我的，我需要它。”" + said
	req := DraftRequest{Characters: []Name{{Canonical: "许青"}, {Canonical: "林建国"}}, ChapterTask: "第四章写清为什么买明天的票", CheckLast: true, Sources: []DraftSource{version(3, "🪶。"+intro+"他清晰地报出了自己的名字。"), version(4, body)}}
	out, err := Draft(t.Context(), "n", req)
	if err != nil || len(out.TraceChanges) != 1 || len(out.Updates) != 2 || len(out.Updates[0].Traces) != 1 || len(out.Updates[1].Traces) != 1 {
		t.Fatal(err, out)
	}
	a, b := out.Updates[0].Traces[0], out.Updates[1].Traces[0]
	if a.Kind != "introduction" || a.Quote != intro || a.Actor != "林建国" || a.Start != 2 || a.Topic != "购票人" || b.Kind != "claim" || b.Actor != "许青" || b.Quote != said || string([]rune(body)[b.Start:b.End]) != said || len(out.RoleAnswers) > 0 {
		t.Fatal(a, b)
	}
	req.Sources = out.Updates
	req.Sources[1] = version(4, "许青说：“我买了这张船票。”")
	second, err := Draft(t.Context(), "n", req)
	if err != nil || len(second.TraceChanges) != 1 {
		t.Fatal(err, second)
	}
	for _, s := range []string{"林建国说：“我买了这张船票。”", "许青说：“我没有买明天的票。”", "许青说：“我买明天的票？”", "许青听见林建国说：“我买明天的票。”", "许青看向林建国。“我买明天的票。”", "许青直视林建国，语气生硬。“我买明天的票。”", "许青转述：“我买明天的票。”", "许青说：“我买的不是这张票。”", "许青说：“我买明天的票。”林建国说。"} {
		req.Sources[1] = version(4, s)
		r, err := Draft(t.Context(), "n", req)
		if err != nil || len(r.TraceChanges) > 0 {
			t.Errorf("wrong speaker %s: %v %+v", s, err, r.TraceChanges)
		}
	}
}
func TestTwoRequestedRolesAreNotOneIdentity(t *testing.T) {
	const task = "第二章分别交代买票人和持票人的姓名"
	before, err := Draft(t.Context(), "n", DraftRequest{ChapterTask: task})
	if err != nil || len(before.RoleChecks) != 2 || before.RoleChecks[0].Index != nil || before.RoleChecks[1].Index != nil || len(before.Updates) != 0 {
		t.Fatal("premature attribution", err, before)
	}
	if _, err = Draft(t.Context(), "n", DraftRequest{ChapterTask: task, CheckLast: true}); err == nil {
		t.Fatal("cannot check a nonexistent candidate")
	}
	for _, tc := range []struct {
		text string
		n    int
	}{
		{"票面写着“购票人：张建国”。登记表写着“持票人：周明”。", 2},
		{"购票人是周明。持票人是林海。", 2},
		{"票面写着“购票人：张建国”。", 1},
		{"他把票推了回去。", 0},
		{"票面写着“买票人：张建国”。登记表写着“购票人：周明”。", 0},
		{"“买票人是陈卓。”持票人是周明。", 1},
	} {
		req := DraftRequest{Sources: []DraftSource{version(2, tc.text)}, ChapterTask: task, CheckLast: true}
		result, err := Draft(t.Context(), "n", req)
		if err != nil || len(result.RoleChecks) != 2 {
			t.Fatalf("%s: %v %+v", tc.text, err, result)
		}
		count := 0
		for i, r := range result.RoleChecks {
			if r.Term != []string{"买票人", "持票人"}[i] || r.Phrase != "买票人和持票人的姓名" {
				t.Fatal(r)
			}
			if r.Index != nil {
				count++
				if roleKey(result.Updates[0].Traces[*r.Index].Topic) != roleKey(r.Term) {
					t.Fatal("wrong source", r)
				}
			}
		}
		if count != tc.n {
			t.Errorf("%s: got %d, want %d", tc.text, count, tc.n)
		}
	}
	for _, task := range []string{"第一章不要交代买票人和持票人的姓名", "第一章交代买票人和购票人的姓名", "第一章交代买票人和持票人的去向", "第一章如果问起就交代买票人和持票人的身份"} {
		if got := roleChecks(task, nil, nil, false); len(got) != 0 {
			t.Fatal("not due", task, got)
		}
	}
}
func TestRoleDenialRequiresAFreshExplicitAnswer(t *testing.T) {
	const first = "“你就是许海。”许青确认道。票面写着“购票人：许海”。\n\n“我不是买票人。”男人说，“我是代购人。”"
	const order = "第三章揭晓真正买票人的姓名并交代他取得证件的途径"
	for _, answer := range []string{"", "真正的购票人是赵阳。"} {
		body := first + answer
		req := DraftRequest{ChapterTask: order, CheckLast: true, Sources: []DraftSource{version(3, body)}}
		r, err := Draft(t.Context(), "n", req)
		if err != nil || len(r.RoleChecks) != 1 || r.RoleChecks[0].Denial == nil || len(r.RoleAnswers) != 0 {
			t.Fatal(err, r)
		}
		d := r.RoleChecks[0].Denial
		i := r.RoleChecks[0].Index
		if string([]rune(body)[d.Start:d.End]) != "我不是买票人" || d.Topic != "买票人" || d.Quote != "我不是买票人" || (answer == "") != (i == nil) {
			t.Fatal(d, i)
		}
		if i != nil && r.Updates[0].Traces[*i].Actor != "赵阳" {
			t.Error("stale proof")
		}
	}
	for _, line := range []string{"“我不是乘客。”", "“我不是买票人吗？”", "“我不是买票人的妹妹。”", "“我买票不是为了见他。”"} {
		r, err := Draft(t.Context(), "n", DraftRequest{ChapterTask: order, CheckLast: true, Sources: []DraftSource{version(3, line)}})
		if err != nil || len(r.RoleChecks) != 0 {
			t.Error(line, err, r.RoleChecks)
		}
	}
}
func TestUnresolvedRoleDenialRetiresOnlyAfterNarratedResolution(t *testing.T) {
	const denial = "“我不是买票人。”男人说，“我是代购人。”"
	q := DraftRequest{Sources: []DraftSource{version(1, denial)}, Query: "购票人"}
	out, err := Draft(t.Context(), "n", q)
	if err != nil || len(out.Updates[0].Denials) != 1 || len(out.DenialRefs) != 1 {
		t.Fatal(err, out)
	}
	start := out.Updates[0]
	for _, row := range []struct {
		body string
		want int
	}{
		{"船靠了岸。", 1}, {"票面写着“购票人：许海”。", 1}, {"“购票人是许海。”那人说。", 1},
		{"持票人是许海。", 1}, {"购票人是许海。购票人是张建国。", 1}, {"购票人是许海。", 0},
	} {
		q.Sources = []DraftSource{start, version(2, row.body)}
		r, err := Draft(t.Context(), "n", q)
		if err != nil || len(r.DenialRefs) != row.want {
			t.Fatal(row, err, r)
		}
		q.CheckLast = true
		before, err := Draft(t.Context(), "n", q)
		if err != nil || len(before.DenialRefs) != 1 || before.DenialRefs[0].Version != start.Version {
			t.Fatal("candidate cannot change earlier state", err, before)
		}
		q.CheckLast = false
	}
	q.Sources = []DraftSource{start}
	q.Sources[0].Denials[0].Topic = "持票人"
	if _, err := Draft(t.Context(), "n", q); err == nil {
		t.Fatal("tampered projection")
	}
}
