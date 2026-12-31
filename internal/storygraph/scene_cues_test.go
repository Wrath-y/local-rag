package storygraph

import (
	"strings"
	"testing"
)

func TestSceneCueRecordedTrialAndNegativeCases(t *testing.T) {
	prior := "男人抬起眼，目光与小满相触。他没有接话，只是把那纸片收了回去。\n\n他没有多说，转身走向门口。门被轻轻带上，只留下空气中那股冷意。"
	next := "小满将账本收好。\n\n男人没有动，他只是从口袋里掏出一张皱巴巴的钞票。"
	check := func(a, b string, want bool) {
		t.Helper()
		req := DraftRequest{CheckLast: true, Sources: []DraftSource{version(1, a), version(2, b)}}
		out, err := Draft(t.Context(), "scope", req)
		if err != nil || (len(out.SceneWarnings) > 0) != want {
			t.Fatalf("want %v got %+v err %v", want, out.SceneWarnings, err)
		}
		if want {
			for i, ref := range []DraftRef{out.SceneWarnings[0].Previous, out.SceneWarnings[0].Current} {
				x := out.Updates[i].SceneExits
				if i == 1 {
					x = out.Updates[i].SceneVisitors
				}
				p := x[ref.Index]
				if string([]rune(req.Sources[i].Text)[p.Start:p.End]) != p.Quote {
					t.Fatal(p)
				}
			}
		}
		req.Sources = out.Updates
		again, err := Draft(t.Context(), "scope", req)
		if err != nil || len(again.SceneWarnings) != len(out.SceneWarnings) {
			t.Fatal("cached", err)
		}
	}
	check(prior, next, true)
	check(strings.Repeat("雨", 99000)+"。\n\n"+prior, next, true)
	check(prior+"  ", next, true)
	check("“男人站着。”\n\n他转身走向门口。门被轻轻带上。", next, false)
	check("那个男人站着。\n\n他转身走向门口。门被轻轻带上。", next, false)
	check(prior, "第二天，男人没有动。", false)
	check(prior, "男人走进店里。男人没有动。", false)
	check(prior+"\n\n他又回到店里。", next, false)
	check(prior, "“那个时候。男人坐在桌边。”", false)
	check(prior, "‘从前。男人坐在桌边。’", false)
	check(prior, "另一个男人进了屋。男人没有动。", false)
	check(prior, "女人没有动。", false)
	check(strings.Replace(prior, "门被轻轻带上", "门没有关上", 1), next, false)
	check(strings.Replace(prior, "转身走向门口", "转身走向柜台", 1), next, false)
	check(prior, "“男人没有动。”", false)
	check(prior, strings.Repeat("风", 301)+"。男人没有动。", false)
}
