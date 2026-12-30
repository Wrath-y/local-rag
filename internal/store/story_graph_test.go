package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/Wrath-y/local-rag/internal/graphsnapshot"
	"github.com/Wrath-y/local-rag/internal/metadatafilter"
	"github.com/Wrath-y/local-rag/internal/storygraph"
)

func TestStoryProjectionUsesBothScopedIndexesAndDeduplicates(t *testing.T) {
	s, err := New(t.TempDir()+"/rag.db", 4)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seedGraphSnapshot(t, s, "current", "v1", "current")
	seedGraphSnapshot(t, s, "current", "v2", "future")
	seedGraphSnapshot(t, s, "different", "v1", "foreign")
	if _, err = s.DB().Exec(`INSERT INTO graph_edges(namespace,version,edge_id,from_node_id,to_node_id,edge_type,relation_kind,confidence,properties_json,provenance_json)
	SELECT namespace,version,'foreign-edge',from_node_id,to_node_id,edge_type,relation_kind,confidence,properties_json,provenance_json
	FROM graph_edges WHERE namespace<>'current' OR version<>'v1'`); err != nil {
		t.Fatal(err)
	}
	for _, idx := range []string{"graph_edges_query_outgoing_idx", "graph_edges_query_incoming_idx", "edge_id=?"} {
		assertQueryPlanUses(t, s, storyEdgesQuery, idx, `["node-a"]`, "current", "v1", "current", "v1", "current", "v1")
	}
	tx, err := s.DB().BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	view := &graphRetrievalReadView{graphReadView: &graphReadView{tx: tx, namespace: "current", version: "v1"}}
	n := 0
	if err = view.StoryNodes(t.Context(), func(node graphsnapshot.Node) {
		n++
		if !strings.HasPrefix(node.Label, "current") {
			t.Fatal("foreign node", node)
		}
	}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	for _, tc := range []struct {
		ids   []string
		count int
	}{{nil, 0}, {[]string{"unknown"}, 0}, {[]string{"node-z"}, 1}, {[]string{"node-a"}, 1}, {[]string{"node-a", "node-z", "node-a"}, 1}} {
		count := 0
		err = view.StoryEdges(t.Context(), tc.ids, func(e graphsnapshot.Edge) bool {
			count++
			if e.ID != "edge-shared" || e.From != "node-a" || e.To != "node-z" || string(e.Properties) != "{}" {
				t.Fatal("wrong edge", e)
			}
			return true
		})
		if err != nil || count != tc.count {
			t.Fatal(tc, count, err)
		}
	}
}

// Includes a real SQLite read and the complete selection, with a synthetic
// snapshot generated before timing. Excludes provider and index build time.
func BenchmarkStorySQLite(b *testing.B) {
	s, err := New(b.TempDir()+"/graph.db", 4)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	tx, err := s.DB().BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	const stamp = "2026-08-10T00:00:00Z"
	if _, err = tx.Exec(`INSERT INTO graph_namespaces(namespace,created_at) VALUES('n',?)`, stamp); err != nil {
		b.Fatal(err)
	}
	if _, err = tx.Exec(`INSERT INTO graph_snapshots(namespace,version,schema_version,content_hash,node_count,edge_count,task_id,status,query_ready,created_at,updated_at)
 VALUES('n','v1','1.0',?,10000,50000,'task','building',0,?,?)`, strings.Repeat("a", 64), stamp, stamp); err != nil {
		b.Fatal(err)
	}
	const fields = `{"novel_id":"book","branch_id":"b","order_revision":1,"confirmation":"confirmed","valid_from_order":1,"valid_to_order":null}`
	node, err := tx.Prepare(`INSERT INTO graph_nodes(namespace,version,node_id,node_type,label,text,properties_json,provenance_json) VALUES('n','v1',?,'entity',?,? ,?,'{}')`)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 10000; i++ {
		name := fmt.Sprintf("p%06d", i)
		if _, err = node.Exec(name, name, name, fields); err != nil {
			b.Fatal(err)
		}
	}
	node.Close()
	edge, err := tx.Prepare(`INSERT INTO graph_edges(namespace,version,edge_id,from_node_id,to_node_id,edge_type,relation_kind,confidence,properties_json,provenance_json) VALUES('n','v1',?,?,?,'同门','explicit','1',?,'{}')`)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 10000; i++ {
		for k := 1; k <= 5; k++ {
			if _, err = edge.Exec(fmt.Sprintf("e%d", i*5+k), fmt.Sprintf("p%06d", i), fmt.Sprintf("p%06d", (i+k)%10000), fields); err != nil {
				b.Fatal(err)
			}
		}
	}
	edge.Close()
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	filter := metadatafilter.Filter{All: []metadatafilter.Condition{{Field: "novel_id", Op: "eq", Value: "book"}, {Field: "branch_id", Op: "eq", Value: "b"}, {Field: "order_revision", Op: "eq", Value: 1}, {Field: "confirmation", Op: "eq", Value: "confirmed"}, {Field: "valid_from_order", Op: "lte", Value: 200}}, Any: [][]metadatafilter.Condition{{{Field: "valid_to_order", Op: "is_null"}, {Field: "valid_to_order", Op: "gt", Value: 200}}}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		read, err := s.DB().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			b.Fatal(err)
		}
		view := &graphRetrievalReadView{graphReadView: &graphReadView{tx: read, namespace: "n", version: "v1"}}
		result, err := storygraph.SelectPublished(ctx, view, filter, "p000000", nil, 2, 12)
		read.Rollback()
		if err != nil || len(result.Refs) != 12 || !result.Truncated {
			b.Fatal(err, result)
		}
	}
}
