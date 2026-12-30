package storygraph

import (
	"strings"
	"testing"
)

func TestObjectChecksRequireCurrentTextAndNeverAssertAClaim(t *testing.T) {
	req := DraftRequest{Cast: "角色：顾青（锁匠）、柳泉（船夫）、唐梨（掌柜）", ChapterTask: "第五章当面对照两把锁，指出谁能换契纸，交代两把锁的去处。"}
	run := func() DraftResult {
		t.Helper()
		out, err := Draft(t.Context(), "draft", req)
		if err != nil || len(out.ObjectChecks) != 2 {
			t.Fatal(out, err)
		}
		return out
	}
	before := run()
	if before.ObjectChecks[0].Kind != "opportunity" || before.ObjectChecks[0].Proof != nil || before.ObjectChecks[1].Proof != nil || before.ObjectChecks[1].Item != "两把锁" {
		t.Fatal(before)
	}
	const text = "🗝️。顾青低声说：“只有唐梨才有机会换掉那张契纸。”顾青把两把锁交给柳泉。"
	req.Sources = []DraftSource{version(1, "只有顾青能换契纸。顾青带走两把锁。"), version(2, text)}
	req.CheckLast = true
	current := run()
	for i, want := range []string{"唐梨", "柳泉"} {
		proof := current.ObjectChecks[i].Proof
		if proof == nil || proof.Name != want || proof.Version != req.Sources[1].Version || string([]rune(text)[proof.Start:proof.End]) != proof.Quote {
			t.Fatal(current.ObjectChecks)
		}
	}
	if len(current.Updates[1].Items) != 1 || current.Updates[1].Items[0].Receiver != "柳泉" {
		t.Fatal("opportunity became handoff", current.Updates[1])
	}
	req.Sources = current.Updates
	cached := run()
	if cached.ObjectChecks[0].Proof != nil || cached.ObjectChecks[1].Proof != nil {
		t.Fatal("cached answers", cached)
	}
	req.Sources = []DraftSource{req.Sources[0], version(2, "顾青看了眼契纸，没说话。")}
	if got := run(); got.ObjectChecks[0].Proof != nil || got.ObjectChecks[1].Proof != nil {
		t.Fatal("another version", got)
	}
}

func TestObjectEvidenceRejectsSpeculationAndTemporaryHandling(t *testing.T) {
	const task = "指出谁能换契纸，交代两把锁的去处"
	names := names{"顾青": "顾青", "柳泉": "柳泉", "唐梨": "唐梨", "老柳": "柳泉", "阿青": ""}
	for _, tc := range []struct{ body, who, holder string }{
		{"只有顾青能换契纸。唐梨将两把锁收好。", "顾青", "唐梨"},
		{"老柳可以调换这张契纸。老柳拿走了两把锁。", "老柳", "老柳"},
		{"只有顾青能换掉契纸。柳泉把两把锁还给唐梨。", "顾青", "唐梨"},
		{"只有阿青能换契纸。顾青把两把锁交给阿青。", "", ""},
		{"顾青能换契纸吗？柳泉拿起了两把锁。", "", ""},
		{"唐梨说：“你换的。”柳泉握住两把锁。", "", ""},
		{"他不知道只有唐梨能换契纸。顾青带走了一把锁。", "", ""},
		{"顾青能换契纸，柳泉也能换契纸。顾青想收好两把锁。", "", ""},
		{"只有顾青能换账本。顾青打算把两把锁交给柳泉。", "", ""},
		{"也许柳泉能换契纸。柳泉没有把两把锁交给唐梨。", "", ""},
		{"只有顾青能换契纸。顾青收起两把锁。她又把两把锁放回桌面。", "顾青", ""},
		{"柳泉换掉了契纸。“唐梨带走了两把锁。”", "", ""},
		{"顾青大概能换契纸。顾青把两把锁交给柳泉的侄子。", "", ""},
		{"小唐梨能换契纸。顾青把两把锁交给柳泉。柳泉没接。", "", ""},
		{"柳泉能换契纸上的日期。顾青把两把锁交给柳泉，柳泉拒收。", "", ""},
		{"顾青把两把锁交给柳泉。柳泉退回街角等船。", "", "柳泉"},
		{"柳泉能换契纸。顾青把两把锁递给柳泉，柳泉顺手又推了回去。", "柳泉", ""},
		{"顾青把两把锁交给柳泉。唐梨没接他的话。", "", "柳泉"},
		{"顾青和柳泉能换契纸。唐梨拿着两把锁。", "", ""},
		{"顾青就是换契纸的人。" + strings.Repeat("唐梨收起两把锁。", MaxItems+1), "", ""},
	} {
		c, _ := objectChecks(task)
		s := version(1, tc.body)
		s.Items, s.ItemsClipped = itemUses(s.Text, names)
		checkObjects(c, s, names)
		for i, want := range []string{tc.who, tc.holder} {
			got := ""
			if c[i].Proof != nil {
				got = c[i].Proof.Name
			}
			if got != want {
				t.Errorf("%s [%d] got %q want %q", tc.body, i, got, want)
			}
		}
	}
	for _, line := range []string{"不要指出谁能换契纸", "如果证据足够，交代两把锁的去处", "“交代两把锁的去处。”", "指出谁能换契纸？", "指出谁换了契纸", "别提钥匙，交代两把锁的去处", "揭晓买票人的姓名"} {
		if got, _ := objectChecks(line); len(got) > 0 {
			t.Errorf("unsolicited %s %+v", line, got)
		}
	}
}

func TestObjectQuestionNoCardRequiresANameInPremiseAndCandidate(t *testing.T) {
	const task = "第五章指出谁能换船票，交代铜钥匙的去处。"
	const body = "船老大从舱里递出一盏灯。许青收好铜钥匙。\n\n船票角上盖着许家的私印。只有许安能换船票。"
	for _, tc := range []struct {
		premise string
		cards   []Name
		want    bool
	}{
		{"许青要在末班船到港前找到父亲许安。", nil, true},
		{"雨水漫过码头。", nil, false},
		{"许青要在末班船到港前找到父亲许安。", []Name{{Canonical: "老许", Aliases: []string{"许安", "许青"}}, {Canonical: "许平", Aliases: []string{"许安", "许青"}}}, false},
	} {
		req := DraftRequest{Premise: tc.premise, Characters: tc.cards, ChapterTask: task, CheckLast: true, Sources: []DraftSource{version(5, body)}}
		out, err := Draft(t.Context(), "object", req)
		if err != nil || len(out.ObjectChecks) != 2 {
			t.Fatal(out, err)
		}
		for i, name := range []string{"许安", "许青"} {
			p := out.ObjectChecks[i].Proof
			if (p != nil) != tc.want || p != nil && p.Name != name {
				t.Errorf("check %d %s want %v got %+v", i, tc.premise, tc.want, p)
			}
		}
	}
	original := names{}
	guess := objectNames("许青将铜钥匙交给许安。", "许青要在末班船到港前找到父亲许安。", original)
	if len(original) != 0 || guess["许安"] != "许安" || guess["许青"] != "许青" {
		t.Fatal(original, guess)
	}
	if len(objectNames("只有小许安能换船票。", "许安", original)) != 0 {
		t.Fatal("partial name accepted")
	}
}
