package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// recorded is a turn's overlay over the given files that records what the turn
// changes, and a client that writes through it.
func recorded(t *testing.T, disk map[string]string, exclude ...string) (*Client, *Overlay, string) {
	t.Helper()
	root := t.TempDir()
	for rel, text := range disk {
		writeFileAt(t, root, rel, text)
	}
	o := NewOverlay(root, OverlayOptions{DryRun: true})
	o.RecordFiles(exclude)
	return NewClient(root, exclude, o), o, root
}

// filesSay renders what a turn changed, one line a file: "-" is no file, "?" a
// text that is not known.
func filesSay(files []TurnFile) string {
	side := func(exists, known bool, text string) string {
		switch {
		case !exists:
			return "-"
		case !known:
			return "?"
		}
		return fmt.Sprintf("%q", text)
	}
	lines := make([]string, 0, len(files))
	for _, f := range files {
		lines = append(lines, f.Path+": "+side(f.Existed, f.Known, f.Before)+" > "+side(f.Exists, f.Known, f.After))
	}
	return strings.Join(lines, "\n")
}

func wantFiles(t *testing.T, o *Overlay, want ...string) {
	t.Helper()
	if got := filesSay(o.TurnFiles()); got != strings.Join(want, "\n") {
		t.Errorf("the turn changed\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

func lowerTurnLimits(t *testing.T, file, all int64) {
	t.Helper()
	wasFile, wasAll := turnFileMaxBytes, turnFilesMaxBytes
	turnFileMaxBytes, turnFilesMaxBytes = file, all
	t.Cleanup(func() { turnFileMaxBytes, turnFilesMaxBytes = wasFile, wasAll })
}

func TestTurnFiles_AllOfThemHaveALimit(t *testing.T) {
	lowerTurnLimits(t, 100, 35)
	_, o, _ := recorded(t, map[string]string{"a.txt": "0123456789", "b.txt": "0123456789"})
	stage(t, o, "a.txt", "abcdefghij")
	stage(t, o, "b.txt", "abcdefghijk")
	wantFiles(t, o, `a.txt: "0123456789" > "abcdefghij"`, "b.txt: ? > ?")

	// What b.txt became is held as soon as there is room for it.
	stage(t, o, "b.txt", "short")
	wantFiles(t, o, `a.txt: "0123456789" > "abcdefghij"`, `b.txt: "0123456789" > "short"`)
	// And a file that is back as it was takes nothing for its second text.
	stage(t, o, "a.txt", "0123456789")
	stage(t, o, "b.txt", "abcdefghij")
	wantFiles(t, o, `b.txt: "0123456789" > "abcdefghij"`)
}

func TestTurnFiles_AFileOverTheLimitStaysUnknown(t *testing.T) {
	lowerTurnLimits(t, 10, 100)
	_, o, _ := recorded(t, map[string]string{"big.txt": "01234567890", "grows.txt": "small"})
	stage(t, o, "big.txt", "one")
	stage(t, o, "big.txt", "two")
	stage(t, o, "grows.txt", "01234567890")
	wantFiles(t, o, "big.txt: ? > ?", "grows.txt: ? > ?")
	stage(t, o, "grows.txt", "small again")
	stage(t, o, "grows.txt", "less")
	wantFiles(t, o, "big.txt: ? > ?", `grows.txt: "small" > "less"`)
}

func TestTurnFiles_NothingIsKeptOnceTheTurnIsOver(t *testing.T) {
	_, o, _ := recorded(t, map[string]string{"a.txt": "disk\n"})
	stage(t, o, "a.txt", "turn\n")
	o.StopFiles()
	stage(t, o, "b.txt", "late\n")
	wantFiles(t, o)
	if len(o.files.byKey) != 0 || o.files.bytes != 0 {
		t.Errorf("%d file(s), %d byte(s) are still held", len(o.files.byKey), o.files.bytes)
	}
	// The next message of the chat goes on over the same overlay.
	o.CarryStaged()
	wantFiles(t, o)
	stage(t, o, "a.txt", "next\n")
	wantFiles(t, o, `a.txt: "turn\n" > "next\n"`)
	o.CarryStaged()
	if len(o.files.byKey) != 0 || o.files.bytes != 0 {
		t.Error("a new turn holds the texts of the last one")
	}
}

// What the bytes add up to is what is held, whatever happened to the files.
func TestTurnFiles_TheCountOfBytesHolds(t *testing.T) {
	c, o, _ := recorded(t, map[string]string{"a.txt": "disk\n", "d/b.txt": "disk b\n"})
	o.SetCommitsToDisk(true)
	ctx := context.Background()
	for i := range 5 {
		stage(t, o, "a.txt", strings.Repeat("x", i))
		stage(t, o, "new.txt", strings.Repeat("y", i))
	}
	if _, err := c.Rename(ctx, FSRenameRequest{Path: "d", NewPath: "e"}); err != nil {
		t.Fatal(err)
	}
	o.DropStaged("new.txt")
	stage(t, o, "a.txt", "disk\n")
	wantFiles(t, o, `d/b.txt: "disk b\n" > -`, `e/b.txt: - > "disk b\n"`)
	wantCounted(t, o)
	// Written, and written back.
	commit(t, c, o, "a.txt", "other\n")
	wantCounted(t, o)
	commit(t, c, o, "a.txt", "disk\n")
	wantCounted(t, o)
	stage(t, o, "a.txt", "waits\n")
	wantCounted(t, o)
	o.DropStaged("a.txt")
	wantCounted(t, o)
	wantFiles(t, o, `d/b.txt: "disk b\n" > -`, `e/b.txt: - > "disk b\n"`)
}

// wantCounted compares the bytes the turn holds with those it counts.
func wantCounted(t *testing.T, o *Overlay) {
	t.Helper()
	var held int64
	for _, f := range o.files.byKey {
		held += int64(len(f.before.text) + len(f.after.text))
		if f.written != nil && (!f.after.held || f.written.text != f.after.text) {
			held += int64(len(f.written.text))
		}
		if f.same() && (f.after.text != "" || f.written != nil && f.written.text != "") {
			t.Errorf("%s is back as it was and is held twice", f.path)
		}
	}
	if held != o.files.bytes {
		t.Errorf("%d bytes are held, %d are counted", held, o.files.bytes)
	}
}

// A folder that is deleted in the overlay alone is read no further than the
// limit, like one that is deleted on the disk.
func TestTurnFiles_AStagedDeleteReadsNoMoreThanTheLimit(t *testing.T) {
	lowerTurnLimits(t, 10, 1000)
	was := turnHashMaxBytes
	turnHashMaxBytes = 250
	t.Cleanup(func() { turnHashMaxBytes = was })
	disk := map[string]string{}
	for i := range 5 {
		disk[fmt.Sprintf("d/%d.txt", i)] = strings.Repeat("x", 100)
	}
	for name, onDisk := range map[string]bool{"in the overlay": false, "on the disk": true} {
		t.Run(name, func(t *testing.T) {
			c, o, _ := recorded(t, disk)
			o.SetCommitsToDisk(onDisk)
			o.SetAppliesAtEnd(!onDisk)
			if _, err := c.Delete(context.Background(), FSDeleteRequest{Path: "d", Recursive: true}); err != nil {
				t.Fatal(err)
			}
			wantFiles(t, o, "d/0.txt: ? > -", "d/1.txt: ? > -", "d/2.txt: ? > -", "d/3.txt: ? > -", "d/4.txt: ? > -")
			read := 0
			for _, f := range o.files.byKey {
				if f.before.hash != "" {
					read++
				}
			}
			if read != 2 {
				t.Errorf("%d files of 100 bytes were read, want the 2 that fit in 250", read)
			}
		})
	}
}

func TestTurnFiles_NamesThatDifferByCaseAreOneFile(t *testing.T) {
	if !caseInsensitive(t) {
		t.Skip("case tells files apart here")
	}
	c, o, _ := recorded(t, map[string]string{"src/App.txt": "disk\n"})
	stage(t, o, "SRC/app.txt", "one\n")
	stage(t, o, "src/APP.txt", "two\n")
	wantFiles(t, o, `src/App.txt: "disk\n" > "two\n"`)
	o.SetCommitsToDisk(true)
	if _, err := c.Delete(context.Background(), FSDeleteRequest{Path: "SRC", Recursive: true}); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, o, `src/App.txt: "disk\n" > -`)
}

func TestTurnFiles_AFileBecomesAFolderAndBack(t *testing.T) {
	c, o, _ := recorded(t, map[string]string{"a": "file\n"})
	o.SetCommitsToDisk(true)
	ctx := context.Background()
	commit := func(path, text string) {
		t.Helper()
		stage(t, o, path, text)
		if _, err := c.CommitStagedPath(ctx, path, false); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(path string) {
		t.Helper()
		if _, err := c.Delete(ctx, FSDeleteRequest{Path: path, Recursive: true}); err != nil {
			t.Fatal(err)
		}
	}
	remove("a")
	commit("a/b.txt", "inside\n")
	wantFiles(t, o, `a: "file\n" > -`, `a/b.txt: - > "inside\n"`)
	remove("a")
	commit("a", "file\n")
	wantFiles(t, o)
	commit("a", "other\n")
	wantFiles(t, o, `a: "file\n" > "other\n"`)
}

// A deleted folder of dependencies or of a build's output is no edit of the
// project, and it would take the room the texts of the project need.
func TestTurnFiles_ExcludedFolders(t *testing.T) {
	c, o, _ := recorded(t, map[string]string{
		"dist/out.js": "built\n", "web/dist/out.js": "built\n", "web/a.js": "source\n", ".orchestra/plan.md": "plan\n",
	}, "dist")
	o.SetCommitsToDisk(true)
	ctx := context.Background()
	for _, dir := range []string{"dist", "web"} {
		if _, err := c.Delete(ctx, FSDeleteRequest{Path: dir, Recursive: true}); err != nil {
			t.Fatal(err)
		}
	}
	stage(t, o, ".orchestra/plan.md", "another plan\n")
	wantFiles(t, o, `web/a.js: "source\n" > -`)
	// One the turn wrote itself is named.
	stage(t, o, "dist/mine.js", "x\n")
	wantFiles(t, o, `dist/mine.js: - > "x\n"`, `web/a.js: "source\n" > -`)
	// A folder that comes out of an excluded one is new to the project.
	writeFileAt(t, o.root, "dist/lib/l.js", "lib\n")
	if _, err := c.Rename(ctx, FSRenameRequest{Path: "dist/lib", NewPath: "lib"}); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, o, `dist/lib/l.js: "lib\n" > -`, `dist/mine.js: - > "x\n"`, `lib/l.js: - > "lib\n"`, `web/a.js: "source\n" > -`)
}

func writeFileAt(t *testing.T, root, rel, text string) {
	t.Helper()
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Workers side by side: what each committed is the turn's, one that lost a file
// to another left nothing, and a delete that reached the disk at once is told
// though its layer was dropped.
func TestTurnFiles_WorkersSideBySide(t *testing.T) {
	disk := map[string]string{"shared.txt": "disk\n"}
	const workers = 8
	for i := range workers {
		disk[fmt.Sprintf("gone%d.txt", i)] = "bye\n"
	}
	c, o, _ := recorded(t, disk)
	o.SetCommitsToDisk(true)
	won := make([]bool, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			layer := o.Fork()
			ctx := WithOverlay(context.Background(), layer)
			for _, path := range []string{"shared.txt", fmt.Sprintf("own%d.txt", i)} {
				text := fmt.Sprintf("worker %d\n", i)
				if err := layer.stageFile(ctx, nil, path, text, fsutil.ComputeSHA256([]byte(text))); err != nil {
					t.Error(err)
				}
			}
			if _, err := c.Delete(ctx, FSDeleteRequest{Path: fmt.Sprintf("gone%d.txt", i)}); err != nil {
				t.Error(err)
			}
			_ = o.TurnFiles()
			_, err := layer.Commit()
			won[i] = err == nil
		})
	}
	wg.Wait()
	var want []string
	for i := range workers {
		want = append(want, fmt.Sprintf(`gone%d.txt: "bye\n" > -`, i))
	}
	for i, ok := range won {
		if ok {
			want = append(want, fmt.Sprintf(`own%d.txt: - > "worker %d\n"`, i, i))
		}
	}
	// One that began after another had committed goes on from its text, so there
	// may be several; the last one's is what is staged.
	shared, ok := o.StagedFileContent()["shared.txt"]
	if !ok {
		t.Fatal("no worker committed")
	}
	wantFiles(t, o, append(want, fmt.Sprintf(`shared.txt: "disk\n" > %q`, shared))...)
}
