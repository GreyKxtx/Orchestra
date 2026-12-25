package ckg

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

//go:embed testdata/schema5.sql
var schema5 string

// What was recorded cannot be made again: the traces of a store of schema 5
// stay, tied to the symbols they were tied to once these are in the graph.
func TestMigrate_TheTracesOfSchema5Stay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ckg.db")
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema5 + `
		INSERT INTO files (id, path, hash, language, updated_at) VALUES (1, 'os/a_unix.go', 'h', 'go', 0), (2, 'os/b_win.go', 'h', 'go', 0);
		INSERT INTO nodes (id, file_id, fqn, short_name, kind, line_start, line_end) VALUES
			(10, 1, 'ex.com/m/os.unix', 'unix', 'func', 9, 9), (11, 2, 'ex.com/m/os.Open', 'Open', 'func', 7, 11), (12, 2, 'ex.com/m/os.gone', 'gone', 'func', 30, 31);
		INSERT INTO edges (source_id, target_id, target_fqn, relation) VALUES (11, 10, 'ex.com/m/os.unix', 'calls');
		INSERT INTO node_embeddings (node_id, model, dim, vector) VALUES (11, 'm', 1, x'00000000');
		INSERT INTO imports (file_id, line, raw) VALUES (1, 3, 'ex.com/m/dep');
		INSERT INTO traces VALUES ('t1', 'api', '2026-01-02T03:04:05Z', 40), ('t2', NULL, NULL, 1);
		INSERT INTO spans (span_id, trace_id, parent_span_id, name, code_file, code_lineno, ckg_node_id, resolve_status, duration_ms, attributes) VALUES
			('s1', 't1', NULL, 'open', 'os/b_win.go', 8, 11, 'resolved', 40, '{"k":1}'),
			('s2', 't1', 's1', 'unix', 'os/a_unix.go', 9, 10, 'resolved', 3, NULL),
			('s3', 't1', 's1', 'gone', 'os/b_win.go', 30, 12, 'resolved', 2, NULL),
			('s4', 't2', NULL, 'elsewhere', NULL, NULL, NULL, 'no_code_attrs', 1, NULL),
			('s5', 't2', NULL, 'no longer there', 'os/old.go', 3, NULL, 'resolved', 1, NULL);`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	stores := make([]*Store, 3) // programs that start at once
	var wg sync.WaitGroup
	for i := range stores {
		wg.Go(func() {
			s, err := NewStore(path)
			if err != nil {
				t.Errorf("program %d: %v", i, err)
			}
			stores[i] = s
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	for _, s := range stores {
		defer s.Close()
	}
	store := stores[0]
	spans := func() []string {
		t.Helper()
		rows, err := store.db.Query(`SELECT s.trace_id, s.span_id, COALESCE(s.parent_span_id, ''), s.name, s.duration_ms, COALESCE(s.attributes, ''), COALESCE(n.fqn || ' in ' || f.path, '-')
			FROM spans s JOIN traces t ON t.id = s.trace_id LEFT JOIN nodes n ON n.id = s.ckg_node_id LEFT JOIN files f ON f.id = n.file_id ORDER BY s.span_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var trace, id, parent, name, attributes, node string
			var ms int
			if err := rows.Scan(&trace, &id, &parent, &name, &ms, &attributes, &node); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprint(trace, " ", id, " ", parent, " ", name, " ", ms, " ", attributes, " ", node))
		}
		return out
	}
	want := []string{
		`t1 s1  open 40 {"k":1} -`, "t1 s2 s1 unix 3  -", "t1 s3 s1 gone 2  -", "t2 s4  elsewhere 1  -", "t2 s5  no longer there 1  -",
	}
	if got := spans(); !slices.Equal(got, want) {
		t.Fatalf("before the index\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if st, err := store.IndexStats(context.Background(), ""); err != nil || st.Files+st.Nodes+st.Edges != 0 {
		t.Fatalf("the graph is to be made again: %+v, %v", st, err)
	}

	root := t.TempDir()
	writeTree(t, root, perBuild)
	orch := NewOrchestrator(store, root)
	update(t, orch)
	want[0] = `t1 s1  open 40 {"k":1} ex.com/m/os.Open in os/b_win.go`
	want[1] = "t1 s2 s1 unix 3  ex.com/m/os.unix in os/a_unix.go"
	if got := spans(); !slices.Equal(got, want) {
		t.Errorf("after the index\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// A file saved again gets new rows, and its spans go over to them.
	writeTree(t, root, map[string]string{"os/b_win.go": "package os\n\n// lower\n" + strings.TrimPrefix(perBuild["os/b_win.go"], "package os\n")})
	update(t, orch)
	if got := spans(); !slices.Equal(got, want) {
		t.Errorf("after an edit\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
