package storygraph

import (
	"fmt"
	"testing"
)

func TestSceneActionsRequireClearNamedActorsAndNeverExpand(t *testing.T) {
	names := names{"唐梨": "唐梨", "柳泉": "柳泉", "顾青": "顾青"}
	for _, tc := range []struct{ line, kind string }{
		{"唐梨立刻上前，挡在顾青身前，声音不高。", "挡在…身前"},
		{"唐梨将手里的纸条塞回顾青手中。", "塞回…手中"},
		{"唐梨笑了笑，伸手从怀里掏出一张折叠得整整齐齐的纸条，递给顾青。", "递给"},
		{"唐梨看向顾青，轻声问了句。", "看向"},
		{"唐梨的目光扫过顾青的手。", "扫过"},
		{"唐梨没有看顾青。", ""},
		{"唐梨后退半步，柳泉挡在顾青身前。", ""},
		{"唐梨喊了一声，他挡在顾青身前。", ""},
		{"“唐梨扶起顾青。”", ""},
		{"唐梨试图拉住顾青。", ""},
		{"唐梨也许看向顾青。", ""},
	} {
		links, _ := sceneInteractions(tc.line, names, nil)
		if tc.kind == "" {
			if len(links) != 0 {
				t.Error(tc, links)
			}
			continue
		}
		if len(links) != 1 || links[0].Link != (Link{"唐梨", tc.kind, "顾青"}) || !links[0].Scene || !validEvidence(links[0]) {
			t.Error(tc, links)
		}
	}
	req := DraftRequest{Cast: "角色：唐梨（师父）、顾青（徒弟）、柳泉（船夫）", Query: "顾青", Sources: []DraftSource{version(1, "唐梨看向顾青。\n唐梨救下柳泉。")}}
	out, err := Draft(t.Context(), "scope", req)
	if err != nil || len(out.Selected) != 1 || !out.Updates[0].Links[out.Selected[0].Index].Scene {
		t.Fatal(out, err)
	}
}
func TestRequestedPathSurvivesDenseFirstRing(t *testing.T) {
	g := graph{}
	for i := 0; i < 80; i++ {
		g.add(arc{Link: Link{"顾青", "徒弟", fmt.Sprintf("弟子%d", i)}, number: i + 10})
	}
	g.add(arc{Link: Link{"顾青", "师承", "唐梨"}, number: 2})
	g.add(arc{Link: Link{"唐梨", "救助", "柳泉"}, number: 3})
	for i, query := range []string{"顾青的师父救过谁？", "顾青有位故交，谁是救命恩人？"} {
		got, cut, err := g.selectLinks(t.Context(), query, nil, 2, 2, false)
		if err != nil || !cut || len(got) != 2 || got[0] != (pick{80, 1}) || got[1] != (pick{81, 2}) {
			t.Fatal(i, got, err)
		}
	}
	got, _, _ := g.selectLinks(t.Context(), "顾青拜师", nil, 1, 1, false)
	if len(got) != 1 || got[0] != (pick{80, 1}) {
		t.Fatal(got)
	}
}
