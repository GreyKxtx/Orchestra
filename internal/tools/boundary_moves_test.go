package tools

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/patch/patches"
)

func (g gated) moves(ctx context.Context, from, to string) {
	g.t.Helper()
	if resp, err := g.FSRename(ctx, FSRenameRequest{Path: from, NewPath: to}); err != nil || resp.Boundaries != "" {
		g.t.Errorf("%s to %s: %+v, %v", from, to, resp, err)
	}
}

// moving runs the test in the two kinds of run that move a file: at once on the
// disk, and in a draft that is written at the end.
func moving(t *testing.T, test func(t *testing.T, g gated, ctx context.Context)) {
	for _, mode := range []string{"disk", "each edit is written", "at the end"} {
		t.Run(mode, func(t *testing.T) {
			opts := staging
			opts.DryRun = mode != "disk"
			g := newGated(t, gateFiles(), opts, gateDeny)
			g.SetCommitsToDisk(mode == "each edit is written")
			g.overlayAt(context.Background()).SetAppliesAtEnd(mode == "at the end")
			test(t, g, context.Background())
		})
	}
}

const (
	oldTS  = "import { k } from '../secret/k';\nexport const o = k + 1;\n"
	deepTS = "import { k } from '../../secret/k';\nexport const o = k;\n"
)

func TestGate_AMovedFileKeepsItsOldCrossings(t *testing.T) {
	moving(t, func(t *testing.T, g gated, ctx context.Context) {
		g.moves(ctx, "ui/old.ts", "ui/older.ts")
		g.passes(ctx, "ui/older.ts", oldTS)
		// A second move, and the import is mended there.
		g.moves(ctx, "ui/older.ts", "ui/deep/old.ts")
		g.passes(ctx, "ui/deep/old.ts", deepTS)
		// No more than it had.
		_, err := g.put(ctx, "ui/deep/old.ts", "import { k2 } from '../../secret/k2';\n"+deepTS)
		g.refuses(err, "secret/k2.ts")
		_, err = g.put(ctx, "ui/deep/other.ts", deepTS)
		g.refuses(err, "secret/k.ts")
		// And back, and it is an old file again.
		g.moves(ctx, "ui/deep/old.ts", "ui/old.ts")
		g.passes(ctx, "ui/old.ts", oldTS)
	})
}

func TestGate_AMoveOutOfTheBoundaryAndBack(t *testing.T) {
	moving(t, func(t *testing.T, g gated, ctx context.Context) {
		back := "app"
		if g.overlayAt(ctx).AppliesAtEnd() {
			back = "app/back" // the folder itself is on the disk until then
		}
		g.moves(ctx, "app", "tmp")
		g.moves(ctx, "tmp", back)
		g.passes(ctx, back+"/old.go", "package app\n\nimport \"example.com/m/store\"\n\nvar _ = store.S\nvar _ = 1\n")
		// What was never under it brings its crossing for the first time.
		g.moves(ctx, "shared/s.ts", "shared/s2.ts")
		_, err := g.FSRename(ctx, FSRenameRequest{Path: "shared/s2.ts", NewPath: "ui/s.ts"})
		g.refuses(err, "secret/k.ts")
	})
}

func TestGate_AMovedGoPackage(t *testing.T) {
	moving(t, func(t *testing.T, g gated, ctx context.Context) {
		g.moves(ctx, "app", "app2")
		g.moves(ctx, "app2", "app/inner")
		g.passes(ctx, "app/inner/old.go", "package app\n\nimport \"example.com/m/store\"\n\nvar _ = store.S\nvar _ = 1\n")
		// The package is the unit: another file of it may use the same.
		g.passes(ctx, "app/inner/a.go", "package app\n\nimport _ \"example.com/m/store\"\n")
		_, err := g.put(ctx, "app/inner/a.go", "package app\n\nimport _ \"example.com/m/store/deep\"\n")
		g.refuses(err, "store/deep")
		_, err = g.put(ctx, "app/inner/clean/c.go", "package clean\n\nimport _ \"example.com/m/store\"\n")
		g.refuses(err, "store")
	})
}

func TestGate_AMovedFileInFinalPatches(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	g.overlayAt(ctx).SetAppliesAtEnd(true)
	g.moves(ctx, "ui/old.ts", "ui/deep/old.ts")
	patch := func(replace string) error {
		return g.ApplyPatchesToStaged(ctx, []patches.Patch{{Type: patches.TypeFileSearchReplace, Path: "ui/deep/old.ts",
			Search: "import { k } from '../secret/k';", Replace: replace}})
	}
	g.refuses(patch("import { k } from '../../secret/k2';"), "secret/k2.ts")
	if err := patch("import { k } from '../../secret/k';"); err != nil {
		t.Error(err)
	}
}

func TestGate_AMovedFileAndLayers(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	g.overlayAt(ctx).SetAppliesAtEnd(true)
	g.moves(ctx, "ui/old.ts", "ui/older.ts")
	layer := g.ForkLayer(ctx)
	child := WithLayer(ctx, layer)
	g.passes(child, "ui/older.ts", oldTS) // moved by its owner
	g.moves(child, "app/old.go", "app/x/old.go")
	g.passes(child, "app/x/old.go", "package x\n\nimport _ \"example.com/m/store\"\n")
	_, err := g.put(ctx, "app/x/n.go", "package x\n\nimport _ \"example.com/m/store\"\n")
	g.refuses(err, "store") // the owner has not got it yet
	if _, err := layer.Commit(); err != nil {
		t.Fatal(err)
	}
	g.passes(ctx, "app/x/old.go", "package x\n\nimport _ \"example.com/m/store\"\n\nvar _ = 1\n")

	dropped := g.ForkLayer(ctx)
	g.moves(WithLayer(ctx, dropped), "ui/older.ts", "ui/gone.ts")
	dropped.Discard()
	_, err = g.put(ctx, "ui/gone.ts", oldTS)
	g.refuses(err, "secret/k.ts")
}

// What a child moved on the disk is moved, whatever becomes of its layer.
func TestGate_AMoveOnTheDiskOutlivesItsLayer(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	g.SetCommitsToDisk(true)
	layer := g.ForkLayer(ctx)
	g.moves(WithLayer(ctx, layer), "ui/old.ts", "ui/deep/old.ts")
	layer.Discard()
	g.passes(ctx, "ui/deep/old.ts", deepTS)
}

// A deleted file's name keeps nothing for the next file.
func TestGate_ADeletedFileTakesItsPastAlong(t *testing.T) {
	moving(t, func(t *testing.T, g gated, ctx context.Context) {
		g.moves(ctx, "ui/old.ts", "ui/older.ts")
		if _, err := g.FSDelete(ctx, FSDeleteRequest{Path: "ui/older.ts"}); err != nil {
			t.Fatal(err)
		}
		_, err := g.put(ctx, "ui/older.ts", oldTS)
		g.refuses(err, "secret/k.ts")
	})
}

// What a file had before it moved may be unknown: then it is not refused for it.
func TestGate_AMoveWhileTheGraphIsNotReady(t *testing.T) {
	g := newGated(t, gateFiles(), RunnerOptions{}, gateDeny)
	ctx := context.Background()
	gateWait = 0
	if _, err := g.FSRename(ctx, FSRenameRequest{Path: "ui/old.ts", NewPath: "ui/deep/old.ts"}); err != nil {
		t.Fatal(err)
	}
	gateWait = 2 * time.Minute
	if note, err := g.put(ctx, "ui/deep/old.ts", deepTS); err != nil || !strings.Contains(note, "before it was moved") {
		t.Errorf("note %q, err %v", note, err)
	}
}

func TestGate_SettingsThatLeadImports(t *testing.T) {
	const again = "were not checked again"
	files := gateFiles()
	files["tsconfig.json"] = `{"compilerOptions":{"paths":{"@/*":["./shared/*"]}}}`
	files["ui/i.ts"] = "import { s } from '@/s';\n"
	files["conf/package.json"] = `{"name":"conf"}`
	files["conf/readme.txt"] = "x\n"
	moving(t, func(t *testing.T, g gated, ctx context.Context) {
		writeUnder(t, g.root, files)
		says := func(what, note string, err error, want string) {
			t.Helper()
			if err != nil || !strings.Contains(note, want) || !strings.Contains(note, again) || !strings.Contains(note, "project_check") {
				t.Errorf("%s: note %q, err %v", what, note, err)
			}
		}
		for rel, content := range map[string]string{
			"tsconfig.json":     `{"compilerOptions":{"paths":{"@/*":["./secret/*"]}}}`,
			"ui/jsconfig.json":  `{}`,
			"tsconfig.app.json": `{}`,
			"package.json":      `{"imports":{"#k":"./secret/k.ts"}}`,
			"go.mod":            "module example.com/m\n\ngo 1.22\n\nreplace example.com/z => ./store\n",
			"go.work":           "go 1.22\n\nuse .\n",
		} {
			note, err := g.put(ctx, rel, content)
			says("write "+rel, note, err, rel)
		}
		moved, err := g.FSRename(ctx, FSRenameRequest{Path: "conf", NewPath: "conf2"})
		if err != nil {
			t.Fatal(err)
		}
		says("move of a folder", moved.Boundaries, err, "conf2/package.json")
		gone, err := g.FSDelete(ctx, FSDeleteRequest{Path: "conf2", Recursive: true})
		if err != nil {
			t.Fatal(err)
		}
		says("delete of a folder", gone.Boundaries, err, "conf2/package.json")
		gone, err = g.FSDelete(ctx, FSDeleteRequest{Path: "tsconfig.json"})
		if err != nil {
			t.Fatal(err)
		}
		says("delete", gone.Boundaries, err, "tsconfig.json")
		g.passes(ctx, "conf/other.json", "{}\n")
	})

	// Nobody is told where no boundary is set.
	g := newGated(t, files, RunnerOptions{}, nil)
	g.passes(context.Background(), "tsconfig.json", "{}\n")
	// A command's change is told of like a tool's.
	g = newGated(t, files, staging, gateDeny)
	ctx := context.Background()
	sh := g.shadow(ctx)
	writeUnder(t, sh.Root(), map[string]string{"tsconfig.json": "{}\n"})
	if staged, note := sh.collect(ctx, g.overlayAt(ctx), g.fsTools.At(ctx)); len(staged) != 1 || !strings.Contains(note, again) {
		t.Errorf("staged %v, note %q", staged, note)
	}
}

func TestGate_CodeWhoseImportsAreNotRead(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	for rel, text := range map[string]string{"ui/A.vue": "import { k } from '../secret/k'\n", "ui/B.svelte": "import '../secret/k'\n", "ui/C.java": "import secret.K;\n\nclass C {}\n"} {
		if note, err := g.put(ctx, rel, text); err != nil || !strings.Contains(note, "not checked in "+rel) || !strings.Contains(note, "not read") {
			t.Errorf("%s: note %q, err %v", rel, note, err)
		}
	}
	// Nothing there can cross a boundary.
	g.passes(ctx, "secret/A.vue", "import '../ui/a'\n")
	g.passes(ctx, "shared/A.vue", "import '../secret/k'\n")
	g.passes(ctx, "ui/page.css", "@import '../secret/k.css';\n")
}

func TestGate_TheWayOutFits(t *testing.T) {
	opts := staging
	opts.DisableASTGate = true
	g := newGated(t, gateFiles(), opts, gateDeny)
	ctx := context.Background()
	_, err := g.put(ctx, "ui/dist/a.ts", "export {};\n")
	g.refuses(err, "a folder the checks read")
	if strings.Contains(err.Error(), "Go through") {
		t.Errorf("the way round a boundary for a hidden file: %v", err)
	}
	_, err = g.put(ctx, "ui/big.ts", strings.Repeat("// xxxxxxxx\n", 60000))
	g.refuses(err, "Split")
	// A line that looks like an import in a text that does not parse.
	_, err = g.put(ctx, "ui/a.ts", "const s = `;\n"+crossingTS+"function (\n")
	g.refuses(err, "does not parse")
	_, err = g.put(ctx, "ui/a.ts", crossingTS)
	g.refuses(err)
	if strings.Contains(err.Error(), "parse") {
		t.Errorf("a text that parses: %v", err)
	}
}

func TestShadow_AMoveByACommandIsSentToTheTool(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	sh := g.shadow(ctx)
	if err := os.Rename(filepath.Join(sh.Root(), "ui", "old.ts"), filepath.Join(sh.Root(), "ui", "older.ts")); err != nil {
		t.Fatal(err)
	}
	if _, note := sh.collect(ctx, g.overlayAt(ctx), g.fsTools.At(ctx)); !strings.Contains(note, "fs.rename") {
		t.Errorf("note %q", note)
	}
	sh = g.shadow(ctx)
	writeUnder(t, sh.Root(), map[string]string{"ui/a.ts": crossingTS})
	if _, note := sh.collect(ctx, g.overlayAt(ctx), g.fsTools.At(ctx)); strings.Contains(note, "fs.rename") || !strings.Contains(note, "ui/a.ts:1") {
		t.Errorf("a file that was there: %q", note)
	}
}

// One call waits no longer than its time, however many files it has.
func TestGate_OneCallHasOneTime(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	was := gateCallWait
	t.Cleanup(func() { gateCallWait = was })
	asked := 0
	g.onGateGraph = func(string) {
		if asked++; asked == 2 {
			gateCallWait = 0
		}
	}
	ctx := context.Background()
	sh := g.shadow(ctx)
	writeUnder(t, sh.Root(), map[string]string{"ui/a.ts": crossingTS, "ui/b.ts": "export {};\n", "ui/c.ts": crossingTS, "ui/d.ts": crossingTS})
	staged, note := sh.collect(ctx, g.overlayAt(ctx), g.fsTools.At(ctx))
	if !reflect.DeepEqual(staged, []string{"ui/b.ts", "ui/c.ts", "ui/d.ts"}) || !strings.Contains(note, "ui/a.ts:1 would import") ||
		!strings.Contains(note, "2 files") || !strings.Contains(note, "ui/c.ts") {
		t.Errorf("staged %v, note %q", staged, note)
	}
	// The next call has its own.
	gateCallWait = was
	_, err := g.put(ctx, "ui/c.ts", crossingTS+"// more\n")
	g.refuses(err, "secret/k.ts")
}

// A final is one change: refused for one file, it leaves none of the others.
func TestGate_ARefusedFinalStagesNothing(t *testing.T) {
	g := newGated(t, gateFiles(), staging, gateDeny)
	ctx := context.Background()
	err := g.ApplyPatchesToStaged(ctx, []patches.Patch{
		{Type: patches.TypeFileSearchReplace, Path: "shared/s.ts", Search: "export const s = k;", Replace: "export const s = 2;"},
		{Type: patches.TypeFileSearchReplace, Path: "ui/a.ts", Search: "export const a = 1;", Replace: "import '../secret/k';"},
	})
	g.refuses(err, "The change was not made")
	if got := g.StagedFileContent(ctx); len(got) != 0 {
		t.Errorf("staged: %v", got)
	}
}
