package turnstore

import (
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
