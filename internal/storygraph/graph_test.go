package storygraph

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Wrath-y/local-rag/internal/graphsnapshot"
	"github.com/Wrath-y/local-rag/internal/metadatafilter"
)

func version(i int, text string) DraftSource {
	return DraftSource{Version: fmt.Sprintf("v%d", i), Number: i, Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(text))), Text: text}
}
func TestDraftRangesAndIdentity(t *testing.T) {
	text := "他敲门。🪶 顾青往门里看。 顾青师承唐梨。唐梨救过柳泉。\n父亲摇头。唐梨是顾青的师父。顾青的生父是秦岭。"
	s := version(1, text)
	req := DraftRequest{Query: "阿青决定回家", Characters: []Name{{"顾青", []string{"阿青"}}}, Sources: []DraftSource{s}}
	got, e := Draft(t.Context(), "book-a", req)
	if e != nil || len(got.Updates) != 1 || len(got.Updates[0].Links) != 4 || len(got.Selected) != 4 || got.Selected[3].Hop != 2 {
		t.Fatal(got, e)
	}
	for _, l := range got.Updates[0].Links {
		if string([]rune(text)[l.Start:l.End]) != l.Quote {
			t.Fatal(l)
		}
	}
	if l := got.Updates[0].Links[2]; l.From != "顾青" || l.Type != "师父" || l.To != "唐梨" {
		t.Fatal(l)
	}
	req.Sources = got.Updates
	cached, e := Draft(t.Context(), "book-a", req)
	if e != nil || len(cached.Updates) > 0 || !reflect.DeepEqual(got.Selected, cached.Selected) {
		t.Fatal(cached, e)
	}
	req.Query = "柳泉"
	back, e := Draft(t.Context(), "book-a", req)
	if e != nil || back.Selected[0].Index != 1 || back.Selected[0].Hop != 1 {
		t.Fatal(back, e)
	}
	req.Sources = append(req.Sources, version(2, "阿青的生父是李强。"))
	req.CheckLast = true
	compared, e := Draft(t.Context(), "book-a", req)
	if e != nil || len(compared.Conflicts) != 1 || compared.Conflicts[0].Previous.Version != "v1" {
		t.Fatal(compared, e)
	}
	for _, r := range compared.Selected {
		if r.Version == "v2" {
			t.Fatal("candidate leaked into prior")
		}
	}
	req.Characters = append(req.Characters, Name{"李青", []string{"阿青"}})
	ambiguous, e := Draft(t.Context(), "book-a", req)
	if e != nil || len(ambiguous.Conflicts) != 0 {
		t.Fatal("ambiguous alias", ambiguous, e)
	}
	if _, ok := Policy(req.Characters).Aliases["阿青"]; ok {
		t.Fatal("silently merged aliases")
	}
}
func TestDraftFiltersAndTime(t *testing.T) {
	raw := "“顾青师承李浩。”据说，顾青的母亲是林敏。顾青不是唐梨的师父。顾青杀了李浩？他没有救助唐梨。假如秦安与任杰结盟，秦安与夏星反目。"
	if links, _ := extract(raw, nil); len(links) > 0 {
		t.Fatal(links)
	}
	drafts := []DraftSource{version(1, "秦安与唐梨结盟。唐梨与任安结盟。秦安与吴明结盟。"), version(2, "唐梨与秦安决裂。")}
	flashback := append(drafts, version(3, "唐梨与秦安曾经结盟。"))
	retained, e := Draft(t.Context(), "scope", DraftRequest{Query: "秦安", Sources: flashback})
	if e != nil || len(retained.Selected) != 3 || retained.Selected[0].Version != "v2" {
		t.Fatal("flashback replaced the present", retained, e)
	}
	for _, q := range []string{"秦安", "没写姓名"} {
		got, e := Draft(t.Context(), "scope", DraftRequest{Query: q, Sources: drafts})
		if e != nil || len(got.Selected) != 3 {
			t.Fatal(got, e)
		}
		for _, hit := range got.Selected {
			if hit.Version == "v1" && hit.Index == 0 {
				t.Fatal("retired link", got)
			}
		}
	}
	less, e := Draft(t.Context(), "scope", DraftRequest{Query: "秦安", Sources: drafts[:1]})
	if e != nil || len(less.Selected) != 3 {
		t.Fatal("future chapter changed old projection", less, e)
	}
	if got, e := Draft(t.Context(), "scope", DraftRequest{Query: "秦安", Sources: []DraftSource{version(1, strings.Repeat("顾青师承唐梨。", 24))}}); e != nil || !got.Truncated || len(got.Updates[0].Links) != MaxSourceLinks {
		t.Fatal("unbounded", got, e)
	}
}
func TestDraftInvalidInputs(t *testing.T) {
	a, b := version(1, "林小舟师承唐梨。"), version(2, "陈早救助小舟。")
	bad := a
	bad.Text = "别的版本"
	empty := a
	empty.Text = ""
	badReceipt := empty
	badReceipt.Links = []Evidence{{Link: Link{"人物", "关系", "对象"}, Quote: "伪造", Start: 0, End: 2}}
	for _, seq := range [][]DraftSource{nil, {a, a}, {b, a}, {bad}, {empty}, {badReceipt}} {
		if _, err := Draft(t.Context(), "scope", DraftRequest{Query: "甲", Sources: seq}); err == nil {
			t.Fatal("accepted", seq)
		}
	}
}

func TestDuplicateCharacterLabelsAndAliasShadows(t *testing.T) {
	n := names{}
	n.register(Name{"小舟", []string{"舟哥"}})
	n.register(Name{"小舟", []string{"船长"}})
	for _, name := range []string{"小舟", "舟哥", "船长"} {
		if n.resolve(name) != "" {
			t.Fatal("ambiguous character joined", name)
		}
	}
}

func TestStatesRemainOutsidePersonRelationships(t *testing.T) {
	data := json.RawMessage(`{"confirmation":"confirmed"}`)
	f := metadatafilter.Filter{All: []metadatafilter.Condition{{Field: "confirmation", Op: "eq", Value: "confirmed"}}}
	rows := publishedRows{}
	for _, name := range []string{"林舟", "杨帆", "港口", "掌柜", "客栈"} {
		kind := "entity"
		if name == "客栈" {
			kind = "location"
		}
		rows.nodes = append(rows.nodes, graphsnapshot.Node{ID: name, Label: name, Type: kind, Properties: data})
	}
	for target, kind := range map[string]string{"杨帆": "救下", "港口": "location", "掌柜": "身份", "客栈": "住宿"} {
		rows.edges = append(rows.edges, graphsnapshot.Edge{ID: target, From: "林舟", To: target, Type: kind, RelationKind: "explicit", Properties: data})
	}
	got, err := SelectPublished(t.Context(), rows, f, "林舟", nil, 2, 10)
	if err != nil || len(got.Refs) != 1 || got.Refs[0].EdgeID != "杨帆" {
		t.Fatal(got, err)
	}
}

type publishedRows struct {
	nodes []graphsnapshot.Node
	edges []graphsnapshot.Edge
}

func (p publishedRows) StoryNodes(_ context.Context, visit func(graphsnapshot.Node)) error {
	for _, node := range p.nodes {
		visit(node)
	}
	return nil
}
func (p publishedRows) StoryEdges(_ context.Context, ids []string, visit func(graphsnapshot.Edge) bool) error {
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	for _, edge := range p.edges {
		if (set[edge.From] || set[edge.To]) && !visit(edge) {
			break
		}
	}
	return nil
}
func TestPublishedNoSeedCompetitionAndAliasScope(t *testing.T) {
	approved := json.RawMessage(`{"confirmation":"confirmed","valid_from_order":1}`)
	f := metadatafilter.Filter{All: []metadatafilter.Condition{{Field: "confirmation", Op: "eq", Value: "confirmed"}, {Field: "valid_from_order", Op: "lte", Value: 2}}}
	var p publishedRows
	for i, name := range []string{"顾青", "唐梨", "柳泉", "未来", "外人"} {
		n := graphsnapshot.Node{ID: fmt.Sprint(i), Type: "character", Label: name, Properties: approved}
		if i == 0 {
			n.Properties = json.RawMessage(`{"confirmation":"confirmed","valid_from_order":1,"data":{"aliases":["青衣"]}}`)
		}
		if i == 3 {
			n.Properties = json.RawMessage(`{"confirmation":"confirmed","valid_from_order":3}`)
		}
		p.nodes = append(p.nodes, n)
	}
	for i, rel := range []string{"师承", "救助", "前往", "背叛"} {
		edge := graphsnapshot.Edge{ID: fmt.Sprint(i), From: fmt.Sprint(i), To: fmt.Sprint(i + 1), Type: rel, RelationKind: "explicit", Properties: approved}
		if i == 3 {
			edge.RelationKind = "inferred"
			edge.From = "0"
		}
		p.edges = append(p.edges, edge)
	}
	p.nodes = append(p.nodes, graphsnapshot.Node{ID: "r", Type: "relationship", Label: "关系", Properties: json.RawMessage(`{"confirmation":"confirmed","valid_from_order":1,"data":{"subject":"顾青","relation":"同门","target":"纪知"}}`)})
	for i := 0; i < 5; i++ {
		hit, e := SelectPublished(t.Context(), p, f, "青衣决定回京", []string{"2", "1", "0"}, 2, 8)
		if e != nil || !reflect.DeepEqual(hit.Refs, []Ref{{EdgeID: "0", Hop: 1}, {NodeID: "r", Hop: 1}, {EdgeID: "1", Hop: 2}}) {
			t.Fatal(e, hit)
		}
	}
	hit, e := SelectPublished(t.Context(), p, f, "柳泉去了哪里", nil, 2, 1)
	if e != nil || !hit.Truncated || len(hit.Refs) != 1 || hit.Refs[0].EdgeID != "1" {
		t.Fatal(e, hit)
	}
}
