package storygraph

import (
	"strings"
	"testing"
)

func TestPublishedEvidenceStaysSeparateAndRepairNeedsSameReference(t *testing.T) {
	in := DraftRequest{Published: []Link{{"陆非", "生父", "陆沉"}}, Query: "阿非", Characters: []Name{{"陆非", []string{"阿非", "少主"}}}, CheckLast: true}
	for _, tc := range []struct {
		line      string
		bad, good int
	}{
		{"阿非的生父是张三。", 1, 0},
		{"陆沉是少主的生父。", 0, 1},
		{"陆非的义父是张三。", 0, 0},
		{"阿非捧着家谱。", 0, 0},
	} {
		in.Sources = []DraftSource{version(1, "陆非的生父是张三。"), version(2, tc.line)}
		out, err := Draft(t.Context(), "branch", in)
		if err != nil || len(out.Conflicts) != tc.bad || len(out.Agreements) != tc.good || len(out.Selected) != 1 || out.Selected[0].Version != "v1" {
			t.Fatal(out, err)
		}
		for _, c := range append(out.Conflicts, out.Agreements...) {
			if !c.Previous.Published || c.Previous.Version != "" || c.Current.Version != "v2" {
				t.Fatal(c)
			}
		}
	}
	in.Published = append(in.Published, Link{"陆非", "生父", "赵川"})
	in.Sources = []DraftSource{version(1, "阿非的生父是张三。")}
	out, err := Draft(t.Context(), "branch", in)
	if err != nil || !out.Truncated || len(out.Conflicts) > 0 || len(out.Agreements) > 0 {
		t.Fatal(out, err)
	}
}
func TestRestrictedInteractionsAndDirection(t *testing.T) {
	known := names{"顾青": "顾青", "唐梨": "唐梨", "阿青": "顾青", "老唐": "", "周砚": "周砚"}
	for _, tc := range []struct{ s, kind, from, to string }{
		{"顾青拜唐梨为师", "拜…为师", "顾青", "唐梨"},
		{"唐梨收顾青为徒", "收…为徒", "唐梨", "顾青"},
		{"顾青把契纸交给了唐梨", "交给", "顾青", "唐梨"},
		{"阿青从唐梨手里接过那把锁", "从…手里接过", "阿青", "唐梨"},
		{"顾青向唐梨求助", "向…求助", "顾青", "唐梨"},
		{"顾青的妹妹唐梨进门", "妹妹", "顾青", "唐梨"},
		{"唐梨一把拽住顾青的衣角", "拽住", "唐梨", "顾青"},
	} {
		e, _ := extract(tc.s+"。", known)
		if len(e) != 1 || !validEvidence(e[0]) || e[0].Link != (Link{tc.from, tc.kind, tc.to}) || e[0].Quote != tc.s {
			t.Errorf("%q: %v", tc.s, e)
		}
	}
	raw := "唐梨没有向顾青求助。顾青将契纸交给了别人。老唐的师父是周砚。路人救下顾青。唐梨假如把契纸交给顾青。"
	if links, _ := extract(raw, known); len(links) != 0 {
		t.Fatal(links)
	}
	g := graph{arcs: []arc{{Link: Link{"顾青", Mention, "周砚"}}, {Link: Link{"顾青", "师承", "唐梨"}}, {Link: Link{"唐梨", "救下", "柳泉"}}, {Link: Link{"周砚", "杀死", "陈早"}}}}
	s, cut, err := g.selectLinks(t.Context(), "顾青", nil, 2, 2, false)
	if err != nil || !cut || len(s) != 2 || s[0].index != 1 || s[1].index != 2 || s[1].hop != 2 {
		t.Fatal(s, cut, err)
	}
}
func TestNarrationTipsNeedIndependentSources(t *testing.T) {
	req := DraftRequest{Characters: []Name{{"沈棠", []string{"阿棠"}}, {"周砚", nil}}, CheckLast: true}
	const a = "沈棠放下了账本。她想出去看看。"
	const b = "阿棠站在窗下，她向桥头望去。"
	const c = "沈棠抱起灯笼。他来不及回头。"
	for _, tc := range []struct {
		past, current     string
		preferred, shifts int
	}{
		{a + "\n" + b, c, 1, 1}, {a, c, 0, 0}, {a + "\n" + a, c, 0, 0}, {a + "\n" + b + "\n" + c, c, 0, 0},
		{a + "\n" + b, "沈棠拦住周砚。他抬头看了一眼。", 1, 0},
		{a + "\n" + b, "沈棠靠在柜台边，脸上没有表情。他摊开账簿。", 1, 1},
		{a + "\n" + b, "沈棠立刻追了出去，他们拦住马车。", 1, 0},
		{a + "\n" + b, "“沈棠站起身，他来晚了。”", 1, 0},
		{a + "\n" + b, "“今天歇业。”沈棠关上窗户。他转身进屋。", 1, 1},
		{a + "\n" + b, "沈棠遇见一位老者。他急忙点头。", 1, 0},
	} {
		req.Sources = []DraftSource{version(1, "🪶\n"+tc.past), version(2, tc.current)}
		got, err := Draft(t.Context(), "book", req)
		if err != nil || len(got.Preferred) != tc.preferred || len(got.Shifts) != tc.shifts {
			t.Fatalf("%q %q: %+v %v", tc.past, tc.current, got, err)
		}
		if tc.shifts > 0 {
			s := got.Shifts[0]
			f := got.Updates[0].Forms[s.Previous.Index]
			if f.Word != "她" || got.Updates[1].Forms[s.Current.Index].Word != "他" || !strings.HasPrefix(f.Quote, "阿棠") || string([]rune(req.Sources[0].Text)[f.Start:f.End]) != f.Quote {
				t.Fatal(got)
			}
			req.Sources = got.Updates
			repeat, err := Draft(t.Context(), "book", req)
			if err != nil || len(repeat.Updates) != 0 || len(repeat.Shifts) != 1 {
				t.Fatal(repeat, err)
			}
		}
	}
}
