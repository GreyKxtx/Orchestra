package turnstore

import (
	"context"
	"os"
	"os/exec"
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

func access(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

// Access rights and attributes a file was given stay with it, and a file that
// is made again has those its folder gives.
func TestRestore_KeepsAccessRights(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("dir/a", "A")
	p.put("dir/deleted", "A")
	icacls := func(rel string, args ...string) {
		t.Helper()
		if out, err := exec.Command("icacls", append([]string{p.abs(rel)}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("icacls: %v\n%s", err, out)
		}
	}
	icacls("dir", "/grant", "*S-1-5-32-546:(OI)(CI)(R)") // the guests, inherited
	icacls("dir/a", "/grant", "*S-1-5-32-545:(X)")       // this file alone
	p.start("chat", "t1", "")
	p.put("dir/plain", "")
	folders := access(t, p.abs("dir/plain"))
	// As a program that saves in place, so that the rights are still there.
	p.write("chat", "t1", "dir/a", "B")
	p.delete("chat", "t1", "dir/deleted")
	name, err := windows.UTF16PtrFromString(p.abs("dir/a"))
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(name, windows.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
	own := access(t, p.abs("dir/a"))
	if own == folders {
		t.Fatal("the file has no rights of its own")
	}
	res := p.restore(p.plan("chat", "t1"), "")
	if len(res.Restored) != 2 {
		t.Fatalf("%+v", res)
	}
	p.want("dir/a", "A")
	if got := access(t, p.abs("dir/a")); got != own {
		t.Errorf("replaced: %s, had %s", got, own)
	}
	if got := access(t, p.abs("dir/deleted")); got != folders {
		t.Errorf("made again: %s, the folder gives %s", got, folders)
	}
	// A file that is put back after a late save keeps them too, and so does one
	// that takes nothing from its folder.
	icacls("dir/a", "/inheritance:d")
	own = access(t, p.abs("dir/a"))
	looks := 0
	p.at = func(moment, path string) {
		if looks++; moment == atChecked && path == "dir/a" && looks == 2 {
			f, err := os.OpenFile(p.abs(path), os.O_RDWR, 0) // a hidden file is not made anew
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteAt([]byte("a person's"), 0); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
		}
	}
	if back, _, err := p.Undo(context.Background(), "chat", res.ID); err != nil || verdicts(back.Skipped) != "dir/a changed since" {
		t.Fatalf("%+v, %v", back, err)
	}
	p.want("dir/a", "a person's")
	if got := access(t, p.abs("dir/a")); got != own {
		t.Errorf("put back: %s, had %s", got, own)
	}
	if attrs, err := windows.GetFileAttributes(name); err != nil || attrs&windows.FILE_ATTRIBUTE_HIDDEN == 0 {
		t.Errorf("attributes %x, %v", attrs, err)
	}
}

// The displaced file cannot be deleted for a moment: a scanner holds it. The
// chat goes on, the journal is cleaned, the project is opened again.
func TestOpen_FileThatWasHeldDoesNotComeBack(t *testing.T) {
	for _, kind := range []string{"replaced", "made"} {
		p, pl := late(t, kind)
		var held *os.File
		p.at = func(at, _ string) {
			if at == atDisplaced {
				held = openHeld(t, p.asideFiles()[0])
			}
		}
		if res := p.restore(pl, "talk"); len(res.Restored) != 1 {
			t.Fatalf("%+v", res)
		}
		p.at = nil
		if err := p.CloseUndo("chat"); err != nil {
			t.Fatal(err)
		}
		if err := p.Prune(map[string]bool{"chat": true}); err != nil {
			t.Fatal(err)
		}
		_ = held.Close()
		p.reopen(Limits{})
		if kind == "made" {
			p.wantGone("a")
			p.clean()
		} else {
			p.want("a", "A")
			p.clean("a")
		}
		if saved := p.savedTexts(); len(saved) != 0 {
			t.Errorf("%s: saved %q", kind, saved)
		}
	}
}

// A person's text that another program holds waits until it can go back: it is
// not given up while the path holds nothing newer, and its chat is not dropped.
func TestDropSession_WaitsForAHeldText(t *testing.T) {
	p, pl := late(t, "replaced")
	other, err := Open(p.root, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var held *os.File
	looks := 0
	func() {
		defer func() { _ = recover() }()
		p.at = func(at, _ string) {
			if at == atChecked {
				if looks++; looks == 2 {
					p.put("a", "a person's")
				}
			}
			if at == atDisplaced {
				held = openHeld(t, p.asideFiles()[0])
				panic("the core stopped")
			}
		}
		p.restore(pl, "talk")
	}()
	p.Store = other
	if err := p.DropSession("chat"); err == nil {
		t.Error("dropped while a text of it waits")
	}
	if all, err := p.SavedTexts("chat"); err != nil || len(all) != 0 {
		t.Errorf("given up: %+v, %v", all, err)
	}
	_ = held.Close()
	if err := p.DropSession("chat"); err != nil {
		t.Error(err)
	}
	p.want("a", "a person's")
	p.clean("a")
}
