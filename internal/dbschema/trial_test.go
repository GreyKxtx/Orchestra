package dbschema

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestTrial reads every folder of the one ORCH_DBSCHEMA_TRIAL names as a
// project, and tells what is found in it: a person goes over the findings and
// says which are true. Nothing in the projects is run or changed. What came of
// it is in docs/superpowers/specs/2026-12-25-dbschema-trial.md.
func TestTrial(t *testing.T) {
	root := os.Getenv("ORCH_DBSCHEMA_TRIAL")
	if root == "" {
		t.Skip("ORCH_DBSCHEMA_TRIAL names no folder with projects")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	total := map[string][2]int{} // by kind: findings, projects
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		begun := time.Now()
		dbs, err := NewReader().Read(context.Background(), trialInput(t, filepath.Join(root, e.Name())))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("== %s: %d databases, %d ms", e.Name(), len(dbs), time.Since(begun).Milliseconds())
		for _, db := range dbs {
			reasons := map[string]int{}
			for _, h := range db.ByHand {
				reasons[h.Reason]++
			}
			partial, whole := map[string]int{}, 0
			for _, tab := range db.Tables {
				if !tab.Whole {
					partial[tab.Why]++
				}
			}
			for _, q := range db.Queries {
				if q.Whole {
					whole++
				}
			}
			t.Logf("   %s (%s %s %s): %d tables, whole %v %s, in part %v; %d migrations; %d queries, %d of them whole; by hand %v",
				db.ID, db.From, db.Tool, db.Dialect, len(db.Tables), db.Whole, db.Why, partial, len(db.Migrations), len(db.Queries), whole, reasons)
		}
		parts, found := Judge(dbs)
		for _, p := range parts {
			t.Logf("   part %+v", p)
		}
		kinds := map[string]bool{}
		for _, f := range found {
			n := total[f.Kind]
			n[0]++
			if !kinds[f.Kind] {
				kinds[f.Kind] = true
				n[1]++
			}
			total[f.Kind] = n
			at := ""
			for _, p := range f.At[:min(len(f.At), 3)] {
				at += fmt.Sprintf(" %s:%d", p.File, p.Line)
			}
			t.Logf("   %s %s table=%s column=%s index=%s other=%s n=%d at%s", f.Kind, f.DB, f.Table, f.Column, f.Index, f.Other, f.N, at)
		}
	}
	for _, k := range kindsOf {
		t.Logf("%-16s %d findings in %d projects", k.kind, total[k.kind][0], total[k.kind][1])
	}
}

// trialInput lists a folder the way the core does: without what a tool keeps
// for itself.
func trialInput(t *testing.T, root string) Input {
	in := Input{Read: func(path string) ([]byte, error) { return os.ReadFile(filepath.Join(root, filepath.FromSlash(path))) }}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if name := d.Name(); rel != "." && (strings.HasPrefix(name, ".") || slices.Contains([]string{"node_modules", "vendor", "testdata"}, name)) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			in.Files = append(in.Files, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return in
}
