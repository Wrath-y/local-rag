package storygraph

import "testing"

func TestOrderCheckOnlyAcceptsTwoActualActionsByOneActor(t *testing.T) {
	task := "第一章有客人付了两碗面钱，却只点一碗。"
	n := names{"小满": "小满", "丁川": "丁川"}
	for _, tc := range []struct {
		body     string
		accepted bool
	}{
		{"客人付了两碗面钱。客人只点了一碗面。", true},
		{"客人付了两碗面钱，却只点了一碗。", true},
		{"客人付了两碗面钱，却只点了一碗汤。", false},
		{"客人付了两碗素面的钱。他从钱包里抽出两张十元，递给小满。小满打开钱盒找了四元，连同找零的小票递回去。客人收下四元，把小票折成两折，压在桌角。\n\n客人只点了一碗素面。", true},
		{"客人付了两碗面钱。小满开了钱盒。客人只点了一碗面。", true},
		{"客人付了两碗面钱。转天换了客人。客人只点了一碗面。", false},
		{"“招牌写着。客人付了两碗面钱。客人只点了一碗面。”", false},
		{"客人付了十二碗面钱。客人只点了一碗面。", false},
		{"客人付了两碗面钱。客人只点了一碗面。客人又点了两碗面。", false},
		{"客人付了两碗面钱。客人只点了一碗面。另一位客人付了两碗面钱。", false},
		{"客人付了两碗素面的钱。客人只点了一碗素面。", true},
		{"客人付了两碗素面的钱。客人只点了一碗牛肉面。", false},
		{"客人付了两碗面钱。客人只点了一碗面。小满收回账本。", true},
		{"客人付了两碗面钱。客人只点了一碗面。“本店不退款。”", true},
		{"客人付了两碗面钱。客人只点了一碗面。隔壁桌的客人要求退款。", true},
		{"一个客人付了两碗面钱。一个客人只点了一碗面。", true},
		{"客人付了两碗面钱。客人只点了一碗面。“面要软些？”小满问。", true},
		{"那位客人付了两碗面钱。\n\n那位客人只点了一碗面。", true},
		{"丁川付了两碗面钱。丁川点了一碗面。", true},
		{"客人只点了一碗面。客人付了两碗面钱。", true},
		{"客人点了两碗面。客人付了两碗面钱。", false},
		{"客人点了一碗面。客人只放下一张纸。", false},
		{"客人打算付两碗面钱。客人只点了一碗面。", false},
		{"客人没有付两碗面钱。客人只点了一碗面。", false},
		{"客人付了两碗面钱？客人只点了一碗面。", false},
		{"“客人付了两碗面钱。”客人只点了一碗面。", false},
		{"客人付了两碗面钱。顾客只点了一碗面。", false},
		{"丁川付了两碗面钱。小满只点了一碗面。", false},
		{"客人付了两碗面钱。客人点了一碗饭。", false},
		{"客人付了两碗面钱。客人点了一碗面。客人又点了两碗面。", false},
		{"客人付了两碗面钱。客人只点了一碗面。客人后来退款。", false},
		{"客人付了两碗面钱。客人只点了一碗面。客人把钱拿回。", false},
		{"客人付了两碗面钱。小满收回了账本。客人只点了一碗面。", false},
		{"客人付了两碗面钱。\n\n小满收好了账本。\n\n客人只点了一碗面。", false},
	} {
		c := orderChecks(task, DraftSource{Version: "v", Text: tc.body}, n)
		if len(c) != 1 {
			t.Fatal("task missing", task, c)
		}
		ok := c[0].Paid != nil && c[0].Ordered != nil
		if ok != tc.accepted {
			t.Errorf("%s: got %+v", tc.body, c[0])
		}
		if ok {
			for _, p := range []*OrderProof{c[0].Paid, c[0].Ordered} {
				if p.Version != "v" || p.Quote != string([]rune(tc.body)[p.Start:p.End]) {
					t.Fatal(p)
				}
			}
		}
	}
	for _, line := range []string{
		"第一章不要让客人付了两碗面钱，却只点一碗。",
		"第一章如果客人付了两碗面钱，却只点一碗。",
		"第一章客人付了两碗面钱，却只点一杯。",
	} {
		if got := orderChecks(line, DraftSource{}, n); len(got) > 0 {
			t.Error(line, got)
		}
	}
}

func TestOrderCheckRetainsExactTaskForOtherItems(t *testing.T) {
	task := "第二章一位客人付了三杯咖啡钱，却只点一杯。"
	got := orderChecks(task, DraftSource{Version: "v", Text: "客人付了三杯咖啡钱。客人点了一杯咖啡。"}, nil)
	if len(got) != 1 || got[0].Item != "咖啡" || got[0].PaidQuantity != 3 || got[0].OrderedQuantity != 1 || got[0].Paid == nil || got[0].Ordered == nil {
		t.Fatal(got)
	}
}
