package storygraph

import (
	"strings"
	"testing"
)

func TestStyleWindowOnlyCountsRecentNarration(t *testing.T) {
	a := "🪶她的语气不容置疑。“不容置疑。目光目光目光。”他带着不容置疑的口气说。"
	b := "她的声音很轻，却不容置疑。"
	c := "“不容置疑。目光落在纸上。”他回答。"
	req := DraftRequest{Sources: []DraftSource{version(1, a), version(2, b), version(3, c)}, CheckLast: true}
	out, err := Draft(t.Context(), "n", req)
	if err != nil || len(out.StyleRepeats) != 1 || out.StyleRepeats[0].Word != "不容置疑" || out.StyleRepeats[0].Count != 3 || len(out.StyleRepeats[0].Refs) != 2 || len(out.Updates[2].StyleUses) > 0 {
		t.Fatal(err, out)
	}
	for _, x := range out.Updates[0].StyleUses {
		for _, pos := range x.Positions {
			if !strings.HasPrefix(string([]rune(a)[pos:]), x.Word) {
				t.Fatal(x)
			}
		}
	}
	req.Sources = append(out.Updates, version(4, c), version(5, c), version(6, strings.Repeat("她的语气不容置疑。", 10)))
	later, err := Draft(t.Context(), "n", req)
	if err != nil || len(later.StyleRepeats) != 0 {
		t.Fatal("stale or current evidence", err, later.StyleRepeats)
	}
	req.Sources[0].StyleUses[0].Positions = []int{2, 2}
	if _, err := Draft(t.Context(), "n", req); err == nil {
		t.Fatal("duplicate position")
	}
}
