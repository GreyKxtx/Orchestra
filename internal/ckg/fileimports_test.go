package ckg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func fileImports(t *testing.T, o *Orchestrator, files ...StagedFile) []ImportLink {
	t.Helper()
	links, err := o.FileImports(context.Background(), files)
	if err != nil {
		t.Fatal(err)
	}
	return links
}

func staged(path, text string) StagedFile { return StagedFile{Path: path, Content: []byte(text)} }

// wantLinks compares links by "file:line raw state target".
func wantLinks(t *testing.T, got []ImportLink, want ...string) {
	t.Helper()
	var have []string
	for _, l := range got {
		have = append(have, strings.TrimSpace(fmt.Sprintf("%s:%d %s %s %s", l.File, l.Line, l.Raw, l.State, l.Target)))
	}
	if !slices.Equal(have, want) {
		t.Errorf("got\n  %s\nwant\n  %s", strings.Join(have, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestFileImports_NewPackageHasItsFolder(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod":       "module ex.com/m\n",
		"a/a.go":       "package a\n",
		"tools/go.mod": "module ex.com/m/tools\n",
		"tools/t.go":   "package tools\n",
	})
	got := fileImports(t, orch,
		staged("p/p.go", `package p

import (
	"fmt"
	"ex.com/m"
	"ex.com/m/a"
	"ex.com/m/fresh"
	"ex.com/m/nowhere/deep"
	"ex.com/m/tools/gone"
	"ex.com/many"
)
`),
		staged("./fresh/f.go", "package fresh\n\nimport \"ex.com/m/p\"\n"))
	wantLinks(t, got,
		"p/p.go:4 fmt external",
		"p/p.go:5 ex.com/m unresolved .",
		"p/p.go:6 ex.com/m/a linked a",
		"p/p.go:7 ex.com/m/fresh linked fresh",
		"p/p.go:8 ex.com/m/nowhere/deep unresolved nowhere/deep",
		"p/p.go:9 ex.com/m/tools/gone unresolved tools/gone",
		"p/p.go:10 ex.com/many external",
		"fresh/f.go:3 ex.com/m/p linked p")
}

// The module itself may be new too: its go.mod is among the texts.
func TestFileImports_NewModule(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{"readme.go": "package x\n"})
	got := fileImports(t, orch,
		staged("svc/go.mod", "module ex.com/svc\n"),
		staged("svc/cmd/main.go", "package main\n\nimport \"ex.com/svc/api\"\n"))
	wantLinks(t, got, "svc/go.mod:0  unsupported", "svc/cmd/main.go:3 ex.com/svc/api unresolved svc/api")
}

func TestFileImports_TypeScriptRelativeAndAlias(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"web/tsconfig.json":        `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}} // ours`,
		"web/src/b.ts":             "export const b = 1\n",
		"packages/ui/package.json": `{"name": "@ex/ui"}`,
		"packages/ui/index.ts":     "export const ui = 1\n",
	})
	got := fileImports(t, orch,
		staged("web/src/a.tsx", `import { b } from "./b"
import { c } from "@/c"
import { d } from "../lib/gone"
import { e } from "@/gone/e"
import React from "react"
import "./style.css"
import { z } from "../../../outside"
import { x } from "@ex/ui/gone"
`),
		staged("web/src/c.ts", "export type { T } from './a'\n"))
	wantLinks(t, got,
		"web/src/a.tsx:1 ./b linked web/src/b.ts",
		"web/src/a.tsx:2 @/c linked web/src/c.ts",
		"web/src/a.tsx:3 ../lib/gone unresolved web/lib/gone",
		"web/src/a.tsx:4 @/gone/e unresolved web/src/gone/e",
		"web/src/a.tsx:5 react external",
		"web/src/a.tsx:7 ../../../outside unresolved",
		"web/src/a.tsx:8 @ex/ui/gone unresolved packages/ui/gone",
		"web/src/c.ts:1 ./a linked web/src/a.tsx")
	if n := len(got); n > 0 && !got[n-1].TypeOnly {
		t.Errorf("%+v is an import of types", got[n-1])
	}
}

func TestFileImports_Python(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"app/__init__.py": "",
		"app/db.py":       "",
	})
	got := fileImports(t, orch, staged("app/web/view.py", `import os
import app.db
import app.gone.deep
from ..db import q
from ..fresh import w
from .... import far
`))
	wantLinks(t, got,
		"app/web/view.py:1 os external",
		"app/web/view.py:2 app.db linked app/db.py",
		"app/web/view.py:3 app.gone.deep unresolved app/gone/deep",
		"app/web/view.py:4 ..db linked app/db.py",
		"app/web/view.py:5 ..fresh unresolved app/fresh",
		"app/web/view.py:6 .... unresolved")
}

// The text counts, not what the disk or the graph has of the same file.
func TestFileImports_TheTextStandsForTheFile(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a/a.go": "package a\n",
		"p/p.go": "package p\n\nimport \"ex.com/m/a\"\n",
	})
	if got := fileImports(t, orch, staged("p/p.go", "package p\n")); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func graphDump(t *testing.T, s *Store) string {
	t.Helper()
	var out strings.Builder
	for _, table := range []string{"sqlite_master", "files", "nodes", "edges", "imports", "file_imports"} {
		rows, err := s.db.Query("SELECT * FROM " + table + " ORDER BY 1, 2, 3")
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			row := make([]any, len(cols))
			for i := range row {
				row[i] = new(any)
			}
			if err := rows.Scan(row...); err != nil {
				t.Fatal(err)
			}
			for _, v := range row {
				fmt.Fprint(&out, *v.(*any), "|")
			}
			fmt.Fprintln(&out)
		}
		_ = rows.Close()
	}
	return out.String()
}

func TestFileImports_LeavesTheGraphAlone(t *testing.T) {
	root, store, orch := twoFilePackage(t)
	before, stats := graphDump(t, store), store.LastRefresh()
	fileImports(t, orch, staged("p/one.go", "package p\n\nimport \"ex.com/m/new\"\n"), staged("new/n.go", "package n\n"))
	if _, err := orch.UnitImports(context.Background(), "p"); err != nil {
		t.Fatal(err)
	}
	if after := graphDump(t, store); after != before {
		t.Errorf("before\n%s\nafter\n%s", before, after)
	}
	if store.LastRefresh() != stats {
		t.Error("a refresh ran")
	}
	if _, err := os.Stat(filepath.Join(root, "new")); !os.IsNotExist(err) {
		t.Errorf("the disk was written: %v", err)
	}
}

func TestFileImports_GivesUpInTimeWhileTheGraphIsBuilt(t *testing.T) {
	_, store, orch := twoFilePackage(t)
	file := staged("p/one.go", "package p\n\nimport \"ex.com/m/a\"\n")
	fileImports(t, orch, file) // what the packages start once is started
	conn := func() func() {
		c, err := store.db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return func() { _ = c.Close() }
	}
	for name, hold := range map[string]func() func(){
		"the lock":       func() func() { store.LockIndex(); return store.UnlockIndex },
		"the connection": conn,
	} {
		t.Run(name, func(t *testing.T) {
			release := hold()
			before := runtime.NumGoroutine()
			for what, ask := range map[string]func(context.Context) error{
				"FileImports": func(ctx context.Context) error {
					_, err := orch.FileImports(ctx, []StagedFile{file})
					return err
				},
				"UnitImports": func(ctx context.Context) error { _, err := orch.UnitImports(ctx, "p"); return err },
			} {
				ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
				begin := time.Now()
				err := ask(ctx)
				cancel()
				if !errors.Is(err, ErrImportsUnavailable) || !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("%s: err = %v", what, err)
				}
				if took := time.Since(begin); took > 5*time.Second {
					t.Errorf("%s: took %s", what, took)
				}
			}
			// Before the release: one that waits for it would be there still.
			for i := 0; runtime.NumGoroutine() > before && i < 200; i++ {
				time.Sleep(10 * time.Millisecond)
			}
			if after := runtime.NumGoroutine(); after > before {
				t.Errorf("goroutines: %d, then %d", before, after)
			}
			release()
			wantLinks(t, fileImports(t, orch, file), "p/one.go:3 ex.com/m/a linked a")
		})
	}
}

// A graph nothing was read into yet knows no package, so it may not say that
// one is somebody else's.
func TestFileImports_AGraphNeverBuiltDoesNotAnswer(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	orch := NewOrchestrator(store, t.TempDir())
	file := staged("a.go", "package a\n\nimport \"ex.com/m/b\"\n")
	if _, err := orch.FileImports(context.Background(), []StagedFile{file}); !errors.Is(err, ErrImportsUnavailable) {
		t.Errorf("err = %v", err)
	}
	// An empty project is not one that was not read.
	update(t, orch)
	wantLinks(t, fileImports(t, orch, file), "a.go:3 ex.com/m/b external")

	octx, release := overlayOf(t, orch, file)
	defer release()
	if _, err := orch.FileImports(octx, []StagedFile{file}); !errors.Is(err, ErrImportsUnavailable) {
		t.Errorf("under an overlay: %v", err)
	}
	release()
	_ = store.Close()
	if _, err := orch.UnitImports(context.Background(), "."); !errors.Is(err, ErrImportsUnavailable) {
		t.Errorf("a closed store: %v", err)
	}
}

func TestFileImports_UnknownLanguageSaysSo(t *testing.T) {
	_, _, orch := twoFilePackage(t)
	got := fileImports(t, orch,
		staged("Main.java", "import java.util.List;\nclass Main {}\n"),
		staged("notes.xyz", "import everything"),
		staged("none.go", "package none\n"),
		staged("empty.ts", ""))
	wantLinks(t, got, "Main.java:0  unsupported", "notes.xyz:0  unsupported")
	if len(got) == 2 && (got[0].Language != "java" || got[1].Language != "unknown") {
		t.Errorf("%+v", got)
	}
}

// A text that could not be parsed is not one without imports.
func TestFileImports_ParseErrorIsUnknown(t *testing.T) {
	_, _, orch := twoFilePackage(t)
	link, ok := unread("p/p.go", errors.New("too deep"))
	if !ok {
		t.Fatal("nothing was said")
	}
	wantLinks(t, []ImportLink{link}, "p/p.go:0  unknown")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := orch.FileImports(ctx, []StagedFile{staged("p/p.go", "package p\n")}); !errors.Is(err, ErrImportsUnavailable) || got != nil {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestUnitImports_AreThoseOfTheFolder(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod":       "module ex.com/m\n",
		"root.go":      "package m\n\nimport \"ex.com/m/p\"\n",
		"a/a.go":       "package a\n",
		"p/one.go":     "package p\n\nimport \"ex.com/m/a\"\n",
		"p/two.go":     "package p\n\nimport \"ex.com/m/gone\"\n",
		"p/sub/s.go":   "package sub\n\nimport \"fmt\"\n",
		"p-other/o.go": "package o\n\nimport \"os\"\n",
		"p_/o.go":      "package o\n\nimport \"io\"\n",
	})
	for folder, want := range map[string][]string{
		"p":     {"p/one.go:3 ex.com/m/a linked a", "p/two.go:3 ex.com/m/gone unresolved gone"},
		"./p/":  {"p/one.go:3 ex.com/m/a linked a", "p/two.go:3 ex.com/m/gone unresolved gone"},
		".":     {"root.go:3 ex.com/m/p linked p"},
		"":      {"root.go:3 ex.com/m/p linked p"},
		"a":     nil,
		"no/pe": nil,
	} {
		got, err := orch.UnitImports(context.Background(), folder)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(folder, func(t *testing.T) { wantLinks(t, got, want...) })
	}
}

// Reports what one file costs on a graph that is up to date, of this
// repository; on request, as TestRefreshTimingOnThisRepository.
func TestFileImportsTimingOnThisRepository(t *testing.T) {
	if os.Getenv("ORCH_CKG_TIMING") == "" {
		t.Skip("set ORCH_CKG_TIMING=1 to index the repository and report timings")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	orch := NewOrchestratorWithIgnores(store, root, []string{"node_modules"})
	update(t, orch)
	t.Logf("%d files", store.LastRefresh().Seen)
	for _, rel := range []string{"internal/ckg/orchestrator.go", "internal/core/core.go", "ui/vscode/src/extension.ts"} {
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		var took, unit []time.Duration
		for range 21 {
			begin := time.Now()
			fileImports(t, orch, StagedFile{Path: rel, Content: text})
			took = append(took, time.Since(begin))
			begin = time.Now()
			if _, err := orch.UnitImports(context.Background(), parentDir(rel)); err != nil {
				t.Fatal(err)
			}
			unit = append(unit, time.Since(begin))
		}
		slices.Sort(took)
		slices.Sort(unit)
		t.Logf("%s (%d KB): FileImports median %s, worst %s; UnitImports median %s, worst %s", rel, len(text)>>10, took[10], took[20], unit[10], unit[20])
	}
}
