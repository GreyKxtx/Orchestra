package ckg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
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

// wantLinks compares links by "file:line raw state target by settings".
func wantLinks(t *testing.T, got []ImportLink, want ...string) {
	t.Helper()
	var have []string
	for _, l := range got {
		line := strings.TrimSpace(fmt.Sprintf("%s:%d %s %s %s", l.File, l.Line, l.Raw, l.State, l.Target))
		if l.Settings != "" {
			line += " by " + l.Settings
		}
		have = append(have, line)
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
		"web/src/a.tsx:7 ../../../outside external",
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
		"app/web/view.py:6 .... external")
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

// What a broken text imports may be more than what was found in it.
func TestFileImports_BrokenTextIsUnknown(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod":          "module ex.com/m\n",
		"secret/s.go":     "package secret\n",
		"web/secret/k.ts": "export const k = 1\n",
	})
	for _, c := range []struct {
		path, text string
		want       []string
	}{
		{"p/p.go", "package p\n\nfunc F() {\n\nimport \"ex.com/m/secret\"\n", []string{"p/p.go:0  unknown"}},
		{"p/p.go", "package p\n\nimport \"ex.com/m/secret\"\n\nfunc F() {\n", []string{"p/p.go:3 ex.com/m/secret linked secret", "p/p.go:0  unknown"}},
		{"web/n.ts", "import { a from \"./secret/k\"\nconst x = 1\n", []string{"web/n.ts:1 import { a from \"./secret/k\" unknown", "web/n.ts:0  unknown"}},
		{"web/n.tsx", "import { a } from \"./secret/k\"\nconst x = (\n", []string{"web/n.tsx:1 ./secret/k linked web/secret/k.ts", "web/n.tsx:0  unknown"}},
		{"p/p.go", "p\x00a\x00c\x00k\x00", []string{"p/p.go:0  unknown"}},
		{"py/n.py", "def f(:\nfrom py.x import (a, b\n", []string{"py/n.py:0  unknown"}},
	} {
		t.Run(c.path, func(t *testing.T) { wantLinks(t, fileImports(t, orch, staged(c.path, c.text)), c.want...) })
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := orch.FileImports(ctx, []StagedFile{staged("p/p.go", "package p\n")}); !errors.Is(err, ErrImportsUnavailable) || got != nil {
		t.Errorf("%+v, %v", got, err)
	}
}

// Modules, folders and packages of the project that hold no file the import
// could lead to yet.
func TestFileImports_OwnThingsAreNotExternal(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.mod":                        "module ex.com/m\n",
		"a/a.go":                        "package a\n",
		"lib2/go.mod":                   "module ex.com/lib2\n",
		"plain/go.mod":                  "module plain\n",
		"node_modules/x/go.mod":         "module ex.com/ignored\n",
		"web/tsconfig.json":             `{"compilerOptions": {"baseUrl": "./src"}}`,
		"web/package.json":              `{"name": "web", "dependencies": {"react": "1", "config": "1"}}`,
		"web/src/features/pay/index.ts": "export const p = 1\n",
		"web/src/config/x.ts":           "export const p = 1\n",
		"ns/pay/x.py":                   "",
	})
	got := fileImports(t, orch,
		staged("svc/go.mod", "module ex.com/svc\n"),
		staged("p/p.go", `package p

import (
	"net/http"
	"ex.com/lib2/new"
	"ex.com/svc/api"
	"plain/x"
	"ex.com/ignored/x"
	"github.com/other/thing"
)
`),
		staged("web/src/app/n.ts", `import { a } from "features/pay/fresh"
import { b } from "features/pay"
import React from "react"
import c from "config/x/y"
import fs from "node:fs"
import d from "brandnew/x"
`),
		staged("ns/n.py", `import ns.pay.fresh
from . import fresh
from .x import q
from ns.pay import more
import ns.other
import json
`))
	wantLinks(t, got,
		"svc/go.mod:0  unsupported",
		"p/p.go:4 net/http external",
		"p/p.go:5 ex.com/lib2/new unresolved lib2/new",
		"p/p.go:6 ex.com/svc/api unresolved svc/api",
		"p/p.go:7 plain/x unresolved plain/x",
		"p/p.go:8 ex.com/ignored/x external",
		"p/p.go:9 github.com/other/thing external",
		"web/src/app/n.ts:1 features/pay/fresh unresolved web/src/features/pay/fresh",
		"web/src/app/n.ts:2 features/pay linked web/src/features/pay/index.ts",
		"web/src/app/n.ts:3 react external",
		"web/src/app/n.ts:4 config/x/y external",
		"web/src/app/n.ts:5 node:fs external",
		"web/src/app/n.ts:6 brandnew/x undecided web/src/brandnew/x",
		"ns/n.py:1 ns.pay.fresh unresolved ns/pay/fresh",
		"ns/n.py:2 . unresolved ns/fresh",
		"ns/n.py:3 .x unresolved ns/x",
		"ns/n.py:4 ns.pay unresolved ns/pay/more",
		"ns/n.py:5 ns.other undecided ns/other",
		"ns/n.py:6 json external")
}

// What go.mod requires is fetched, unless a folder stands in its place.
func TestFileImports_RequiredModules(t *testing.T) {
	const require = "module ex.com/m\n\nrequire (\n\tex.com/lib v1.2.3 // indirect\n)\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"fetched":   {map[string]string{"go.mod": require}, "p.go:3 ex.com/lib/x external"},
		"replaced":  {map[string]string{"go.mod": require + "\nreplace ex.com/lib => ./lib\n"}, "p.go:3 ex.com/lib/x unresolved lib/x"},
		"renamed":   {map[string]string{"go.mod": strings.ReplaceAll(require, "ex.com/lib ", "ex.com/fork ") + "\nreplace ex.com/fork v1.2.3 => ./lib\n"}, "p.go:3 ex.com/lib/x unresolved lib/x"},
		"workspace": {map[string]string{"go.mod": require, "go.work": "use (\n\t.\n\t./lib\n)\n"}, "p.go:3 ex.com/lib/x unresolved lib/x"},
	} {
		c.files["a/a.go"], c.files["lib/go.mod"] = "package a\n", "module ex.com/lib\n"
		_, _, orch := indexTree(t, c.files)
		t.Run(name, func(t *testing.T) {
			wantLinks(t, fileImports(t, orch, staged("p.go", "package m\n\nimport \"ex.com/lib/x\"\n")), c.want)
		})
	}
}

func TestFileImports_RefusesAPathOutside(t *testing.T) {
	root, _, orch := indexTree(t, map[string]string{"a.ts": "export const a = 1\n"})
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"go.mod": "module ex.com/outside\n"})
	paths := []string{"../other/x.go", "/x/y.ts", "a/../../x.go", ""}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err == nil {
		paths = append(paths, "link/x.go")
	}
	for _, p := range paths {
		got, err := orch.FileImports(context.Background(), []StagedFile{staged("ok.ts", "import './a'\n"), staged(p, "import r from 'react'\n")})
		if err == nil || errors.Is(err, ErrImportsUnavailable) || got != nil {
			t.Errorf("%q: %+v, %v", p, got, err)
		}
	}
	orch.scanner.modules.mu.Lock()
	for dir := range orch.scanner.modules.own {
		if dir != "" {
			t.Errorf("go.mod was looked for in %q", dir)
		}
	}
	orch.scanner.modules.mu.Unlock()
	if got, err := orch.UnitImports(context.Background(), "../other"); err == nil || errors.Is(err, ErrImportsUnavailable) || got != nil {
		t.Errorf("%+v, %v", got, err)
	}
}

// Settings among the texts are not the ones the disk has, and they are not
// read: what depends on them is not known.
func TestFileImports_SettingsAmongTheTexts(t *testing.T) {
	const old = `{"compilerOptions": {"paths": {"@/*": ["./src/*"]}}}`
	_, _, orch := indexTree(t, map[string]string{
		"web/tsconfig.json":       old,
		"web/src/k.ts":            "export const k = 1\n",
		"web/secret/k.ts":         "export const k = 1\n",
		"app/tsconfig.json":       `{"extends": "../config/base"}`,
		"config/base.json":        `{"compilerOptions": {"paths": {"@/*": ["../web/src/*"]}}}`,
		"app/a.ts":                "export const a = 1\n",
		"lib/ui/package.json":     `{"name": "@ex/ui"}`,
		"lib/ui/index.ts":         "export const u = 1\n",
		"web/other/jsconfig.json": "{}",
		"web/other/o.ts":          "export const o = 1\n",
	})
	text := "import { k } from '@/k'\nimport { j } from './k'\nimport { u } from '@ex/ui'\nimport fs from 'node:fs'\nimport '@/x.css'\n"
	changed := `{"compilerOptions": {"paths": {"@/*": ["./secret/*"]}}}`
	for name, c := range map[string]struct {
		file     string
		settings StagedFile
		alias    string
		ui       string
	}{
		"changed":            {"web/src/n.ts", staged("web/tsconfig.json", changed), "settings_pending by SET", "settings_pending by SET"},
		"the same":           {"web/src/n.ts", staged("web/tsconfig.json", old), "linked web/src/k.ts", "linked lib/ui/index.ts"},
		"nearer":             {"web/src/n.ts", staged("web/src/jsconfig.json", "{}"), "settings_pending by SET", "settings_pending by SET"},
		"of another folder":  {"web/src/n.ts", staged("app/tsconfig.json", changed), "linked web/src/k.ts", "linked lib/ui/index.ts"},
		"a nearer one rules": {"web/other/n.ts", staged("web/tsconfig.json", changed), "unresolved", "linked lib/ui/index.ts"},
		"extended":           {"app/n.ts", staged("config/base.json", changed), "settings_pending by SET", "settings_pending by SET"},
		"a package":          {"web/src/n.ts", staged("lib/ui/package.json", `{"name": "@ex/ui", "main": "x.ts"}`), "linked web/src/k.ts", "settings_pending by SET"},
		"a renamed package":  {"web/src/n.ts", staged("lib/ui/package.json", `{"name": "@ex/other"}`), "linked web/src/k.ts", "settings_pending by SET"},
		"a data file":        {"web/src/n.ts", staged("web/src/data.json", "{}"), "linked web/src/k.ts", "linked lib/ui/index.ts"},
	} {
		t.Run(name, func(t *testing.T) {
			beside := "linked web/src/k.ts"
			if path.Dir(c.file) != "web/src" {
				beside = "unresolved " + path.Dir(c.file) + "/k"
			}
			wantLinks(t, fileImports(t, orch, c.settings, staged(c.file, text)),
				c.settings.Path+":0  unsupported",
				c.file+":1 @/k "+strings.ReplaceAll(c.alias, "SET", c.settings.Path), c.file+":2 ./k "+beside, c.file+":3 @ex/ui "+strings.ReplaceAll(c.ui, "SET", c.settings.Path), c.file+":4 node:fs external")
		})
	}
	wantLinks(t, fileImports(t, orch, staged("web/package.json", `{"imports": {"#x": "./src/k.ts"}}`), staged("web/src/n.ts", "import '#x'\nimport '@/k'\n")),
		"web/package.json:0  unsupported", "web/src/n.ts:1 #x settings_pending by web/package.json", "web/src/n.ts:2 @/k linked web/src/k.ts")
}

// A graph of which only a part was written answers as little as none.
func TestFileImports_AGraphBuiltInPartDoesNotAnswer(t *testing.T) {
	_, store, orch := twoFilePackage(t)
	for name, sql := range map[string]string{
		"cut before the calls were linked": `UPDATE files SET linked = 0 WHERE path = 'q/q.go'`,
		"cut before the first file":        `DELETE FROM files`,
	} {
		if _, err := store.db.Exec(sql); err != nil {
			t.Fatal(err)
		}
		if _, err := orch.UnitImports(context.Background(), "p"); !errors.Is(err, ErrImportsUnavailable) {
			t.Errorf("%s: UnitImports: %v", name, err)
		}
		if _, err := orch.FileImports(context.Background(), []StagedFile{staged("a.go", "package a\n")}); !errors.Is(err, ErrImportsUnavailable) {
			t.Errorf("%s: FileImports: %v", name, err)
		}
		update(t, orch)
		if _, err := orch.UnitImports(context.Background(), "p"); err != nil {
			t.Errorf("%s: after a whole pass: %v", name, err)
		}
	}
}

// The folder's files the graph knows nothing of, or something else, are named.
func TestUnitImports_SaysWhatItDoesNotKnow(t *testing.T) {
	root, _, orch := indexTree(t, map[string]string{
		".gitignore":  "gen.go\n",
		"go.mod":      "module ex.com/m\n",
		"p/a.go":      "package p\n\nimport \"ex.com/m/x\"\n",
		"p/broken.go": "package p\n\nimport \"ex.com/m/x\"\n\nfunc F() {\n",
		"p/big.go":    "package p\n\nimport \"ex.com/m/x\"\n" + strings.Repeat("// filler\n", maxFileBytes/10),
		"p/stale.go":  "package p\n",
		"p/gone.go":   "package p\n",
		"p/gen.go":    "package p\n",
		"p/A.java":    "class A {}\n",
		"p/README.md": "# p\n",
	})
	writeTree(t, root, map[string]string{"p/new.go": "package p\n", "p/stale.go": "package p\n\nimport \"ex.com/m/x\"\n"})
	if err := os.Remove(filepath.Join(root, "p", "gone.go")); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time what was parsed is remembered
		got, err := orch.UnitImports(context.Background(), "p")
		if err != nil {
			t.Fatal(err)
		}
		wantLinks(t, got,
			"p/A.java:0  unsupported",
			"p/a.go:3 ex.com/m/x unresolved x",
			"p/big.go:0  unknown",
			"p/broken.go:3 ex.com/m/x unresolved x",
			"p/broken.go:0  unknown",
			"p/gone.go:0  unknown",
			"p/new.go:0  unknown",
			"p/stale.go:0  unknown")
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
	r, err := orch.newPlacer(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for dir := range r.dirs {
		links, err := orch.UnitImports(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range links {
			if l.State == ImportUnknown || l.State == ImportUndecided || l.State == ImportSettingsPending {
				t.Logf("%s:%d %q %s %s", l.File, l.Line, l.Raw, l.State, l.Target)
			}
		}
	}
	parsedClean = &cleanTexts{}
	for _, rel := range []string{"internal/ckg/orchestrator.go", "internal/cli/apply.go", "internal/core/core.go", "ui/vscode/src/extension.ts"} {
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
		first := unit[0]
		slices.Sort(took)
		slices.Sort(unit)
		t.Logf("%s (%d KB): FileImports median %s, worst %s; UnitImports first %s, median %s, worst after it %s", rel, len(text)>>10, took[10], took[20], first, unit[10], unit[19])
	}
}

// A real pass that is cut, not a table edited by hand.
func TestFileImports_AFirstPassThatWasCut(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"go.mod": "module ex.com/m\n", "a/a.go": "package a\n", "p/p.go": "package p\n\nimport \"ex.com/m/a\"\n"})
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	orch := NewOrchestrator(store, root)
	ctx := context.Background()
	if _, err := store.db.Exec(`CREATE TRIGGER cut BEFORE INSERT ON files WHEN NEW.path = 'p/p.go' BEGIN SELECT RAISE(ABORT, 'cut'); END`); err != nil {
		t.Fatal(err)
	}
	if err := orch.UpdateGraph(ctx); err == nil {
		t.Fatal("the pass was not cut")
	}
	if got, err := orch.UnitImports(ctx, "p"); !errors.Is(err, ErrImportsUnavailable) {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := store.db.Exec(`DROP TRIGGER cut`); err != nil {
		t.Fatal(err)
	}
	update(t, orch)
	got, err := orch.UnitImports(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	wantLinks(t, got, "p/p.go:3 ex.com/m/a linked a")
}

// What go.mod and go.work say is what they say among the texts.
func TestFileImports_GoSettingsAmongTheTexts(t *testing.T) {
	const (
		mod     = "module ex.com/m\n\nrequire ex.com/lib v1.0.0\n"
		toOld   = mod + "\nreplace ex.com/lib => ./old\n"
		toNew   = mod + "\nreplace (\n\tex.com/lib v1.0.0 => ./secret // ours\n)\n"
		lib     = "module ex.com/lib\n"
		useOld  = "go 1.26\n\nuse (\n\t.\n\t./old\n)\n"
		useNew  = "go 1.26\n\nuse ./secret\n"
		broken  = "module ex.com/m\n\n<<<<<<< HEAD\nrequire ex.com/lib v1.0.0\n"
		imports = "package p\n\nimport (\n\t\"ex.com/lib/x\"\n\t\"ex.com/m/a\"\n\t\"net/http\"\n)\n"
	)
	for name, c := range map[string]struct {
		disk map[string]string
		text []StagedFile
		want string
	}{
		"replace changed":          {map[string]string{"go.mod": toOld}, []StagedFile{staged("go.mod", toNew)}, "unresolved secret/x"},
		"replace dropped":          {map[string]string{"go.mod": toOld}, []StagedFile{staged("go.mod", mod)}, "external"},
		"replace to a fork":        {map[string]string{"go.mod": toOld}, []StagedFile{staged("go.mod", mod+"replace ex.com/lib => ex.com/fork v1.0.0\n")}, "external"},
		"replaced outside":         {map[string]string{"go.mod": toOld}, []StagedFile{staged("go.mod", mod+"replace ex.com/lib => ../lib\n")}, "external"},
		"use added":                {map[string]string{"go.mod": mod}, []StagedFile{staged("go.work", useOld)}, "unresolved old/x"},
		"use changed":              {map[string]string{"go.mod": mod, "go.work": useOld}, []StagedFile{staged("go.work", useNew)}, "unresolved secret/x"},
		"go.work emptied":          {map[string]string{"go.mod": mod, "go.work": useOld}, []StagedFile{staged("go.work", "")}, "external"},
		"dropped and not required": {map[string]string{"go.mod": toOld}, []StagedFile{staged("go.mod", "module ex.com/m\n")}, "unresolved"},
		"module of the folder":     {map[string]string{"go.mod": "module ex.com/m\n", "go.work": useNew, "secret/go.mod": "module ex.com/other\n"}, []StagedFile{staged("secret/go.mod", lib)}, "unresolved secret/x"},
		"another version replaced": {map[string]string{"go.mod": toNew}, []StagedFile{staged("go.mod", mod+"replace ex.com/lib v0.9.0 => ./old\n")}, "external"},
		"every version by itself":  {map[string]string{"go.mod": mod + "replace (\n\tex.com/lib v0.9.0 => ./old\n\tex.com/lib v1.0.0 => ./secret\n\tex.com/lib => ./old\n\tex.com/lib v1.1.0 => ./old\n)\n"}, nil, "unresolved secret/x"},
		"not replaced on the disk": {map[string]string{"go.mod": mod + "replace ex.com/lib v0.9.0 => ./old\n"}, nil, "external"},
		"another version of all":   {map[string]string{"go.mod": toOld + "replace ex.com/lib v0.9.0 => ./secret\n"}, nil, "unresolved old/x"},
		"broken":                   {map[string]string{"go.mod": toOld}, []StagedFile{staged("go.mod", broken)}, "settings_pending by go.mod"},
		"broken go.work":           {map[string]string{"go.mod": toOld}, []StagedFile{staged("go.work", "use (\n\t./old\n")}, "settings_pending by go.work"},
		"broken on the disk":       {map[string]string{"go.mod": mod, "go.work": "use ./old ./secret\n"}, nil, "settings_pending by go.work"},
	} {
		for _, code := range []bool{false, true} { // whether the folders have the package
			files := map[string]string{"a/a.go": "package a\n", "old/go.mod": lib, "secret/go.mod": lib}
			for f, text := range c.disk {
				files[f] = text
			}
			want := c.want
			if code {
				files["old/x/x.go"], files["secret/x/x.go"] = "package x\n", "package x\n"
				if strings.HasPrefix(want, "unresolved ") {
					want = "linked" + strings.TrimPrefix(want, "unresolved")
				}
			}
			t.Run(fmt.Sprintf("%s, code %v", name, code), func(t *testing.T) {
				_, _, orch := indexTree(t, files)
				got := fileImports(t, orch, append(slices.Clone(c.text), staged("p/p.go", imports))...)
				got = slices.DeleteFunc(got, func(l ImportLink) bool { return l.State == ImportUnsupported })
				wantLinks(t, got, "p/p.go:4 ex.com/lib/x "+want, "p/p.go:5 ex.com/m/a linked a", "p/p.go:6 net/http external")
			})
		}
	}
}

// A module that is renamed or gone among the texts takes its packages' names
// with it.
func TestFileImports_ModuleRenamedAmongTheTexts(t *testing.T) {
	files := map[string]string{"go.mod": "module ex.com/m\n", "lib/go.mod": "module ex.com/lib\n", "lib/x/x.go": "package x\n"}
	text := staged("p.go", "package m\n\nimport (\n\t\"ex.com/lib/x\"\n\t\"ex.com/new/x\"\n\t\"ex.com/m/lib/x\"\n)\n")
	_, _, orch := indexTree(t, files)
	wantLinks(t, fileImports(t, orch, staged("lib/go.mod", "module ex.com/new\n"), text), "lib/go.mod:0  unsupported",
		"p.go:4 ex.com/lib/x external", "p.go:5 ex.com/new/x linked lib/x", "p.go:6 ex.com/m/lib/x unresolved lib/x")
	wantLinks(t, fileImports(t, orch, staged("lib/go.mod", ""), text), "lib/go.mod:0  unsupported",
		"p.go:4 ex.com/lib/x external", "p.go:5 ex.com/new/x external", "p.go:6 ex.com/m/lib/x linked lib/x")
	wantLinks(t, fileImports(t, orch, staged("lib/go.mod", "modul ex.com/lib\n"), text), "lib/go.mod:0  unsupported",
		"p.go:4 ex.com/lib/x settings_pending by lib/go.mod", "p.go:5 ex.com/new/x settings_pending by lib/go.mod", "p.go:6 ex.com/m/lib/x settings_pending by lib/go.mod")
}

// A folder's name may hold a space when it is quoted, and "//" too.
func TestFileImports_QuotedFolders(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"go.work":       "use (\n\t. // here\n\t\"./my lib\" // \"theirs\n\t`./raw lib`\n)\n",
		"go.mod":        "module ex.com/m\n\nrequire (\n\tex.com/lib v1.0.0\n\tex.com/raw v1.0.0\n\tex.com/r v1.0.0\n)\n\nreplace ex.com/r => \"./r//d e\"\n",
		"a.go":          "package m\n",
		"my lib/go.mod": "module \"ex.com/lib\"\n", "raw lib/go.mod": "module ex.com/raw\n",
	})
	text := staged("p.go", "package m\n\nimport (\n\t\"ex.com/lib/x\"\n\t\"ex.com/raw/x\"\n\t\"ex.com/r/x\"\n)\n")
	wantLinks(t, fileImports(t, orch, text), "p.go:4 ex.com/lib/x unresolved my lib/x", "p.go:5 ex.com/raw/x unresolved raw lib/x", "p.go:6 ex.com/r/x unresolved r/d e/x")
	wantLinks(t, fileImports(t, orch, staged("go.work", "use \"./my lib\n"), text), "go.work:0  unsupported", "p.go:4 ex.com/lib/x settings_pending by go.work",
		"p.go:5 ex.com/raw/x settings_pending by go.work", "p.go:6 ex.com/r/x settings_pending by go.work")
}

func TestFileImports_ModuleNamedLikeTheStandardLibrary(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{"go.mod": "module container\n", "a/a.go": "package a\n"})
	wantLinks(t, fileImports(t, orch, staged("p.go", "package c\n\nimport (\n\t\"container/a\"\n\t\"container/fresh\"\n\t\"net/http\"\n)\n")),
		"p.go:4 container/a linked a", "p.go:5 container/fresh unresolved fresh", "p.go:6 net/http external")
}

// Every example of a repository may call its module "app": what a file imports
// of its own module is in that one, and what several could be is in none.
func TestImportLinks_TwoModulesOfOneName(t *testing.T) {
	const own = "package main\n\nimport (\n\t\"app/db\"\n\t\"app/new\"\n\t\"app/only\"\n)\n"
	files := map[string]string{
		"ex1/go.mod": "module app\n", "ex1/n.go": own, "ex1/db/d.go": "package db\n",
		"ex2/go.mod": "module app\n", "ex2/n.go": own, "ex2/db/d.go": "package db\n", "ex2/new/n.go": "package fresh\n", "ex2/only/o.go": "package only\n",
		"other/go.mod": "module other\n", "other/o.go": own,
	}
	root, _, orch := indexTree(t, files)
	links, err := orch.ImportLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantLinks(t, links,
		"ex1/n.go:4 app/db linked ex1/db", "ex1/n.go:5 app/new unresolved", "ex1/n.go:6 app/only unresolved",
		"ex2/n.go:4 app/db linked ex2/db", "ex2/n.go:5 app/new linked ex2/new", "ex2/n.go:6 app/only linked ex2/only",
		"other/o.go:4 app/db undecided", "other/o.go:5 app/new linked ex2/new", "other/o.go:6 app/only linked ex2/only")

	want := []string{"ex1/n.go:4 app/db linked ex1/db", "ex1/n.go:5 app/new unresolved ex1/new", "ex1/n.go:6 app/only unresolved ex1/only"}
	unit, err := orch.UnitImports(context.Background(), "ex1")
	if err != nil {
		t.Fatal(err)
	}
	wantLinks(t, unit, want...)
	wantLinks(t, fileImports(t, orch, staged("ex1/n.go", own)), want...)
	const text = "package main\n\nimport (\n\t\"app/db\"\n\t\"app/gone\"\n)\n"
	wantLinks(t, fileImports(t, orch, staged("other/n.go", text)), "other/n.go:4 app/db undecided", "other/n.go:5 app/gone undecided")

	// The texts may give the second one its name, take it, or say which is meant.
	wantLinks(t, fileImports(t, orch, staged("ex2/go.mod", "module two\n"), staged("other/n.go", text), staged("ex2/m.go", text)), "ex2/go.mod:0  unsupported",
		"other/n.go:4 app/db linked ex1/db", "other/n.go:5 app/gone unresolved ex1/gone", "ex2/m.go:4 app/db linked ex1/db", "ex2/m.go:5 app/gone unresolved ex1/gone")
	wantLinks(t, fileImports(t, orch, staged("ex3/go.mod", "module app\n"), staged("ex3/db/d.go", "package db\n"), staged("ex3/n.go", text)), "ex3/go.mod:0  unsupported",
		"ex3/n.go:4 app/db linked ex3/db", "ex3/n.go:5 app/gone unresolved ex3/gone")
	wantLinks(t, fileImports(t, orch, staged("other/go.mod", "module other\n\nrequire app v0.0.0\n\nreplace app => ../ex1\n"), staged("other/n.go", text)), "other/go.mod:0  unsupported",
		"other/n.go:4 app/db linked ex1/db", "other/n.go:5 app/gone unresolved ex1/gone")
	if _, err := os.Stat(filepath.Join(root, "ex3")); err == nil {
		t.Error("written")
	}
}

// The second module of the name may have nothing but its go.mod yet.
func TestFileImports_SecondModuleOfTheNameWithoutCode(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"ex1/go.mod": "module app\n", "ex1/db/d.go": "package db\n", "ex2/go.mod": "module app\n",
		"lib/go.mod": "module lib\n", "lib/l.go": "package lib\n", "other/go.mod": "module other\n", "other/o.go": "package other\n",
	})
	const text = "package x\n\nimport (\n\t\"lib/new\"\n\t\"app/new\"\n\t\"app/db\"\n)\n"
	wantLinks(t, fileImports(t, orch, staged("other/n.go", text), staged("ex1/n.go", text)),
		"other/n.go:4 lib/new unresolved lib/new", "other/n.go:5 app/new undecided", "other/n.go:6 app/db linked ex1/db",
		"ex1/n.go:4 lib/new unresolved lib/new", "ex1/n.go:5 app/new unresolved ex1/new", "ex1/n.go:6 app/db linked ex1/db")
}

func TestFileImports_AliasWithSeveralFolders(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"tsconfig.json":   `{"compilerOptions": {"paths": {"@/*": ["./gen/*", "./src/*"], "one/*": ["./src/*", "src/*"]}}}`,
		"src/secret/k.ts": "export const k = 1\n",
		"gen/g.ts":        "export const g = 1\n",
	})
	wantLinks(t, fileImports(t, orch, staged("n.ts", "import '@/secret/k'\nimport '@/g'\nimport '@/secret/fresh'\nimport 'one/fresh'\n")),
		"n.ts:1 @/secret/k linked src/secret/k.ts", "n.ts:2 @/g linked gen/g.ts",
		"n.ts:3 @/secret/fresh undecided", "n.ts:4 one/fresh unresolved src/fresh")
}

func TestFileImports_BrokenTsconfigOnTheDisk(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"web/tsconfig.json":   `{"compilerOptions": {"baseUrl": "./src",, }`,
		"web/src/secret/k.ts": "export const k = 1\n",
		"app/tsconfig.json":   `{"extends": "../config/base.json"}`,
		"config/base.json":    `{"compilerOptions": {"paths": ["wrong"]}}`,
		"app/a.ts":            "import 'x'\n",
		"empty/tsconfig.json": "// nothing\n",
		"empty/e.ts":          "export const e = 1\n",
	})
	const text = "import 'secret/k'\nimport './k'\nimport 'node:fs'\n"
	wantLinks(t, fileImports(t, orch, staged("web/src/n.ts", text), staged("app/n.ts", text), staged("empty/n.ts", text)),
		"web/src/n.ts:1 secret/k settings_pending by web/tsconfig.json", "web/src/n.ts:2 ./k unresolved web/src/k", "web/src/n.ts:3 node:fs external",
		"app/n.ts:1 secret/k settings_pending by config/base.json", "app/n.ts:2 ./k unresolved app/k", "app/n.ts:3 node:fs external",
		"empty/n.ts:1 secret/k external", "empty/n.ts:2 ./k unresolved empty/k", "empty/n.ts:3 node:fs external")
	got, err := orch.UnitImports(context.Background(), "app")
	if err != nil {
		t.Fatal(err)
	}
	wantLinks(t, got, "app/a.ts:1 x settings_pending by config/base.json")
}

// What a file that is not there would say nobody knows, unless what builds on
// it says all of it anew.
func TestFileImports_TsconfigBuildsOnAMissingFile(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{
		"web/tsconfig.json": `{"extends": "./.made/tsconfig.json"}`,
		"web/a.ts":          "export const a = 1\n",
		"up/tsconfig.json":  `{"extends": "../web/tsconfig"}`,
		"up/a.ts":           "export const a = 1\n",
		"own/tsconfig.json": `{"extends": "./gone.json", "compilerOptions": {"baseUrl": ".", "paths": {"@/*": ["./*"]}}}`,
		"own/a.ts":          "export const a = 1\n",
		"pkg/tsconfig.json": `{"extends": "@tsconfig/node20/tsconfig.json"}`,
		"pkg/a.ts":          "export const a = 1\n",
	})
	const text = "import '$lib/k'\nimport './a'\n"
	wantLinks(t, fileImports(t, orch, staged("web/n.ts", text), staged("up/n.ts", text), staged("own/n.ts", "import '@/a'\nimport 'q:x'\n"), staged("pkg/n.ts", text)),
		"web/n.ts:1 $lib/k settings_pending by web/.made/tsconfig.json", "web/n.ts:2 ./a linked web/a.ts",
		"up/n.ts:1 $lib/k settings_pending by web/.made/tsconfig.json", "up/n.ts:2 ./a linked up/a.ts",
		"own/n.ts:1 @/a linked own/a.ts", "own/n.ts:2 q:x external",
		"pkg/n.ts:1 $lib/k external", "pkg/n.ts:2 ./a linked pkg/a.ts")
}

// go.work is read by FileImports alone.
func TestFileImports_GoWorkLinkedFromOutside(t *testing.T) {
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"go.work": "use ./lib\n"})
	root, _, orch := indexTree(t, map[string]string{"go.mod": "module ex.com/m\n\nrequire ex.com/lib v1.0.0\n", "a.go": "package m\n", "lib/go.mod": "module ex.com/lib\n"})
	if err := os.Symlink(filepath.Join(outside, "go.work"), filepath.Join(root, "go.work")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	wantLinks(t, fileImports(t, orch, staged("p.go", "package m\n\nimport \"ex.com/lib/x\"\n")), "p.go:3 ex.com/lib/x external")
}

// Of a call whose target only running tells nothing is said but that: a broken
// or a staged setting is not why, and it is no style by the end of its text.
func TestFileImports_WhatOnlyRunningTells(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{"web/b.ts": "export {}\n", "web/tsconfig.json": "{ broken"})
	got := fileImports(t, orch, staged("web/a.ts", "require(name)\nimport(`./p/${x}.css`)\nrequire(`./b`)\nimport k = require('./b')\n"))
	wantLinks(t, got, "web/a.ts:1 require(name) unresolved", "web/a.ts:2 import(`./p/${x}.css`) unresolved",
		"web/a.ts:3 ./b linked web/b.ts", "web/a.ts:4 ./b linked web/b.ts")
}

func TestFileImports_AFileThatIsGone(t *testing.T) {
	_, _, orch := indexTree(t, map[string]string{"go.mod": "module ex.com/m\n", "a/a.go": "package a\n", "web/b.ts": "export {}\n"})
	gone := func(path string) StagedFile {
		return StagedFile{Path: path, Content: []byte("import './b'"), Gone: true}
	}
	got := fileImports(t, orch, staged("web/a.ts", "import './b'\n"), gone("web/b.ts"), gone("go.mod"), staged("x/x.go", "package x\n\nimport \"ex.com/m/a\"\n"))
	wantLinks(t, got, "web/a.ts:1 ./b unresolved web/b", "x/x.go:3 ex.com/m/a external")
}
