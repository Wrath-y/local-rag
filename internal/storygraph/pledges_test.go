package storygraph

import (
	"testing"
)

var pledgeCast = []Name{{Canonical: "顾青", Aliases: []string{"青哥"}}, {Canonical: "唐梨"}, {Canonical: "周平"}}

const keyPledge = "顾青答应明早把铜钥匙还给唐梨"
const keyTask = "第四章让顾青兑现归还铜钥匙的承诺"
const keyReturn = "顾青终于把铜钥匙还给了唐梨"

func TestFutureHandoffDoesNotChangeCurrentHolder(t *testing.T) {
	for _, line := range []string{keyPledge, "顾青承诺把铜钥匙交给唐梨", "顾青明日会把铜钥匙交给唐梨", "顾青计划把铜钥匙还给唐梨", "顾青本想把铜钥匙还给唐梨"} {
		r, err := Draft(t.Context(), "n", DraftRequest{Characters: pledgeCast, Sources: []DraftSource{version(1, line+"。")}})
		if err != nil {
			t.Fatal(err)
		}
		src := r.Updates[0]
		for _, link := range src.Links {
			if link.Type != Mention {
				t.Errorf("planned transfer is not an interaction: %s %+v", line, link)
			}
		}
		if len(src.Items) != 0 || len(r.ItemRefs) > 0 {
			t.Errorf("false ownership: %s %+v", line, src.Items)
		}
	}
}
func TestPromiseIsGroundedInSelectedVersionAndCanBeRewound(t *testing.T) {
	text := "雪停了❄️。" + keyPledge + "。"
	req := DraftRequest{Characters: pledgeCast, Sources: []DraftSource{version(1, text), version(2, "顾青继续赶路。"), version(3, "周平拦住顾青。")}, ChapterTask: keyTask}
	r, err := Draft(t.Context(), "novel", req)
	if err != nil || len(r.Pledges) != 1 || r.Pledges[0].Fulfilled != nil || r.Pledges[0].Task != keyTask || len(r.Updates[0].PledgeEvents) != 1 {
		t.Fatal(err, r)
	}
	p := r.Updates[0].PledgeEvents[0]
	if p.Kind != "promise" || p.Actor != "顾青" || p.Receiver != "唐梨" || p.When != "明早" || p.Item != "铜钥匙" || p.Family != "return" || string([]rune(text)[p.Start:p.End]) != keyPledge {
		t.Fatal(p)
	}
	prior := r.Updates
	req.CheckLast = true
	for _, body := range []string{
		"顾青说他明早一定会把铜钥匙还给唐梨。", "顾青把铜钥匙借给唐梨。", "顾青把铁钥匙还给唐梨。", "顾青把铜钥匙还给周平。", "青哥没有把铜钥匙还给唐梨。", "唐梨把铜钥匙还给顾青。",
		"如果顾青把铜钥匙还给唐梨。", "“" + keyReturn + "。”周平说。", "据说" + keyReturn + "。", keyReturn + "。唐梨没有接。", "上次顾青把铜钥匙还给唐梨。", keyReturn + "？", "顾青打算把铜钥匙还给唐梨。", "昨日的旧事：" + keyReturn + "。", "顾青承诺把铜钥匙还给唐梨。",
	} {
		req.Sources = append(prior, version(4, body))
		got, err := Draft(t.Context(), "novel", req)
		if err != nil || len(got.Pledges) != 1 || got.Pledges[0].Fulfilled != nil || got.Pledges[0].Task != keyTask {
			t.Errorf("closed too early %q %v %+v", body, err, got.Pledges)
		}
	}
	req.Sources = append(prior, version(4, "青哥如约把那把铜钥匙交还给唐梨。"))
	got, err := Draft(t.Context(), "novel", req)
	if err != nil || len(got.Pledges) != 1 || got.Pledges[0].Fulfilled == nil || got.Pledges[0].Fulfilled.Version != req.Sources[3].Version || got.Pledges[0].Opened.Version != prior[0].Version || got.Pledges[0].Task != keyTask || got.Aliases["青哥"] != "顾青" {
		t.Fatal(err, got)
	}
	req.CheckLast = false
	req.Sources = append(append([]DraftSource(nil), prior...), got.Updates...)
	future, err := Draft(t.Context(), "novel", req)
	if err != nil || len(future.Pledges) != 0 {
		t.Fatal("stale promise", err, future)
	}
	req.Sources = prior
	rewind, err := Draft(t.Context(), "novel", req)
	if err != nil || len(rewind.Pledges) != 1 || rewind.Pledges[0].Fulfilled != nil {
		t.Fatal("rewind", err, rewind)
	}
}

func TestDialoguePledgeAndAmbiguity(t *testing.T) {
	const words = "顾青对唐梨说：“我答应，明天把三十文还给你。”"
	req := DraftRequest{Characters: pledgeCast, Sources: []DraftSource{version(1, words), version(2, "顾青把三十文还给唐梨。")}, ChapterTask: "第二章兑现归还三十文的承诺", CheckLast: true}
	got, err := Draft(t.Context(), "novel", req)
	if err != nil || len(got.Pledges) != 1 || got.Pledges[0].Fulfilled == nil || got.Pledges[0].Task == "" || got.Updates[0].PledgeEvents[0].Quote != words {
		t.Fatal(err, got)
	}
	for _, task := range []string{"", "明早见面", "第三章别让顾青兑现归还铜钥匙的承诺", "顾青会不会兑现归还铜钥匙的承诺", "顾青准备兑现归还铜钥匙的承诺", "周平兑现归还铜钥匙的承诺", "唐梨兑现把铜钥匙还给顾青的承诺", "顾青兑现出借铜钥匙的承诺", "顾青兑现归还铁钥匙的承诺", "兑现归还另一把铜钥匙的承诺"} {
		req.ChapterTask = task
		req.Sources = []DraftSource{version(1, keyPledge+"。"), version(2, "天亮了。")}
		got, err := Draft(t.Context(), "novel", req)
		if err != nil || len(got.Pledges) != 1 || got.Pledges[0].Task != "" {
			t.Errorf("false deadline %s: %v %+v", task, err, got.Pledges)
		}
	}
	req.ChapterTask = keyTask
	req.Sources = []DraftSource{version(1, keyPledge+"。周平答应把铜钥匙还给唐梨。"), version(4, "天亮了。")}
	got, err = Draft(t.Context(), "novel", req)
	if err != nil || len(got.Pledges) != 2 || got.Pledges[0].Task != "" || got.Pledges[1].Task != "" {
		t.Fatal("competing promises", err, got)
	}
}

func TestIncompletePledgeEvidenceOrModifiedCache(t *testing.T) {
	req := DraftRequest{Characters: pledgeCast, Sources: []DraftSource{version(1, keyPledge+"。"), version(4, "周平把账本交给唐梨。周平把信封递给顾青。唐梨把令牌交给顾青。周平把银票交给顾青。"+keyReturn+"。")}, ChapterTask: keyTask, CheckLast: true}
	got, err := Draft(t.Context(), "novel", req)
	if err != nil || len(got.Pledges) != 1 || !got.Pledges[0].Uncertain || got.Pledges[0].Task != "" || !got.Truncated || !got.Updates[1].PledgesClipped || got.Pledges[0].Fulfilled != nil {
		t.Fatal(err, got)
	}
	req.Sources = got.Updates
	req.Sources[0].PledgeEvents[0].Family = "lend"
	if _, err := Draft(t.Context(), "novel", req); err == nil {
		t.Fatal("tampered cached action")
	}
}
