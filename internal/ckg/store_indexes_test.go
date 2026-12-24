package ckg

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

type indexShape struct {
	table, name     string
	unique, partial bool
	columns         []string
}

func indexShapes(t *testing.T, s *Store) []indexShape {
	t.Helper()
	rows, err := s.db.Query(`SELECT m.name, l.name, l."unique", l.partial, i.name
		FROM sqlite_master m
		JOIN pragma_index_list(m.name) l
		JOIN pragma_index_info(l.name) i
		WHERE m.type = 'table' ORDER BY m.name, l.name, i.seqno`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []indexShape
	for rows.Next() {
		var x indexShape
		var column string
		if err := rows.Scan(&x.table, &x.name, &x.unique, &x.partial, &column); err != nil {
			t.Fatal(err)
		}
		if n := len(out); n > 0 && out[n-1].name == x.name {
			out[n-1].columns = append(out[n-1].columns, column)
			continue
		}
		x.columns = []string{column}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// An index whose columns another index of the table begins with answers
// nothing the other one does not; it costs space and a write per row.
func TestSchema_NoIndexRepeatsAnother(t *testing.T) {
	shapes := indexShapes(t, newTestStore(t))
	if len(shapes) == 0 {
		t.Fatal("no indexes read: this tests nothing")
	}
	for _, a := range shapes {
		if a.unique || a.partial {
			continue
		}
		for _, b := range shapes {
			if a.table != b.table || a.name == b.name || b.partial {
				continue
			}
			if strings.HasPrefix(strings.Join(b.columns, ",")+",", strings.Join(a.columns, ",")+",") {
				t.Errorf("%s: %s(%s) repeats %s(%s)", a.table, a.name, strings.Join(a.columns, ","), b.name, strings.Join(b.columns, ","))
			}
		}
	}
}

func TestOpen_DropsTheRepeatedIndexesOfAnOlderDatabase(t *testing.T) {
	root := t.TempDir()
	writeAppModule(t, root)
	writeGoFile(t, root, "a.go", "package app\n\nfunc Alpha() { Beta() }\n\nfunc Beta() {}\n")
	dbPath := filepath.Join(t.TempDir(), "ckg.db")
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := NewOrchestrator(store, root).UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	count := func(s *Store) (nodes, edges int) {
		t.Helper()
		if err := s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM nodes), (SELECT COUNT(*) FROM edges)`).Scan(&nodes, &edges); err != nil {
			t.Fatal(err)
		}
		return nodes, edges
	}
	nodes, edges := count(store)
	// What earlier builds made at the same schema version.
	old := map[string]string{
		"idx_files_path":              "files(path)",
		"idx_nodes_fqn":               "nodes(fqn)",
		"idx_edges_source_id":         "edges(source_id)",
		"idx_edges_target_fqn":        "edges(target_fqn)",
		"idx_spans_trace_id":          "spans(trace_id)",
		"idx_memory_embeddings_model": "memory_embeddings(model)",
	}
	for name, on := range old {
		if _, err := store.db.Exec("CREATE INDEX IF NOT EXISTS " + name + " ON " + on); err != nil {
			t.Fatal(err)
		}
	}
	_ = store.Close()

	store, err = NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, x := range indexShapes(t, store) {
		if _, repeated := old[x.name]; repeated {
			t.Errorf("%s is still there", x.name)
		}
	}
	if n, e := count(store); n != nodes || e != edges || n == 0 {
		t.Errorf("the graph after reopening: %d nodes, %d edges; want %d, %d", n, e, nodes, edges)
	}
}
