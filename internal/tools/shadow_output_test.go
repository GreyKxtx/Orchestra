package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeUnder(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A build in a preview writes its output into the shadow. What the project's
// .gitignore names is no edit of the turn: it used to come back as hundreds of
// staged files for the user to accept.
func TestShadow_WhatGitIgnoresIsNotStaged(t *testing.T) {
	r, root := newShadowRunner(t)
	ctx := context.Background()
	writeUnder(t, root, map[string]string{
		".gitignore":          "dist/\n*.log\n/out\n",
		"web/.gitignore":      ".next/\n!keep.log\n",
		"dist/old.js":         "before\n",
		"web/src/page.js":     "page\n",
		"cmd/out/main.go":     "package main\n",
		"dist/untouched.html": "<html>\n",
	})
	sh, err := r.shadowFor(r.overlayAt(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if err := sh.sync(r.overlayAt(ctx)); err != nil {
		t.Fatal(err)
	}
	writeUnder(t, sh.Root(), map[string]string{
		"dist/old.js":        "after\n",
		"dist/new/app.js":    "built\n",
		"debug.log":          "noise\n",
		"out/bundle.js":      "built\n",
		"web/.next/build.js": "built\n",
		"web/keep.log":       "wanted\n",
		"cmd/out/main.go":    "package main // changed\n",
		"web/src/page.js":    "changed\n",
	})
	staged, note := sh.collect(context.Background(), r.overlayAt(ctx), r.fsTools)
	want := []string{"cmd/out/main.go", "web/keep.log", "web/src/page.js"}
	if strings.Join(staged, " ") != strings.Join(want, " ") {
		t.Errorf("staged %v, want %v", staged, want)
	}
	got := r.StagedFileContent(ctx)
	if len(got) != len(want) {
		t.Errorf("the turn's edits are %v, want %v", got, want)
	}
	if !strings.Contains(note, ".gitignore") || !strings.Contains(note, "dist/new/app.js") {
		t.Errorf("the note does not say what was left behind: %q", note)
	}
	if strings.Contains(note, "deleted") {
		t.Errorf("nothing was deleted: %q", note)
	}
	// Said once: the next command did not write them again.
	if _, note := sh.collect(context.Background(), r.overlayAt(ctx), r.fsTools); note != "" {
		t.Errorf("a command that changed nothing is told: %q", note)
	}
	// The output stays for the commands after this one.
	if err := sh.sync(r.overlayAt(ctx)); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(sh.Root(), "dist", "new", "app.js")); string(data) != "built\n" {
		t.Errorf("the build output is gone from the shadow: %q", data)
	}
}

// The .gitignore that counts is the turn's: a project scaffolded in the
// preview has none on disk yet. And a file the turn itself staged stays the
// turn's, ignored or not.
func TestShadow_TheTurnsOwnGitignoreAndEditsCount(t *testing.T) {
	r, _ := newShadowRunner(t)
	ctx := context.Background()
	for path, content := range map[string]string{".gitignore": "build/\n.env\n", ".env": "A=1\n"} {
		if _, err := r.FSWrite(ctx, FSWriteRequest{Path: path, Content: content, MustNotExist: true}); err != nil {
			t.Fatalf("stage %s: %v", path, err)
		}
	}
	sh, err := r.shadowFor(r.overlayAt(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if err := sh.sync(r.overlayAt(ctx)); err != nil {
		t.Fatal(err)
	}
	writeUnder(t, sh.Root(), map[string]string{"build/app.js": "built\n", ".env": "A=2\n"})
	staged, _ := sh.collect(context.Background(), r.overlayAt(ctx), r.fsTools)
	if strings.Join(staged, " ") != ".env" {
		t.Errorf("staged %v, want only .env", staged)
	}
	if got := r.StagedFileContent(ctx)[".env"]; got != "A=2\n" {
		t.Errorf("the turn's own .env = %q, want the command's change to it", got)
	}
}

// The clock of a file system moves in steps (some milliseconds on Linux): a
// command that writes a file in the step it was copied in leaves the file's
// size and time as they were, and the edit still counts. A file nothing wrote
// is not reported for having been copied late, ignored or not.
func TestShadow_AWriteInTheSameClockStepIsSeen(t *testing.T) {
	r, root := newShadowRunner(t)
	ctx := context.Background()
	writeUnder(t, root, map[string]string{".gitignore": ".env\n", ".env": "A=1\n", "same.txt": "one\n", "kept.txt": "one\n"})
	sh, err := r.shadowFor(r.overlayAt(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if err := sh.sync(r.overlayAt(ctx)); err != nil {
		t.Fatal(err)
	}
	copied := sh.shadow["same.txt"].modTime
	writeUnder(t, sh.Root(), map[string]string{"same.txt": "two\n"})
	if err := os.Chtimes(filepath.Join(sh.Root(), "same.txt"), copied, copied); err != nil {
		t.Fatal(err)
	}
	// The command started in the step the last file was copied in.
	sh.synced = copied
	staged, note := sh.collect(context.Background(), r.overlayAt(ctx), r.fsTools)
	if strings.Join(staged, " ") != "same.txt" {
		t.Errorf("staged %v, want same.txt", staged)
	}
	if got := r.StagedFileContent(ctx)["same.txt"]; got != "two\n" {
		t.Errorf("same.txt = %q, want the command's version", got)
	}
	if strings.Contains(note, ".env") {
		t.Errorf("a file nothing wrote is reported: %q", note)
	}
}

// A build writes thousands of files; the note names a few and counts the rest.
func TestShadow_TheNoteOnIgnoredFilesIsShort(t *testing.T) {
	r, root := newShadowRunner(t)
	ctx := context.Background()
	writeUnder(t, root, map[string]string{".gitignore": "dist/\n"})
	sh, err := r.shadowFor(r.overlayAt(ctx))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for i := 0; i < 200; i++ {
		files["dist/chunk-"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+strings.Repeat("y", i/26)+".js"] = "built\n"
	}
	writeUnder(t, sh.Root(), files)
	_, note := sh.collect(context.Background(), r.overlayAt(ctx), r.fsTools)
	if len(note) > 600 || !strings.Contains(note, "more") {
		t.Errorf("a note of %d bytes for %d ignored files: %.300q", len(note), len(files), note)
	}
}

// Whatever kept the shadow from being made once — a full disk, a workspace
// that was too large — may be gone at the next command. It used to be the
// answer until the core restarted.
func TestShadow_AFailureIsNotRemembered(t *testing.T) {
	r, root := newShadowRunner(t)
	ctx := context.Background()
	missing := filepath.Join(root, "no-such-dir")
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, missing)
	}
	if _, err := r.shadowFor(r.overlayAt(ctx)); err == nil {
		t.Fatal("a shadow was made in a directory that does not exist")
	}
	tmp := t.TempDir()
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, tmp)
	}
	if _, err := r.shadowFor(r.overlayAt(ctx)); err != nil {
		t.Errorf("the temp directory is back, and the shadow is still refused: %v", err)
	}
	r.ClearStaged()

	r2, root2 := newShadowRunner(t)
	prev := shadowMaxFiles
	shadowMaxFiles = 2
	t.Cleanup(func() { shadowMaxFiles = prev })
	writeUnder(t, root2, map[string]string{"b.txt": "b", "c.txt": "c"})
	if _, err := r2.shadowFor(r2.overlayAt(ctx)); err == nil {
		t.Fatal("a workspace past the limit was copied")
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "orchestra-shadow-*")); len(left) != 1 {
		t.Errorf("the refused copy left its directory: %v", left)
	}
	if err := os.Remove(filepath.Join(root2, "c.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := r2.shadowFor(r2.overlayAt(ctx)); err != nil {
		t.Errorf("the workspace fits now, and is still refused: %v", err)
	}
}

// A command may write a file whose syntax cannot be checked, like write may,
// and its note says so. So it does when the turn has ended by then.
func TestShadow_SaysThatTheSyntaxWasNotChecked(t *testing.T) {
	deep := strings.Repeat("{a:", 5_000) + "1" + strings.Repeat("}", 5_000) + "\n"
	over, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tc := range map[string]struct {
		ctx  context.Context
		want string
	}{
		"in the turn":    {context.Background(), "syntax not checked: deep.ts: treeparse:"},
		"after the turn": {over, "syntax not checked: deep.ts: context canceled, ok.ts: context canceled"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := newShadowRunner(t)
			overlay := r.overlayAt(context.Background())
			sh, err := r.shadowFor(overlay)
			if err != nil {
				t.Fatal(err)
			}
			if err := sh.sync(overlay); err != nil {
				t.Fatal(err)
			}
			writeUnder(t, sh.Root(), map[string]string{"deep.ts": deep, "ok.ts": "let a = 1\n", "a.txt": "b\n"})
			staged, note := sh.collect(tc.ctx, overlay, r.fsTools)
			if len(staged) != 3 || !strings.Contains(note, tc.want) || strings.Contains(note, "a.txt:") {
				t.Errorf("staged %v: %s", staged, note)
			}
			if name == "in the turn" && strings.Contains(note, "ok.ts:") {
				t.Errorf("a file that was checked: %s", note)
			}
		})
	}
}
