package tools

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/patch/patches"
)

var gateDeny = []arch.Boundary{{From: "ui", To: "secret", Why: "keys stay on the server"}, {From: "app", To: "store"}}

func gateFiles() map[string]string {
	return map[string]string{
		"go.mod":            "module example.com/m\n\ngo 1.22\n",
		".gitignore":        "ui/gen/\n",
		"ui/a.ts":           "export const a = 1;\n",
		"ui/old.ts":         "import { k } from '../secret/k';\nexport const o = k;\n",
		"ui/b.py":           "x = 1\n",
		"ui/page.css":       "a { color: red }\n",
		"secret/k.ts":       "export const k = 1;\n",
		"secret/k2.ts":      "export const k2 = 1;\n",
		"secret/p.py":       "p = 1\n",
		"shared/s.ts":       "import { k } from '../secret/k';\nexport const s = k;\n",
		"shared/d/t.ts":     "import { k } from '../../secret/k';\nexport const t = k;\n",
		"app/a.go":          "package app\n\nfunc A() {}\n",
		"app/old.go":        "package app\n\nimport \"example.com/m/store\"\n\nvar _ = store.S\n",
		"app/clean/c.go":    "package clean\n\nfunc C() {}\n",
		"store/s.go":        "package store\n\nvar S = 1\n",
		"store/deep/d.go":   "package deep\n\nvar D = 1\n",
		"lib/l.go":          "package lib\n\nfunc L() {}\n",
		"lib/uses/store.go": "package uses\n\nimport \"example.com/m/store\"\n\nvar _ = store.S\n",
	}
}

type gated struct {
	*Runner
	t    *testing.T
	root string
}

// waitLong gives the gate more time than a loaded machine takes.
func waitLong(t *testing.T) {
	was := gateWait
	gateWait = 2 * time.Minute
	t.Cleanup(func() { gateWait = was })
}

func newGated(t *testing.T, files map[string]string, opts RunnerOptions, deny []arch.Boundary) gated {
	t.Helper()
	waitLong(t)
	root := t.TempDir()
	writeUnder(t, root, files)
	opts.Architecture = arch.Rules{Deny: deny}
	r, err := NewRunner(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if err := r.RebuildCKG(context.Background()); err != nil {
		t.Fatal(err)
	}
	return gated{r, t, root}
}

var staging = RunnerOptions{DryRun: true, BlockExecInDryRun: true, ShadowExec: true}

func (g gated) put(ctx context.Context, rel, content string) (string, error) {
	hash := g.overlayAt(ctx).CurrentHash(rel)
	resp, err := g.FSWrite(ctx, FSWriteRequest{Path: rel, Content: content, FileHash: hash})
	if err != nil {
		return "", err
	}
	return resp.Boundaries, nil
}

// passes writes a file that is no new crossing and wants nothing said.
func (g gated) passes(ctx context.Context, rel, content string) {
	g.t.Helper()
	if note, err := g.put(ctx, rel, content); err != nil || note != "" {
		g.t.Errorf("%s: note %q, err %v; want it written without a word", rel, note, err)
	}
}

func (g gated) refuses(err error, want ...string) *BoundaryError {
	g.t.Helper()
	var b *BoundaryError
	if !errors.As(err, &b) {
		g.t.Errorf("err = %v, want a refusal at a boundary", err)
		return &BoundaryError{}
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			g.t.Errorf("the refusal does not say %q: %s", w, err)
		}
	}
	return b
}

// tree is the project on the disk, without the runtime's own folder.
func (g gated) tree() map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(g.root, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(g.root, p)
		if err != nil || rel == ".orchestra" {
			return fs.SkipDir
		}
		if d.IsDir() {
			out[filepath.ToSlash(rel)+"/"] = ""
			return nil
		}
		data, _ := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	return out
}

func (g gated) shadow(ctx context.Context) *shadowWorkspace {
	g.t.Helper()
	sh, err := g.shadowFor(ctx, g.overlayAt(ctx))
	if err != nil {
		g.t.Fatal(err)
	}
	if err := sh.sync(ctx, g.overlayAt(ctx)); err != nil {
		g.t.Fatal(err)
	}
	return sh
}

const crossingTS = "import { k } from '../secret/k';\nexport const a = k;\n"

// Every way a tool has to change a file asks the one gate, in the draft and on
// the disk.
func TestGate_EveryRouteIsChecked(t *testing.T) {
	routes := map[string]func(ctx context.Context, g gated) error{
		"write": func(ctx context.Context, g gated) error {
			_, err := g.put(ctx, "ui/a.ts", crossingTS)
			return err
		},
		"write of a new file": func(ctx context.Context, g gated) error {
			_, err := g.put(ctx, "ui/deep/new.ts", "import type { K } from '../../secret/k';\n")
			return err
		},
		"edit": func(ctx context.Context, g gated) error {
			_, err := g.FSEdit(ctx, FSEditRequest{Path: "ui/a.ts", Search: "export const a = 1;", Replace: "export const a = () => import('../secret/k');"})
			return err
		},
		"final patch": func(ctx context.Context, g gated) error {
			return g.ApplyPatchesToStaged(ctx, []patches.Patch{{Type: patches.TypeFileSearchReplace, Path: "app/clean/c.go",
				Search: "package clean", Replace: "package clean\n\nimport _ \"example.com/m/store\""}})
		},
		"ast_rename": func(ctx context.Context, g gated) error {
			_, err := g.ASTRename(ctx, ASTRenameRequest{Path: "ui/b.py", OldName: "lib", NewName: "secret"})
			return err
		},
		"rename of a file": func(ctx context.Context, g gated) error {
			_, err := g.FSRename(ctx, FSRenameRequest{Path: "shared/s.ts", NewPath: "ui/s.ts"})
			return err
		},
		"rename of a folder": func(ctx context.Context, g gated) error {
			_, err := g.FSRename(ctx, FSRenameRequest{Path: "lib", NewPath: "app/lib"})
			return err
		},
		"command": func(ctx context.Context, g gated) error {
			sh := g.shadow(ctx)
			writeUnder(g.t, sh.Root(), map[string]string{"ui/a.ts": crossingTS})
			if staged, note := sh.collect(context.Background(), g.overlayAt(ctx), g.fsTools.At(ctx)); len(staged) != 0 || !strings.Contains(note, "crosses a boundary") {
				return fmt.Errorf("staged %v, note %q", staged, note)
			}
			return &BoundaryError{}
		},
	}
	files := gateFiles()
	files["ui/b.py"] = "import lib\n\nlib.x()\n"
	files["secret/__init__.py"] = ""
	files["lib/__init__.py"] = ""
	for name, change := range routes {
		for _, mode := range []string{"draft", "draft that waits", "disk"} {
			if mode == "disk" && (name == "command" || name == "final patch") {
				continue // a command there writes by itself, and patches are always staged
			}
			t.Run(name+"/"+mode, func(t *testing.T) {
				opts := staging
				opts.DryRun = mode != "disk"
				g := newGated(t, files, opts, gateDeny)
				// A run that applies as it goes moves on the disk at once; one that
				// applies at its end keeps the move in the draft.
				g.SetCommitsToDisk(mode == "draft")
				g.overlayAt(context.Background()).SetAppliesAtEnd(mode == "draft that waits")
				was, ctx := g.tree(), context.Background()
				g.refuses(change(ctx, g))
				if got := g.tree(); !maps.Equal(got, was) {
					t.Errorf("the disk changed: %v", got)
				}
				if got := g.StagedFileContent(ctx); len(got) != 0 {
					t.Errorf("the draft changed: %v", got)
				}
				if got := g.RemovedPaths(ctx); len(got) != 0 {
					t.Errorf("deleted in the draft: %v", got)
				}
			})
		}
	}
}

func TestGate_TheRefusalSaysWhatAndWhy(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	_, err := g.put(context.Background(), "ui/a.ts", "// one\n"+crossingTS)
	b := g.refuses(err, "ui/a.ts:2", "secret/k.ts", `"ui"`, `"secret"`, "keys stay on the server", "propose")
	if len(b.Crossings) != 1 {
		t.Errorf("crossings = %+v, want the one", b.Crossings)
	}
}

// The gate is the client's, and a layer or a turn brings only an overlay.
func TestGate_ChildLayerIsChecked(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	turn := g.NewTurn(TurnOptions{DryRun: true})
	defer turn.Close()
	inTurn := WithTurn(context.Background(), turn)
	for name, ctx := range map[string]context.Context{
		"layer":           WithLayer(context.Background(), g.ForkLayer(context.Background())),
		"turn":            inTurn,
		"layer of a turn": WithLayer(inTurn, g.ForkLayer(inTurn)),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := g.put(ctx, "ui/a.ts", crossingTS)
			g.refuses(err)
			g.passes(ctx, "ui/ok.ts", "import { s } from '../shared/s';\n")
		})
	}
}

func TestGate_OldCrossingMayBeEdited(t *testing.T) {
	for _, opts := range []RunnerOptions{staging, {}} {
		g := newGated(t, gateFiles(), opts, gateDeny)
		ctx := context.Background()
		g.passes(ctx, "ui/old.ts", "// moved down\nimport { k } from '../secret/k';\nexport const o = k + 1;\n")
		_, err := g.put(ctx, "ui/old.ts", "import { k } from '../secret/k';\nimport { k2 } from '../secret/k2';\nexport const o = k + k2;\n")
		g.refuses(err, "secret/k2.ts")
		// In Go the package is the unit.
		g.passes(ctx, "app/a.go", "package app\n\nimport \"example.com/m/store\"\n\nvar _ = store.S\n")
		_, err = g.put(ctx, "app/b.go", "package app\n\nimport \"example.com/m/store/deep\"\n\nvar _ = deep.D\n")
		g.refuses(err, "store/deep")
		// A test is held to no boundary.
		g.passes(ctx, "app/clean/c_test.go", "package clean\n\nimport _ \"example.com/m/store\"\n")
	}
}

// The graph lags behind the disk: a crossing that a file of the package has had
// since the last refresh is no new one.
func TestGate_ASiblingTheGraphDoesNotKnowYet(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	writeUnder(t, g.root, map[string]string{"app/clean/d.go": "package clean\n\nimport _ \"example.com/m/store\"\n"})
	g.passes(context.Background(), "app/clean/c.go", "package clean\n\nimport _ \"example.com/m/store\"\n")
}

func TestGate_MoveIntoTheForbiddenFolderIsNew(t *testing.T) {
	g := newGated(t, gateFiles(), RunnerOptions{}, gateDeny)
	ctx := context.Background()
	for from, to := range map[string]string{"shared/s.ts": "ui/s.ts", "shared/d": "ui/d", "lib/uses": "app/uses"} {
		_, err := g.FSRename(ctx, FSRenameRequest{Path: from, NewPath: to})
		g.refuses(err, to, "across the boundary")
	}
	// What was forbidden at the old place already is taken along.
	if resp, err := g.FSRename(ctx, FSRenameRequest{Path: "ui/old.ts", NewPath: "ui/older.ts"}); err != nil || resp.Boundaries != "" {
		t.Errorf("a file with an old crossing: %+v, %v", resp, err)
	}
	if _, err := g.FSRename(ctx, FSRenameRequest{Path: "app", NewPath: "app2"}); err != nil {
		t.Errorf("out of the boundary: %v", err)
	}
}

func TestGate_NewPackageInTheSameTurn(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	// The importer first, then the other way round.
	_, err := g.put(ctx, "app/clean/c.go", "package clean\n\nimport _ \"example.com/m/store/fresh\"\n")
	g.refuses(err, "store/fresh")
	g.passes(ctx, "store/later/l.go", "package later\n")
	_, err = g.put(ctx, "app/clean/c.go", "package clean\n\nimport _ \"example.com/m/store/later\"\n")
	g.refuses(err, "store/later")
	_, err = g.put(ctx, "ui/a.ts", "import x from '../secret/not/there';\n")
	g.refuses(err, "secret/not/there")

	// An import the disk has already, whose file this turn writes.
	files := gateFiles()
	files["ui/waits.ts"] = "import x from '../secret/soon';\n"
	g = newGated(t, files, staging, gateDeny)
	g.passes(ctx, "secret/soon.ts", "export default 1;\n")
	g.passes(ctx, "ui/waits.ts", "import x from '../secret/soon';\nexport default x;\n")
}

// A module of another name in the draft makes no old import new.
func TestGate_StagedGoMod(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	_, err := g.put(ctx, "go.mod", "module example.com/other\n\ngo 1.22\n")
	if err != nil {
		t.Fatal(err)
	}
	_, err = g.put(ctx, "app/clean/c.go", "package clean\n\nimport _ \"example.com/other/store\"\n")
	g.refuses(err)
	g.passes(ctx, "app/a.go", "package app\n\nfunc B() {}\n")
}

// A large turn costs the parse of the one file it changes now.
func TestGate_ManyStagedFiles(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	long := strings.Repeat("export function f() { return [1, 2, 3].map((x) => x + 1); }\n", 400)
	for i := range 30 {
		g.passes(ctx, fmt.Sprintf("shared/n%d.ts", i), long)
	}
	_, err := g.put(ctx, "ui/a.ts", crossingTS)
	g.refuses(err)
}

func TestGate_CostsNothingWithoutBoundaries(t *testing.T) {
	for _, c := range []struct {
		name string
		deny []arch.Boundary
		rel  string
	}{{"no boundary", nil, "ui/a.ts"}, {"outside", gateDeny, "shared/s.ts"}, {"the other side", gateDeny, "secret/k.ts"}, {"no code", gateDeny, "ui/page.css"}, {"a test", gateDeny, "ui/a.test.ts"}} {
		for _, opts := range []RunnerOptions{staging, {}} {
			t.Run(fmt.Sprintf("%s/draft %v", c.name, opts.DryRun), func(t *testing.T) {
				g := newGated(t, gateFiles(), opts, c.deny)
				asked := 0
				g.onGateGraph = func(string) { asked++ }
				ctx := context.Background()
				g.passes(ctx, c.rel, "import { k } from '../secret/k';\n")
				if c.deny == nil {
					if _, err := g.FSRename(ctx, FSRenameRequest{Path: "shared/d", NewPath: "ui/d"}); err != nil {
						t.Error(err)
					}
				}
				if asked != 0 {
					t.Errorf("the graph was asked %d times", asked)
				}
				if c.deny != nil {
					g.passes(ctx, "ui/a.ts", "export const a = 2;\n")
					if asked != 1 {
						t.Errorf("asked %d times for a file under the boundary, want once", asked)
					}
				}
			})
		}
	}
}

func TestGate_GraphNotReadyLetsThroughAndSays(t *testing.T) {
	root := t.TempDir()
	writeUnder(t, root, gateFiles())
	r, err := NewRunner(root, RunnerOptions{DryRun: true, Architecture: arch.Rules{Deny: gateDeny}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	g, ctx := gated{r, t, root}, context.Background()
	g.overlayAt(ctx).SetAppliesAtEnd(true)
	note, err := g.put(ctx, "ui/a.ts", crossingTS)
	if err != nil || !strings.Contains(note, "boundaries not checked in ui/a.ts") || !strings.Contains(note, "not ready") {
		t.Errorf("note %q, err %v", note, err)
	}
	edit, err := g.FSEdit(ctx, FSEditRequest{Path: "ui/a.ts", Search: "const a", Replace: "const b"})
	if err != nil || !strings.Contains(edit.Boundaries, "not checked") {
		t.Errorf("%+v, %v", edit, err)
	}
	asked := 0
	g.onGateGraph = func(string) { asked++ }
	moved, err := g.FSRename(ctx, FSRenameRequest{Path: "ui", NewPath: "app/ui"})
	if err != nil || !strings.Contains(moved.Boundaries, "app/ui/old.ts") || asked != 1 {
		t.Errorf("%+v, %v; asked %d times, want one wait for the whole folder", moved, err, asked)
	}
	said, err := g.StagePatches(ctx, []patches.Patch{{Type: patches.TypeFileSearchReplace, Path: "app/a.go", Search: "func A() {}", Replace: "func B() {}"}})
	if err != nil || !strings.Contains(said, "app/a.go") {
		t.Errorf("%q, %v", said, err)
	}
	// The place is judged without the graph.
	_, err = g.put(ctx, "app/node_modules/x.ts", "export {};\n")
	g.refuses(err)
}

// The graph being written holds a change up for the gate's time and no longer.
func TestGate_WaitsNoLongerThanItsTime(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	gateWait = 30 * time.Millisecond
	// An answer over staged files holds the graph as a refresh does.
	_, release, err := ckg.NewOrchestrator(g.ckgStore, g.root).OverlayContext(context.Background(),
		[]ckg.StagedFile{{Path: "shared/x.ts"}}, func(string) ([]byte, bool) { return nil, false })
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	note, err := g.put(context.Background(), "ui/a.ts", crossingTS)
	if err != nil || !strings.Contains(note, "not ready") {
		t.Errorf("note %q, err %v", note, err)
	}
}

// A file that takes too long is let through alone: the rest of the same command
// is judged.
func TestGate_OneSlowFileOfACommand(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	long := gateWait
	g.onGateGraph = func(file string) {
		if gateWait = long; file == "ui/a.ts" {
			gateWait = 0
		}
	}
	ctx := context.Background()
	sh := g.shadow(ctx)
	writeUnder(t, sh.Root(), map[string]string{"ui/a.ts": crossingTS, "ui/z.ts": crossingTS})
	staged, note := sh.collect(context.Background(), g.overlayAt(ctx), g.fsTools.At(ctx))
	if !reflect.DeepEqual(staged, []string{"ui/a.ts"}) || !strings.Contains(note, "not checked in ui/a.ts: its imports") || !strings.Contains(note, "ui/z.ts:1 would import") {
		t.Errorf("staged %v, note %q", staged, note)
	}
}

// New code where no check would read it takes the file out of the boundary.
func TestGate_NewCodeOutOfSight(t *testing.T) {
	files := gateFiles()
	files["ui/dist/there.js"] = "export const x = 1;\n"
	files["ui/part/node_modules/p/i.js"] = "module.exports = 1;\n"
	files["ui/part/p.ts"] = "export const p = 1;\n"
	files["ui/big.ts"] = "// " + strings.Repeat("x", 513<<10) + "\n"
	files["vendor/lib/v.ts"] = "export const v = 1;\n"
	deny := append([]arch.Boundary{{From: "vendor/lib", To: "secret"}}, gateDeny...)
	for _, opts := range []RunnerOptions{staging, {}} {
		g := newGated(t, files, opts, deny)
		g.SetCommitsToDisk(true)
		ctx := context.Background()
		plain := "export const y = 1;\n"
		for _, dir := range []string{"ui/node_modules", "ui/dist", "ui/build/x", "ui/.orchestra", "ui/target", "ui/gen", "secret/vendor"} {
			_, err := g.put(ctx, dir+"/new.ts", plain)
			g.refuses(err, "out of sight", dir[:strings.IndexByte(dir, '/')])
			_, err = g.FSRename(ctx, FSRenameRequest{Path: "ui/a.ts", NewPath: dir + "/a.ts"})
			g.refuses(err, "out of sight")
		}
		if _, err := g.put(ctx, "ui/.git/new.ts", plain); err == nil {
			t.Error("written into .git")
		}
		if _, err := os.Stat(filepath.Join(g.root, "ui", "build")); err == nil {
			t.Error("a refused move left its folder")
		}
		_, err := g.put(ctx, "ui/a.ts", files["ui/big.ts"])
		g.refuses(err, "512 KiB")
		g.passes(ctx, "ui/big.ts", files["ui/big.ts"]+"// more\n")
		g.passes(ctx, "ui/dist/there.js", "export const x = 2;\n")
		g.passes(ctx, "ui/dist/data.json", "{}\n")
		g.passes(ctx, "shared/dist/new.ts", plain)
		g.passes(ctx, "vendor/lib/new.ts", plain) // the person named a folder that is never read
		_, err = g.put(ctx, "vendor/lib/new2.ts", "import { k } from '../../secret/k';\n")
		g.refuses(err, "secret/k.ts")
		_, err = g.put(ctx, "ui/dist/there.js", "import { k } from '../../secret/k';\n")
		g.refuses(err, "secret/k.ts")
		// A folder moves with its packages.
		if resp, err := g.FSRename(ctx, FSRenameRequest{Path: "ui/part", NewPath: "ui/other"}); err != nil || resp.Boundaries != "" {
			t.Errorf("%+v, %v", resp, err)
		}
		_, err = g.FSRename(ctx, FSRenameRequest{Path: "ui/other", NewPath: "ui/build"})
		g.refuses(err, "out of sight")
	}
}

// What cannot be told is said and refuses nothing.
func TestGate_WhatNobodyCanTell(t *testing.T) {
	files := gateFiles()
	files["tsconfig.json"] = `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["shared/*"]}}}`
	g := newGated(t, files, staging, gateDeny)
	ctx := context.Background()
	g.passes(ctx, "ui/a.ts", "import { s } from '@/s';\nimport './page.css';\nimport fs from 'fs';\n")
	g.passes(ctx, "ui/page.html", "<script>import('../secret/k')</script>\n")
	note, err := g.put(ctx, "ui/a.ts", "const n = process.argv[2];\nexport const m = import(n);\n")
	if err != nil || !strings.Contains(note, "import(n)") || !strings.Contains(note, "line 2") {
		t.Errorf("only running tells: note %q, err %v", note, err)
	}
	note, err = g.put(ctx, "ui/a.ts", "const load = require;\n\nexport const m = load(process.argv[2]);\n")
	if err != nil || !strings.Contains(note, "only running the code tells") || !strings.Contains(note, "line 3") {
		t.Errorf("a loader under another name: note %q, err %v", note, err)
	}
	if _, err = g.put(ctx, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["secret/*"]}}}`); err != nil {
		t.Fatal(err)
	}
	note, err = g.put(ctx, "ui/a.ts", "import { k } from '@/k';\n")
	if err != nil || !strings.Contains(note, "tsconfig.json") {
		t.Errorf("settings changed in this turn: note %q, err %v", note, err)
	}
	// What is found is refused beside what is not.
	_, err = g.put(ctx, "ui/a.ts", "import { k } from '@/k';\n"+crossingTS)
	g.refuses(err, "ui/a.ts:2")
}

// Whatever form an import has, it crosses.
func TestGate_EveryFormOfAnImport(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	for rel, text := range map[string]string{
		"ui/f1.ts":  "import { k } from '../secret/k' with { type: 'x' };\n",
		"ui/f2.ts":  "export import k = require('../secret/k');\n",
		"ui/f3.mts": "import { k } from '../secret/k.js';\n",
		"ui/f4.cjs": "const load = require;\nload('../secret/k');\n",
		"ui/f5.ts":  "new Worker(new URL('../secret/k.ts', import.meta.url));\n",
	} {
		_, err := g.put(context.Background(), rel, text)
		g.refuses(err, rel)
	}
}

// Something broken beside an import does not hide it, and a text the grammar
// does not know is let through with a word.
func TestGate_TextThatDoesNotParse(t *testing.T) {
	opts := staging
	opts.DisableASTGate = true
	files := gateFiles()
	files["ui/broken.ts"] = "function ( {{{\nimport { k } from '../secret/k';\n"
	for _, dry := range []bool{true, false} {
		opts.DryRun = dry
		g := newGated(t, files, opts, gateDeny)
		ctx := context.Background()
		for rel, text := range map[string]string{
			"ui/a.ts":         "function ( {{{ ` \nimport { k } from '../secret/k';\n",
			"ui/b.py":         "def f(:\n  x = (((\nfrom ..secret import (\n  p)\n",
			"app/clean/c.go":  "package clean\n\nfunc {{{ (\nimport (\n\tx \"example.com/m/store\"\n",
			"app/clean/c2.go": "import _ \"example.com/m/store\"\n]]]",
		} {
			_, err := g.put(ctx, rel, text)
			g.refuses(err, rel)
		}
		note, err := g.put(ctx, "ui/a.ts", "const a = <<<;\n// import x from '../secret/k'\n")
		if err != nil || !strings.Contains(note, "does not parse") {
			t.Errorf("note %q, err %v", note, err)
		}
		note, err = g.put(ctx, "ui/a.ts", "const a = 1;\nimport x from './b' foo bar\n")
		if err != nil || !strings.Contains(note, "import statement in line 2 could not be read") {
			t.Errorf("note %q, err %v", note, err)
		}
		_, err = g.put(ctx, "ui/a.ts", "const a = 1;\nimport x from '../secret/k' foo bar\n")
		g.refuses(err, "ui/a.ts:2")
		// The person's own, broken before.
		if note, err := g.put(ctx, "ui/broken.ts", "function ( {{{ (\nimport { k } from '../secret/k';\n"); err != nil || note == "" {
			t.Errorf("note %q, err %v", note, err)
		}
	}
}

func TestGate_AnotherSpellingIsTheSamePlace(t *testing.T) {
	for _, opts := range []RunnerOptions{staging, {}} {
		g := newGated(t, gateFiles(), opts, gateDeny)
		if _, err := os.Stat(filepath.Join(g.root, "UI")); err != nil {
			t.Skip("letter case tells folders apart here")
		}
		ctx := context.Background()
		_, err := g.put(ctx, "UI/new.ts", "import { k } from '../secret/k';\n")
		g.refuses(err, "ui/new.ts")
		_, err = g.put(ctx, "ui/a.ts", "import { k } from '../SECRET/k';\n")
		g.refuses(err)
	}
}

func TestGate_ALinkIsFollowed(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	if err := os.Symlink(filepath.Join(g.root, "secret"), filepath.Join(g.root, "shared", "in")); err != nil {
		t.Skip("no links here: ", err)
	}
	_, err := g.put(context.Background(), "ui/a.ts", "import { k } from '../shared/in/k';\n")
	g.refuses(err)
}

func TestGate_AnotherRootIsNotJudged(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	g.SetArchitecture(arch.Rules{Deny: gateDeny}, true)
	note, err := g.put(context.Background(), "ui/a.ts", crossingTS)
	if err != nil || !strings.Contains(note, "project_root") {
		t.Errorf("note %q, err %v", note, err)
	}
}

func TestShadow_RefusedFileIsPutBackAndNamed(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	g.passes(ctx, "ui/draft.ts", "export const d = 1;\n")
	sh := g.shadow(ctx)
	writeUnder(t, sh.Root(), map[string]string{
		"ui/a.ts":          crossingTS,
		"ui/draft.ts":      crossingTS,
		"ui/new.ts":        crossingTS,
		"ui/target/out.ts": "export const x = 1;\n",
		"ui/fine.ts":       "export const f = 1;\n",
		"ui/pic.bin":       "\x00\x01",
	})
	if err := os.Rename(filepath.Join(sh.Root(), "shared", "s.ts"), filepath.Join(sh.Root(), "ui", "s.ts")); err != nil {
		t.Fatal(err)
	}
	stopped, stop := context.WithCancel(ctx)
	stop() // the user ended the turn while the command ran
	staged, note := sh.collect(context.Background(), g.overlayAt(ctx), g.fsTools.At(stopped))
	if !reflect.DeepEqual(staged, []string{"ui/fine.ts"}) {
		t.Errorf("staged %v, want only what crosses nothing", staged)
	}
	named, rest, _ := strings.Cut(note, "crosses a boundary")
	for _, rel := range []string{"ui/a.ts", "ui/draft.ts", "ui/new.ts", "ui/s.ts", "ui/target/out.ts"} {
		if !strings.Contains(rest, rel) || strings.Contains(named, rel) {
			t.Errorf("%s is not named among the refused: %q", rel, note)
		}
	}
	if !strings.Contains(rest, "not staged (binary or over 1 MiB): ui/pic.bin") {
		t.Errorf("the binary file is not told apart: %q", note)
	}
	if got := g.StagedFileContent(ctx); len(got) != 2 || got["ui/draft.ts"] != "export const d = 1;\n" {
		t.Errorf("the draft is %v", got)
	}
	want := gateFiles()
	want["ui/draft.ts"] = "export const d = 1;\n"
	check := func(when string) {
		for _, rel := range []string{"ui/a.ts", "ui/draft.ts", "ui/new.ts", "ui/s.ts", "ui/target/out.ts"} {
			data, err := os.ReadFile(filepath.Join(sh.Root(), filepath.FromSlash(rel)))
			if content, is := want[rel]; is != (err == nil) || string(data) != content {
				t.Errorf("%s: %s = %q, %v", when, rel, data, err)
			}
		}
	}
	check("at once")
	if _, note := sh.collect(context.Background(), g.overlayAt(ctx), g.fsTools.At(ctx)); strings.Contains(note, "boundary") || strings.Contains(note, "deleted") {
		t.Errorf("told again: %q", note)
	}
	g.shadow(ctx)
	check("for the next command")

	resp, err := g.ExecRun(ctx, helperCommand(t, "cat-file", filepath.FromSlash("ui/a.ts")))
	if err != nil || !strings.Contains(resp.Stdout, "export const a = 1;") {
		t.Errorf("the next command sees %+v, %v", resp, err)
	}
}

// Files of one command are one change, whatever their names' order.
func TestShadow_FilesOfOneCommandAreJudgedTogether(t *testing.T) {
	files := gateFiles()
	delete(files, "secret/p.py") // no other file tells that secret is a Python folder
	g := newGated(t, files, staging, gateDeny)
	ctx := context.Background()
	sh := g.shadow(ctx)
	writeUnder(t, sh.Root(), map[string]string{
		"ui/a.py":           "from secret.fresh.x import y\n",
		"zz.py":             "z = 1\n",
		"secret/fresh/x.py": "y = 1\n",
	})
	staged, note := sh.collect(context.Background(), g.overlayAt(ctx), g.fsTools.At(ctx))
	if !reflect.DeepEqual(staged, []string{"secret/fresh/x.py", "zz.py"}) || !strings.Contains(note, "ui/a.py:1") {
		t.Errorf("staged %v, note %q", staged, note)
	}
}

// Accepting is the person's: what waits is written as it is, though a boundary
// was drawn since.
func TestGate_PersonsAcceptIsNotJudged(t *testing.T) {
	g := newGated(t, gateFiles(), staging, nil)
	turn := g.NewTurn(TurnOptions{DryRun: true})
	defer turn.Close()
	ctx := WithTurn(context.Background(), turn)
	g.passes(ctx, "ui/a.ts", crossingTS)
	kept := turn.StagedSnapshot()
	g.SetArchitecture(arch.Rules{Deny: gateDeny}, false)
	asked := 0
	g.onGateGraph = func(string) { asked++ }
	turn.ClearStaged()
	turn.RestoreStaged(kept)
	resp, err := g.FSApplyOps(ctx, FSApplyOpsRequest{Ops: g.StagedOps(ctx)})
	if err != nil || len(resp.ChangedFiles) != 1 || g.tree()["ui/a.ts"] != crossingTS || asked != 0 {
		t.Errorf("%+v, %v, asked %d", resp, err, asked)
	}
	// Nor is a layer when it commits: its files were judged as they came.
	layer := g.ForkLayer(ctx)
	g.passes(WithLayer(ctx, layer), "ui/b.ts", "export {};\n")
	asked = 0
	if _, err := layer.Commit(); err != nil || asked != 0 {
		t.Errorf("%v, asked %d", err, asked)
	}
}

// BenchmarkGate_Write rewrites a file of 31 KB.
func BenchmarkGate_Write(b *testing.B) {
	for name, deny := range map[string][]arch.Boundary{"without": nil, "with": gateDeny} {
		b.Run(name, func(b *testing.B) {
			root := b.TempDir()
			for rel, content := range gateFiles() {
				p := filepath.Join(root, filepath.FromSlash(rel))
				_ = os.MkdirAll(filepath.Dir(p), 0o755)
				_ = os.WriteFile(p, []byte(content), 0o644)
			}
			r, err := NewRunner(root, RunnerOptions{DryRun: true, Architecture: arch.Rules{Deny: deny}})
			if err != nil {
				b.Fatal(err)
			}
			defer r.Close()
			ctx := context.Background()
			if err := r.RebuildCKG(ctx); err != nil {
				b.Fatal(err)
			}
			text := strings.Repeat("export function f() { return [1, 2, 3].map((x) => x + 1); }\n", 520)
			for b.Loop() {
				hash := r.overlayAt(ctx).CurrentHash("ui/a.ts")
				if _, err := r.FSWrite(ctx, FSWriteRequest{Path: "ui/a.ts", Content: text, FileHash: hash}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
