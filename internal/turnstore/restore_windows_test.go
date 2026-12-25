package turnstore

import (
	"context"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// openHeld opens a file as an editor may: others read and write it, nobody
// replaces or deletes it.
func openHeld(t *testing.T, path string) *os.File {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(h), path)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// A program that holds the file saves into it while the replacement is tried.
// It lets go only afterwards: a save and a close that fall together between the
// last look and the rename are the moment nothing can guard.
func TestRestore_SaveDuringTheReplacementStays(t *testing.T) {
	for _, made := range []bool{false, true} { // replaced, and deleted
		p := newProject(t, Limits{})
		if !made {
			p.put("a", "A")
		}
		p.start("chat", "t1", "")
		p.write("chat", "t1", "a", "B")
		pl := p.plan("chat", "t1")
		f := openHeld(t, p.abs("a"))
		saved := make(chan error, 1)
		p.beforeReplace = func(string) error {
			go func() {
				time.Sleep(80 * time.Millisecond)
				_, err := f.WriteAt([]byte("a person's"), 0)
				saved <- err
			}()
			return nil
		}
		res := p.restore(pl, "")
		if err := <-saved; err != nil {
			t.Fatal(err)
		}
		if got := verdicts(res.Skipped); len(res.Restored) != 0 || got != "a changed since" && got != "a cannot write" {
			t.Errorf("made %v: %+v", made, res)
		}
		_ = f.Close()
		p.want("a", "a person's")
	}
}

func TestRestore_BusyFileIsLeft(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	pl := p.plan("chat", "t1")
	f := openHeld(t, p.abs("a"))
	if res := p.restore(pl, ""); verdicts(res.Skipped) != "a cannot write" {
		t.Errorf("%+v", res)
	}
	_ = f.Close()
	p.want("a", "B")
}

// Windows does not replace a read-only file: the list says so beforehand.
func TestPlan_ReadOnlyFileIsNotPromised(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	p.write("chat", "t1", "made", "B")
	shown := p.plan("chat", "t1")
	for _, rel := range []string{"a", "made"} {
		if err := os.Chmod(p.abs(rel), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if got := verdicts(p.plan("chat", "t1").Items); got != "a cannot read_only; made cannot read_only" {
		t.Errorf("items: %s", got)
	}
	for _, rel := range []string{"a", "made"} {
		if err := os.Chmod(p.abs(rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// And one that became so after the list.
	p.beforeReplace = func(path string) error { return os.Chmod(p.abs(path), 0o444) }
	if got := verdicts(p.restore(shown, "").Skipped); got != "a cannot read_only; made cannot read_only" {
		t.Errorf("skipped: %s", got)
	}
	p.want("a", "B")
	p.want("made", "B")
}

// A file that was read-only before a turn deleted it comes back so, and the
// undo takes it away again.
func TestRestore_ReadOnlyFileThatWasDeleted(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	if err := os.Chmod(p.abs("a"), 0o444); err != nil {
		t.Fatal(err)
	}
	p.start("chat", "t1", "")
	p.delete("chat", "t1", "a")
	res := p.restore(p.plan("chat", "t1"), "")
	p.want("a", "A")
	if fi, err := os.Stat(p.abs("a")); err != nil || fi.Mode()&0o200 != 0 {
		t.Errorf("%v, %v", fi.Mode(), err)
	}
	if back, _, err := p.Undo(context.Background(), "chat", res.ID); err != nil || len(back.Restored) != 1 {
		t.Fatalf("%+v, %v", back, err)
	}
	p.wantGone("a")
}
