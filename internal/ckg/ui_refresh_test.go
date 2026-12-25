package ckg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// writeProject writes files, by slash-separated path, under root.
func writeProject(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func shapeOfGraph(g *GraphData) []string {
	var out []string
	for _, n := range g.Nodes {
		out = append(out, "node "+n.ID)
	}
	for _, l := range g.Links {
		out = append(out, fmt.Sprintf("link %s %s %s", l.Source, l.Relation, l.Target))
	}
	slices.Sort(out)
	return out
}

// A pass writes a file at a time and links the calls once all are written:
// a read that does not wait for it sees half a graph.
func TestGraphData_DuringARefresh(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	const files = 20
	project := func(round int) map[string]string {
		out := map[string]string{"go.mod": "module x\n"}
		for i := range files {
			out[fmt.Sprintf("p%02d/f.go", i)] = fmt.Sprintf(
				"package p%02d\n\n// round %d\ntype T struct{}\n\nfunc (T) Step%02d() {}\n\nfunc Run(v T) { v.Step%02d() }\n",
				i, round, i, (i+1)%files)
		}
		return out
	}
	writeProject(t, root, project(0))
	store := newTestStore(t)
	o := NewOrchestrator(store, root)
	if err := o.UpdateGraph(ctx); err != nil {
		t.Fatal(err)
	}
	read := func() []string {
		g, err := BuildGraphData(ctx, store)
		if err != nil {
			t.Error(err)
			return nil
		}
		return shapeOfGraph(g)
	}
	whole := read()

	t.Run("a read waits for the writer", func(t *testing.T) {
		store.LockIndex()
		answered := make(chan []string, 1)
		go func() { answered <- read() }()
		select {
		case <-answered:
			t.Error("the graph was read while it was being written")
			store.UnlockIndex()
		case <-time.After(200 * time.Millisecond):
			store.UnlockIndex()
			if got := <-answered; !slices.Equal(got, whole) {
				t.Errorf("after the writer: %d lines of %d", len(got), len(whole))
			}
		}
	})

	t.Run("beside passes", func(t *testing.T) {
		done := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer close(done)
			for round := 1; round <= 8; round++ {
				writeProject(t, root, project(round*1000)) // a new size: every file is parsed
				if err := o.UpdateGraph(ctx); err != nil {
					t.Error(err)
					return
				}
			}
		}()
		defer wg.Wait()
		for reads := 0; ; reads++ {
			select {
			case <-done:
				t.Logf("%d reads", reads)
				return
			default:
			}
			if got := read(); !slices.Equal(got, whole) {
				t.Errorf("read %d was of half a graph: %d lines of %d", reads, len(got), len(whole))
				return
			}
		}
	})
}
