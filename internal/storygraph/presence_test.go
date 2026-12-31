package storygraph

import (
	"strings"
	"testing"
)

func TestPresenceRequiresAdjacentSourcesAndLiteralSamePlace(t *testing.T) {
	for _, tc := range []struct {
		prior, current string
		want           bool
	}{
		{"丁川走出面馆。", "丁川在面馆坐下。", true},
		{"丁川走出面馆。", "阿川在面馆坐下。", true},
		{"丁川走出面馆。", "丁川回到面馆。丁川在面馆坐下。", false},
		{strings.Repeat("雨", 320) + "。丁川走出面馆。丁川回到面馆。", "丁川在面馆坐下。", false},
		{"丁川走出面馆。", "丁川回到码头。丁川在面馆坐下。", true},
		{"丁川走出面馆。丁川回到码头。", "丁川在面馆坐下。", true},
		{"丁川走出面馆。", "丁川在码头坐下。", false},
		{"丁川走出面馆。", "丁川把面碗推到面馆的柜台上。", false},
		{"丁川走出面馆。", "丁川在面馆外等候。", false},
		{"丁川走出面馆。", "丁川在面馆门外等候。", false},
		{"丁川走出面馆。", "他在面馆坐下。", false},
		{"他走出了面馆。", "丁川在面馆坐下。", false},
		{"丁川打算走出面馆。", "丁川在面馆坐下。", false},
		{"“丁川走出面馆。”", "丁川在面馆坐下。", false},
		{"丁川走出面馆。" + strings.Repeat("风", 301) + "。", "丁川在面馆坐下。", false},
		{"丁川走出面馆。", "丁川没有在面馆坐下。", false},
	} {
		req := DraftRequest{Characters: []Name{{Canonical: "丁川", Aliases: []string{"阿川"}}}, CheckLast: true, Sources: []DraftSource{version(1, tc.prior), version(2, tc.current)}}
		out, err := Draft(t.Context(), "scope", req)
		if err != nil || (len(out.PresenceConflicts) > 0) != tc.want {
			t.Errorf("%q / %q got %+v %v", tc.prior, tc.current, out.PresenceConflicts, err)
			continue
		}
		if tc.want {
			pair := out.PresenceConflicts[0]
			for i, r := range []DraftRef{pair.Previous, pair.Current} {
				p := out.Updates[i].Presence[r.Index]
				body := []rune(req.Sources[i].Text)
				if string(body[p.Start:p.End]) != p.Quote {
					t.Fatal("wrong span", p)
				}
			}
		}
		req.Sources = out.Updates
		out2, err := Draft(t.Context(), "scope", req)
		if err != nil || len(out2.PresenceConflicts) != len(out.PresenceConflicts) {
			t.Fatal("cached projection", err)
		}
	}
}
