package storygraph

import (
	"strings"
	"testing"
)

func TestExplicitRefusalAppliesToThisRecipientAcrossSentences(t *testing.T) {
	n := names{"唐梨": "唐梨", "柳泉": "柳泉", "顾青": "顾青", "老柳": "柳泉"}
	for _, tc := range []struct {
		reaction string
		want     int
	}{
		{"柳泉摇摇头，没接。", 0},
		{"老柳却不肯收下。", 0},
		{"柳泉收下了。", 1},
		{"柳泉退回街角等船。", 1},
		{"唐梨拒收。", 1},
		{"柳泉没接他的话。", 1},
	} {
		line := "顾青把铜钥匙交给柳泉。" + tc.reaction
		items, _ := itemUses(line, n)
		events, _ := pledgeEvents(line, n, "")
		payments, _ := paymentUses(strings.Replace(line, "铜钥匙", "三文", 1), n, "")
		if len(items) != tc.want || len(events) != tc.want || len(payments) != tc.want {
			t.Errorf("%s want %d, items %d promises %d payments %d", tc.reaction, tc.want, len(items), len(events), len(payments))
		}
	}
}

func TestItemsKeepLastLiteralHandoffAndLimitWarnings(t *testing.T) {
	const cast = "角色：顾青（锁匠）、柳泉（船夫）、唐梨（掌柜）"
	for _, tc := range []struct {
		prior, body, owner string
		warn               bool
	}{
		{"🪶。顾青把铜钥匙交给柳泉。", "顾青把铜钥匙塞给唐梨。", "柳泉", true},
		{"顾青把铜钥匙交给柳泉。", "柳泉将铜钥匙还给顾青。", "柳泉", false},
		{"顾青把两把锁收好。", "柳泉把那两把锁交给唐梨。", "顾青", true},
		{"顾青把钥匙收好。", "柳泉接过钥匙。", "顾青", false},
		{"顾青把铁钥匙交给柳泉。", "顾青收起铜钥匙。", "柳泉", false},
		{"她收好铜钥匙。", "柳泉把铜钥匙交给唐梨。", "", false},
		{"顾青把船票交给柳泉。柳泉把船票还给顾青。", "顾青收好船票。", "顾青", false},
		{"顾青把船票交给柳泉。", "柳泉把船票还给顾青。顾青把船票收好。", "柳泉", false},
	} {
		req := DraftRequest{Cast: cast, CheckLast: true, Sources: []DraftSource{version(1, tc.prior), version(2, tc.body)}}
		out, err := Draft(t.Context(), "scope", req)
		if err != nil || len(out.ItemRefs) != 1 || (len(out.ItemChanges) > 0) != tc.warn {
			t.Fatalf("%s / %s: %+v %v", tc.prior, tc.body, out, err)
		}
		last := out.Updates[0].Items[out.ItemRefs[0].Index]
		holder := last.Receiver
		if holder == "" {
			holder = last.Actor
		}
		if holder != tc.owner || string([]rune(tc.prior)[last.Start:last.End]) != last.Quote {
			t.Fatal(tc, last)
		}
		req.Sources = out.Updates
		got, e := Draft(t.Context(), "scope", req)
		if e != nil || len(got.Updates) != 0 || len(got.ItemRefs) != 1 || got.ItemRefs[0] != out.ItemRefs[0] || len(got.ItemChanges) != len(out.ItemChanges) {
			t.Fatal(got, e)
		}
	}
	for _, body := range []string{"“顾青收好钥匙。”", "顾青打算带走账本。", "顾青没有拿走契纸。", "顾青接过了钥匙？", "据说顾青把账本交给唐梨。"} {
		if items, _ := itemUses(body, names{"顾青": "顾青", "唐梨": "唐梨"}); len(items) != 0 {
			t.Error(body, items)
		}
	}
	if list, clipped := itemUses(strings.Repeat("顾青收好钥匙。", 8), names{"顾青": "顾青"}); !clipped || len(list) != MaxItems {
		t.Fatal(list, clipped)
	}
}
