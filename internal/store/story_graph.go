package store

import (
	"context"
	"encoding/json"

	"github.com/Wrath-y/local-rag/internal/graphsnapshot"
)

// Keep the caller's snapshot read transaction for both phases. Stream metadata
// instead of materializing chapter text, evidence or the entire edge table.
func (v *graphRetrievalReadView) StoryNodes(ctx context.Context, visit func(graphsnapshot.Node)) error {
	rows, err := v.tx.QueryContext(ctx, `SELECT node_id,node_type,label,properties_json FROM graph_nodes
  WHERE namespace=? AND version=? AND node_type NOT IN ('chapter','fact') ORDER BY node_id`, v.namespace, v.version)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n graphsnapshot.Node
		var raw []byte
		if err = rows.Scan(&n.ID, &n.Type, &n.Label, &raw); err != nil {
			return err
		}
		n.Properties = raw
		visit(n)
	}
	return rows.Err()
}

const storyEdgesQuery = `
 WITH frontier(id) AS (SELECT value FROM json_each(?)),
 picked(edge_id) AS (
  SELECT edge_id FROM graph_edges INDEXED BY graph_edges_query_outgoing_idx
   WHERE namespace=? AND version=? AND from_node_id IN (SELECT id FROM frontier) AND relation_kind='explicit'
  UNION
  SELECT edge_id FROM graph_edges INDEXED BY graph_edges_query_incoming_idx
   WHERE namespace=? AND version=? AND to_node_id IN (SELECT id FROM frontier) AND relation_kind='explicit'
 )
 SELECT e.edge_id,e.from_node_id,e.to_node_id,e.edge_type,e.properties_json
 FROM picked JOIN graph_edges AS e ON e.namespace=? AND e.version=? AND e.edge_id=picked.edge_id
 ORDER BY e.edge_id`

func (v *graphRetrievalReadView) StoryEdges(ctx context.Context, ids []string, visit func(graphsnapshot.Edge) bool) error {
	if len(ids) == 0 {
		return nil
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	// Both arms use the existing endpoint indexes. UNION deduplicates edges
	// with two selected endpoints before reading their properties.
	rows, err := v.tx.QueryContext(ctx, storyEdgesQuery, string(data), v.namespace, v.version, v.namespace, v.version, v.namespace, v.version)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		e := graphsnapshot.Edge{RelationKind: "explicit"}
		var raw []byte
		if err := rows.Scan(&e.ID, &e.From, &e.To, &e.Type, &raw); err != nil {
			return err
		}
		e.Properties = raw
		if !visit(e) {
			break
		}
	}
	return rows.Err()
}
