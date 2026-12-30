package storygraph

import (
	"encoding/json"
	"fmt"
	"github.com/Wrath-y/local-rag/internal/graphsnapshot"
	"github.com/Wrath-y/local-rag/internal/metadatafilter"
	"testing"
)

// Read-side only. Excludes storage, indexing, network and embedding latency.
func BenchmarkStoryPublished(b *testing.B) {
	for _, size := range []int{500, 10000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			var rows publishedRows
			properties := json.RawMessage(`{"novel_id":"book","branch_id":"b","order_revision":1,"confirmation":"confirmed","valid_from_order":1,"valid_to_order":null}`)
			filter := metadatafilter.Filter{All: []metadatafilter.Condition{
				{Field: "novel_id", Op: "eq", Value: "book"}, {Field: "branch_id", Op: "eq", Value: "b"}, {Field: "order_revision", Op: "eq", Value: 1}, {Field: "confirmation", Op: "eq", Value: "confirmed"}, {Field: "valid_from_order", Op: "lte", Value: 200},
			}, Any: [][]metadatafilter.Condition{{{Field: "valid_to_order", Op: "is_null"}, {Field: "valid_to_order", Op: "gt", Value: 200}}}}
			for i := 0; i < size; i++ {
				key := fmt.Sprintf("p%06d", i)
				rows.nodes = append(rows.nodes, graphsnapshot.Node{ID: key, Type: "entity", Label: key, Properties: properties})
				for k := 1; k <= 5; k++ {
					rows.edges = append(rows.edges, graphsnapshot.Edge{ID: fmt.Sprintf("e%d", i*5+k), Type: "同门", From: key, To: fmt.Sprintf("p%06d", (i+k)%size), Properties: properties, RelationKind: "explicit"})
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				got, err := SelectPublished(b.Context(), rows, filter, "p000000", nil, 2, 12)
				if err != nil || len(got.Refs) != 12 || !got.Truncated {
					b.Fatal(got, err)
				}
			}
		})
	}
}

func BenchmarkStoryCachedDrafts(b *testing.B) {
	request := DraftRequest{Query: "顾青"}
	for i := 1; i <= 1000; i++ {
		text := fmt.Sprintf("顾青的徒弟是陆%c%c。", '山'+rune(i/32), '春'+rune(i%32))
		v := version(i, text)
		v.Links = []Evidence{{Link: Link{"顾青", "徒弟", string([]rune(text)[6:9])}, Quote: string([]rune(text)[:9]), End: 9}}
		v.Text = ""
		request.Sources = append(request.Sources, v)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := Draft(b.Context(), "n", request)
		if err != nil || len(got.Selected) != 12 || !got.Truncated {
			b.Fatal(err, len(got.Selected))
		}
	}
}
