package storygraph

import (
	"strings"
	"testing"
)

func TestNamedNarrationRecognizesTheSubjectsOwnActions(t *testing.T) {
	const first = "小满的动作停住了。她看着他，又看了看柜台上的账单。"
	const second = "小满的指尖在那张账单上轻轻摩挲了一下。她感觉到，这一碗的重量很沉。"
	const next = "小满的呼吸滞了一下。他知道，这句话不是在问他认识一个路人。"
	const later = "小满的心跳开始加速，他感觉自己像是被拽回了十年前的某个瞬间。"
	const other = "小满看着丁川，他没有急着回答。"
	req := DraftRequest{Cast: "角色：小满（店主）、丁川（旧客）", CheckLast: true}
	for _, tc := range []struct {
		old, body        string
		preferred, shift int
	}{
		{first + "\n\n" + second, next + "\n\n" + later, 1, 1},
		{first + "\n\n" + second, other, 1, 0},
		{first + "\n\n" + first, next, 0, 0},
		{first + "\n\n" + next, later, 0, 0},
		{first + "\n\n" + second, strings.Replace(next, "他知道", "她知道", 1), 1, 0},
	} {
		req.Sources = []DraftSource{version(1, "🪶\n"+tc.old), version(2, "🍜\n"+tc.body)}
		r, err := Draft(t.Context(), "noodle", req)
		if err != nil || len(r.Preferred) != tc.preferred || len(r.Shifts) != tc.shift {
			t.Errorf("want %d/%d, got %+v, %+v; %v", tc.preferred, tc.shift, r.Preferred, r.Shifts, err)
			continue
		}
		if tc.shift == 0 {
			continue
		}
		if len(r.Updates[0].Forms) != 2 || len(r.Updates[1].Forms) != 2 {
			t.Fatal("lost paragraph", r.Updates)
		}
		for i, ref := range []DraftRef{r.Shifts[0].Previous, r.Shifts[0].Current} {
			f := r.Updates[i].Forms[ref.Index]
			if f.Name != "小满" || f.Word != []string{"她", "他"}[i] || string([]rune(req.Sources[i].Text)[f.Start:f.End]) != f.Quote {
				t.Fatal(f)
			}
		}
		req.Sources = r.Updates
		reused, err := Draft(t.Context(), "noodle", req)
		if err != nil || len(reused.Shifts) != 1 || reused.Shifts[0] != r.Shifts[0] {
			t.Fatal("cached form differs", reused, err)
		}
	}
}

func TestNarrationDoesNotAttributeAnotherPersonToPossessor(t *testing.T) {
	n := names{"小满": "小满", "丁川": "丁川"}
	for _, line := range []string{
		"小满的母亲走进来。她看了眼账单。", "小满的师父端来一碗面。他把碗放在桌上。",
		"小满的动作引来一位食客。他抬头打了个招呼。", "小满的呼吸让丁川心头一紧。他赶紧移开了眼睛。",
		"小满的动作停住了，门外有人。他摘下帽子。", "小满的指尖在丁川衣襟上停住。他接住面碗。",
		"小满的动作停住了。他们都看见门口来了人。", "“小满的心沉了下去。她没有抬头。”",
		"小满的心跳开始加速，他人还没进店。", "小满的呼吸滞了一下。\n他接着说。", "小满的指尖在一名伙计肩上停住。他过来帮忙。",
	} {
		if got, _ := forms(line, n); len(got) > 0 {
			t.Errorf("uncertain reference %s %+v", line, got)
		}
	}
}
