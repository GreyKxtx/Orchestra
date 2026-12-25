package ckg

import (
	"context"
	"strings"
	"testing"
)

// The walk of what an edit may touch looks edges up by their target: with a
// thousand symbols on a level, a scan of the edges for it is what it must not be.
func TestImpactQuery_UsesTheEdgeIndexes(t *testing.T) {
	_, s, _ := newIndexedTree(t)
	rows, err := s.db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+impactCallersQuery, `["example.com/app.Alpha"]`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, notUsed int
		var detail string
		if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	all := strings.Join(plan, "\n")
	if !strings.Contains(all, "SEARCH e USING INDEX idx_edges_target_rel") || !strings.Contains(all, "SEARCH e USING INDEX idx_edges_target_id") {
		t.Errorf("not by the edges' indexes:\n%s", all)
	}
	for _, step := range plan {
		for _, table := range []string{"e", "n", "f", "t"} {
			if step == "SCAN "+table || strings.HasPrefix(step, "SCAN "+table+" ") {
				t.Errorf("a full scan: %s\n%s", step, all)
			}
		}
	}
}
