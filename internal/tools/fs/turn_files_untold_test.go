package fs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// linkTo makes rel a link to the folder target, both in root.
func linkTo(t *testing.T, root, target, rel string) {
	t.Helper()
	from, to := filepath.Join(root, filepath.FromSlash(rel)), filepath.Join(root, filepath.FromSlash(target))
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", from, to).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(to, from); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, c *Client, o *Overlay, path, text string) {
	t.Helper()
	stage(t, o, path, text)
	if _, err := c.CommitStagedPath(context.Background(), path, false); err != nil {
		t.Fatal(err)
	}
}

// A delete or a rename that failed, and a rename that was taken back, changed
// nothing: whatever the files are, and whatever is held of them.
func TestTurnFiles_WhatWasNotDoneIsNoChange(t *testing.T) {
	disk := map[string]string{"outside/o.txt": "o\n", "d/big.txt": strings.Repeat("b", 200), "d/bin": "\x00\x01"}
	for _, name := range []string{"1", "2", "3", "4"} {
		disk["d/"+name+".txt"] = "0123456789"
	}
	for name, limits := range map[string][2]int64{"room for some": {100, 35}, "room for none": {100, 0}, "room for all": {1000, 10000}} {
		t.Run(name, func(t *testing.T) {
			lowerTurnLimits(t, limits[0], limits[1])
			c, o, root := recorded(t, disk)
			linkTo(t, root, "outside", "d/link")
			o.SetCommitsToDisk(true)
			ctx := context.Background()
			if _, err := c.Delete(ctx, FSDeleteRequest{Path: "d"}); err == nil {
				t.Fatal("a folder that is not empty was deleted")
			}
			wantFiles(t, o)
			if _, err := c.Rename(ctx, FSRenameRequest{Path: "d", NewPath: "d/below"}); err == nil {
				t.Fatal("a folder was moved into itself")
			}
			wantFiles(t, o)
			for _, move := range [][2]string{{"d", "e"}, {"e", "f"}, {"f", "d"}, {"d/big.txt", "big2.txt"}, {"big2.txt", "d/big.txt"}} {
				if _, err := c.Rename(ctx, FSRenameRequest{Path: move[0], NewPath: move[1]}); err != nil {
					t.Fatal(err)
				}
			}
			wantFiles(t, o)

			// What was done is told, though the failed tries came before it.
			if _, err := c.Delete(ctx, FSDeleteRequest{Path: "d/big.txt"}); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Delete(ctx, FSDeleteRequest{Path: "d/link"}); err != nil {
				t.Fatal(err)
			}
			big := "?"
			if limits[0] > 200 {
				big = strconv.Quote(disk["d/big.txt"])
			}
			wantFiles(t, o, "d/big.txt: "+big+" > -", "d/link: ? > -")
		})
	}
}

// A file whose text is too large to hold is compared all the same.
func TestTurnFiles_ALargeFileThatIsBackAsItWas(t *testing.T) {
	lowerTurnLimits(t, 100, 1000)
	large := strings.Repeat("b", 200)
	c, o, _ := recorded(t, map[string]string{"big.txt": large, "gone.txt": large})
	o.SetCommitsToDisk(true)
	stage(t, o, "big.txt", large+"more")
	wantFiles(t, o, "big.txt: ? > ?")
	stage(t, o, "big.txt", large)
	wantFiles(t, o)
	if _, err := c.Delete(context.Background(), FSDeleteRequest{Path: "gone.txt"}); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, o, "gone.txt: ? > -")
	commit(t, c, o, "gone.txt", large)
	wantFiles(t, o)
}

// What somebody else wrote into a file between two changes of the turn is
// nobody's to tell apart afterwards: the file stays, and its texts are not told.
func TestTurnFiles_SomebodyElseWroteInBetween(t *testing.T) {
	const person = "ONE\ntwo\nPERSON\n"
	ctx := context.Background()
	for name, change := range map[string]struct {
		do   func(c *Client, o *Overlay) error
		want string
	}{
		"staged and committed": {func(c *Client, o *Overlay) error {
			if err := o.stageFile(ctx, nil, "a.txt", "ONE\nTWO\nPERSON\n", fsutil.ComputeSHA256([]byte("ONE\nTWO\nPERSON\n"))); err != nil {
				return err
			}
			_, err := c.CommitStagedPath(ctx, "a.txt", false)
			return err
		}, "a.txt: ? > ?"},
		"written back as it was": {func(c *Client, o *Overlay) error {
			return o.stageFile(ctx, nil, "a.txt", "one\ntwo\n", fsutil.ComputeSHA256([]byte("one\ntwo\n")))
		}, "a.txt: ? > ?"},
		"a task's": {func(_ *Client, o *Overlay) error {
			layer := o.Fork()
			if err := layer.stageFile(ctx, nil, "a.txt", "task\n", fsutil.ComputeSHA256([]byte("task\n"))); err != nil {
				return err
			}
			_, err := layer.Commit()
			return err
		}, "a.txt: ? > ?"},
		"straight to the disk": {func(c *Client, _ *Overlay) error {
			straight := *c
			straight.Overlay = o2(c.Overlay)
			_, err := straight.Write(ctx, FSWriteRequest{Path: "a.txt", Content: "straight\n", FileHash: fsutil.ComputeSHA256([]byte(person))})
			return err
		}, "a.txt: ? > ?"},
		"deleted": {func(c *Client, _ *Overlay) error {
			_, err := c.Delete(ctx, FSDeleteRequest{Path: "a.txt"})
			return err
		}, "a.txt: ? > -"},
		"renamed": {func(c *Client, _ *Overlay) error {
			_, err := c.Rename(ctx, FSRenameRequest{Path: "a.txt", NewPath: "b.txt"})
			return err
		}, "a.txt: ? > -\nb.txt: - > \"ONE\\ntwo\\nPERSON\\n\""},
	} {
		t.Run(name, func(t *testing.T) {
			c, o, root := recorded(t, map[string]string{"a.txt": "one\ntwo\n"})
			o.SetCommitsToDisk(true)
			commit(t, c, o, "a.txt", "ONE\ntwo\n")
			writeFileAt(t, root, "a.txt", person)
			// After the turn's last change nobody looks.
			wantFiles(t, o, `a.txt: "one\ntwo\n" > "ONE\ntwo\n"`)
			if err := change.do(c, o); err != nil {
				t.Fatal(err)
			}
			wantFiles(t, o, strings.Split(change.want, "\n")...)
			// For good.
			commit(t, c, o, "a.txt", "last\n")
			wantFiles(t, o, append([]string{"a.txt: ? > ?"}, strings.Split(change.want, "\n")[1:]...)...)
		})
	}
}

// o2 is o for a client that writes to the disk at once.
func o2(o *Overlay) *Overlay {
	o.mu.Lock()
	o.DryRun = false
	o.mu.Unlock()
	return o
}

// The later edit is thrown away: what the turn left is what it had written to
// the disk, not what somebody wrote there since.
func TestTurnFiles_ADiscardedEditOverAWrittenOne(t *testing.T) {
	c, o, root := recorded(t, map[string]string{"a.txt": "disk\n"})
	o.SetCommitsToDisk(true)
	commit(t, c, o, "a.txt", "written\n")
	stage(t, o, "a.txt", "not yet\n")
	writeFileAt(t, root, "a.txt", "a person\n")
	o.DropStaged("a.txt")
	wantFiles(t, o, `a.txt: "disk\n" > "written\n"`)
}

// One file has one entry, by its own path, whichever way it was reached.
func TestTurnFiles_AFileReachedByTwoPathsIsOne(t *testing.T) {
	c, o, root := recorded(t, map[string]string{"real/a.txt": "disk\n", "real/b.txt": "b\n"})
	linkTo(t, root, "real", "link")
	o.SetCommitsToDisk(true)
	ctx := context.Background()
	commit(t, c, o, "link/a.txt", "through\n")
	wantFiles(t, o, `real/a.txt: "disk\n" > "through\n"`)
	commit(t, c, o, "real/a.txt", "itself\n")
	commit(t, c, o, "link/sub/new.txt", "new\n")
	wantFiles(t, o, `real/a.txt: "disk\n" > "itself\n"`, `real/sub/new.txt: - > "new\n"`)
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "link/b.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Delete(ctx, FSDeleteRequest{Path: "link"}); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, o, "link: ? > -", `real/a.txt: "disk\n" > "itself\n"`, `real/b.txt: "b\n" > -`, `real/sub/new.txt: - > "new\n"`)
}

// A checkpoint is a file anybody can write: what it names outside the project is
// not looked at.
func TestTurnFiles_ACheckpointsPathStaysInTheProject(t *testing.T) {
	_, o, root := recorded(t, map[string]string{"in/a.txt": "disk\n"})
	outside := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-secret.txt")
	if err := os.WriteFile(outside, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })
	rel := "../" + filepath.Base(outside)
	o.OwnStaged([]StagedSnapshot{{Path: rel, Content: "secret\n", DiskHash: "h"}})
	wantFiles(t, o)
	o.RestoreStaged([]StagedSnapshot{{Path: rel, Content: "x\n", DiskHash: fsutil.ComputeSHA256([]byte("secret\n"))}})
	wantFiles(t, o)
}
