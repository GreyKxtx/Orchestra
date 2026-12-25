package turnstore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// asideFiles are the files that wait in the store, by path.
func (p *project) asideFiles() []string {
	p.t.Helper()
	files, err := filepath.Glob(p.abs(".orchestra/turns/aside/*"))
	if err != nil {
		p.t.Fatal(err)
	}
	return files
}

// savedTexts are the texts in saved/, whatever says so.
func (p *project) savedTexts() []string {
	p.t.Helper()
	var out []string
	_ = filepath.WalkDir(p.abs(".orchestra/turns/saved"), func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			text, _ := os.ReadFile(path)
			out = append(out, string(text))
		}
		return nil
	})
	return out
}

// leave puts a file into the store as a replacement that was cut leaves it,
// under the name it has with this turnstore or had with the one before.
func (p *project) leave(rewind, way, part, text string) {
	p.t.Helper()
	p.put(".orchestra/turns/aside/chat~"+rewind+"~0~"+way+"~"+part, text)
}

// Another core is open all the time: it takes the next message and cleans up
// after one that stopped between the swap and the look.
func TestOpen_FinishedRestoreStaysAfterAnotherCoreClosedIt(t *testing.T) {
	for _, kind := range []string{"replaced", "made"} {
		p, pl := late(t, kind)
		other, err := Open(p.root, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		p.stopped(atDisplaced, "", func() {
			p.restore(pl, "talk")
		})
		// stopped opened the project again: as if that core had not been started,
		// the leftover is there once more.
		id, _ := other.Undoable("chat")
		p.leave(id, "r", "old", "B")
		p.Store = other
		if err := p.CloseUndo("chat"); err != nil {
			t.Fatal(err)
		}
		if left := p.asideFiles(); len(left) != 0 {
			t.Errorf("%s: left after the close: %v", kind, left)
		}
		p.start("chat", "t2", "")
		if err := p.Prune(map[string]bool{"chat": true}); err != nil {
			t.Fatal(err)
		}
		p.reopen(Limits{})
		if kind == "made" {
			p.wantGone("a")
			p.clean()
		} else {
			p.want("a", "A")
			p.clean("a")
		}
		if saved := p.savedTexts(); len(saved) != 0 {
			t.Errorf("%s: the turn's own text is in saved/: %q", kind, saved)
		}
	}
}

// A version of a finished rewind never goes back. It is dropped while its bytes
// are in the project or in the store, and kept otherwise: nobody can tell it
// from a person's who saved the same.
func TestOpen_LeftoverOfAFinishedRewind(t *testing.T) {
	for name, tc := range map[string]struct {
		text   string
		bodies bool // still in the store
		saved  bool
	}{
		"the turn's text, kept in the store": {"B", true, false},
		"the turn's text, kept nowhere":      {"B", false, true},
		"the old text, in the project":       {"A", false, false},
		"a person's":                         {"P", false, true},
	} {
		for _, end := range []string{"closed", "undone"} {
			t.Run(name+", "+end, func(t *testing.T) {
				p, pl := late(t, "replaced")
				res := p.restore(pl, "talk")
				if end == "undone" {
					if _, _, err := p.Undo(t.Context(), "chat", res.ID); err != nil {
						t.Fatal(err)
					}
					p.put("a", "A") // and by hand to what it was
				}
				if err := p.CloseUndo("chat"); err != nil {
					t.Fatal(err)
				}
				if !tc.bodies {
					for _, text := range []string{"A", "B"} {
						_ = os.Remove(p.blobPath(hashOf(text)))
					}
				}
				p.leave(res.ID, "r", "old", tc.text)
				p.reopen(Limits{})
				p.want("a", "A")
				p.clean("a")
				if saved := p.savedTexts(); (len(saved) == 1 && saved[0] == tc.text) != tc.saved || len(saved) > 1 {
					t.Errorf("saved: %q", saved)
				}
			})
		}
	}
}

// A swap that was cut in half left nothing at the path: then the file goes
// back, finished rewind or not.
func TestOpen_HalfASwapOfAFinishedRewindGoesBack(t *testing.T) {
	p, pl := late(t, "replaced")
	res := p.restore(pl, "talk")
	if err := p.CloseUndo("chat"); err != nil {
		t.Fatal(err)
	}
	p.leave(res.ID, "r", "old", "B")
	p.leave(res.ID, "r", "new", "A")
	p.remove("a")
	p.reopen(Limits{})
	p.want("a", "B")
	p.clean("a")
}

// The folder became a link while a file was on its way: a known version is
// dropped only while its bytes are kept.
func TestOpen_LeftoverOfAFolderThatIsALink(t *testing.T) {
	for _, bodies := range []bool{true, false} {
		p := newProject(t, Limits{})
		p.put("dir/a", "A")
		p.start("chat", "t1", "")
		p.write("chat", "t1", "dir/a", "B")
		res := p.restore(p.plan("chat", "t1"), "talk")
		if err := os.RemoveAll(p.abs("dir")); err != nil {
			t.Fatal(err)
		}
		outside := t.TempDir()
		linkDir(t, outside, p.abs("dir"))
		if !bodies {
			if err := os.Remove(p.blobPath(hashOf("B"))); err != nil {
				t.Fatal(err)
			}
		}
		p.leave(res.ID, "r", "old", "B")
		p.reopen(Limits{})
		if left := p.asideFiles(); len(left) != 0 {
			t.Errorf("left: %v", left)
		}
		if saved := p.savedTexts(); fmt.Sprint(saved) != map[bool]string{true: "[]", false: "[B]"}[bodies] {
			t.Errorf("bodies %v: saved %q", bodies, saved)
		}
		if there, _ := os.ReadDir(outside); len(there) != 0 {
			t.Errorf("written outside: %v", there)
		}
	}
}

// Bodies stay while a file of their rewind waits in the store, and a chat is
// not forgotten before it.
func TestPrune_KeepsBodiesOfAFileThatWaits(t *testing.T) {
	p, pl := late(t, "replaced")
	res := p.restore(pl, "talk")
	if err := p.CloseUndo("chat"); err != nil {
		t.Fatal(err)
	}
	p.leave(res.ID, "r", "old", "B")
	if err := p.Prune(map[string]bool{"chat": true}); err != nil {
		t.Fatal(err)
	}
	if left := p.asideFiles(); len(left) != 0 {
		t.Errorf("not settled: %v", left)
	}
	p.leave(res.ID, "r", "old", "a person's")
	if err := p.DropSession("chat"); err != nil {
		t.Fatal(err)
	}
	if left, saved := p.asideFiles(), p.savedTexts(); len(left) != 0 || fmt.Sprint(saved) != "[a person's]" {
		t.Errorf("left %v, saved %q", left, saved)
	}
}

// A text that could stay only in aside/ is not written over by the next
// replacement of the same file, and does not go back later.
func TestRestore_TextKeptAsideOutlivesTheNextRewind(t *testing.T) {
	p, pl := late(t, "replaced")
	p.put(".orchestra/turns/saved", "a file in the folder's place")
	looks := 0
	p.at = func(at, _ string) {
		if at == atChecked {
			if looks++; looks == 2 {
				p.put("a", "first")
			}
		}
		if at == atDisplaced && looks < 9 {
			looks = 9
			p.put("a", "B")
		}
	}
	res := p.restore(pl, "talk")
	if verdicts(res.Skipped) != "a changed kept" {
		t.Fatalf("%+v", res)
	}
	p.want(res.Skipped[0].Saved, "first")
	p.at = nil
	res = p.restore(p.plan("chat", "t1"), "talk")
	if len(res.Restored) != 1 {
		t.Fatalf("%+v", res)
	}
	p.reopen(Limits{})
	p.want("a", "A")
	var kept []string
	for _, f := range p.asideFiles() {
		text, _ := os.ReadFile(f)
		kept = append(kept, string(text))
	}
	if fmt.Sprint(kept) != "[first]" {
		t.Fatalf("in aside/: %q", kept)
	}
	// Once there is room for it, it moves there.
	p.remove(".orchestra/turns/saved")
	p.reopen(Limits{})
	p.want("a", "A")
	p.clean("a")
	if saved := p.savedTexts(); fmt.Sprint(saved) != "[first]" {
		t.Errorf("saved: %q", saved)
	}
}

func TestRestore_ReadOnlyFlagWaitsForTheLook(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	if err := os.Chmod(p.abs("a"), 0o444); err != nil {
		t.Fatal(err)
	}
	p.start("chat", "t1", "")
	if err := p.Record(t.Context(), "chat", "t1", SourceWrite, []Next{{Path: "a", Hash: hashOf("B")}}, func() error {
		if err := os.Chmod(p.abs("a"), 0o644); err != nil {
			return err
		}
		p.put("a", "B")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	pl := p.plan("chat", "t1")
	looks := 0
	p.at = func(at, _ string) {
		if at == atChecked {
			if looks++; looks == 2 {
				p.put("a", "a person's")
			}
		}
	}
	if res := p.restore(pl, ""); verdicts(res.Skipped) != "a changed since" {
		t.Errorf("%+v", res)
	}
	p.want("a", "a person's")
	p.clean("a")
	// Without a save it is read-only again.
	p.at = nil
	p.put("a", "B")
	if res := p.restore(p.plan("chat", "t1"), ""); len(res.Restored) != 1 {
		t.Errorf("%+v", res)
	}
	if fi, err := os.Stat(p.abs("a")); err != nil || fi.Mode()&0o200 != 0 {
		t.Errorf("%v, %v", fi.Mode(), err)
	}
}

func TestPrune_LeavesMarkersWithoutTheLock(t *testing.T) {
	p := newProject(t, Limits{})
	p.put(".orchestra/turns/gone", "a file in the folder's place")
	if err := p.NoteOutside("gone", "t1", "command", "go test"); err == nil {
		t.Fatal("it was written")
	}
	p.reopen(Limits{})
	_ = os.Remove(p.abs(".orchestra/turns/.lock"))
	p.put(".orchestra/turns/.lock/inside", "a folder in the lock's place")
	if err := p.Prune(nil); err == nil {
		t.Error("nothing was said")
	}
	if left, _ := os.ReadDir(p.abs(".orchestra/turns/gaps")); len(left) != 1 {
		t.Errorf("markers: %v", left)
	}
}

// Opening looks at the files of a rewind that was cut, and at no others.
func TestOpen_LooksOnlyAtUnfinishedRewinds(t *testing.T) {
	p, pl := late(t, "replaced")
	res := p.restore(pl, "talk")
	beside := "." + res.ID + "-0.orchestra-tmp"
	p.put(beside, "A")
	p.reopen(Limits{})
	if _, err := os.Lstat(p.abs(beside)); err != nil {
		t.Errorf("a finished rewind was looked at: %v", err)
	}
	p.remove(beside)
	// An undo that is cut is unfinished.
	p.stopped(atChecked, "", func() { _, _, _ = p.Undo(t.Context(), "chat", res.ID) })
	p.want("a", "A")
	p.clean("a")
}

// A body that is damaged keeps nothing.
func TestOpen_LeftoverWhoseBodyIsDamaged(t *testing.T) {
	p, pl := late(t, "replaced")
	res := p.restore(pl, "talk")
	if err := os.WriteFile(p.blobPath(hashOf("B")), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.leave(res.ID, "r~"+strings.Repeat("a", 26), "old", "B")
	p.reopen(Limits{})
	p.want("a", "A")
	p.clean("a")
	if saved := p.savedTexts(); fmt.Sprint(saved) != "[B]" {
		t.Errorf("saved: %q", saved)
	}
}

func TestSavedTexts_NamesEveryOne(t *testing.T) {
	p, _ := late(t, "replaced")
	begin := time.Now()
	for _, round := range []string{"1", "2"} {
		p.put("a", "B")
		looks := 0
		p.at = func(at, _ string) {
			if at == atChecked {
				if looks++; looks == 2 {
					p.put("a", "first "+round)
				}
			}
			if at == atDisplaced && looks < 9 {
				looks = 9
				p.put("a", "second "+round)
			}
		}
		if res := p.restore(p.plan("chat", "t1"), "talk"); verdicts(res.Skipped) != "a changed kept" {
			t.Fatalf("%+v", res)
		}
		p.at = nil
	}
	p.reopen(Limits{})
	all, err := p.SavedTexts("chat")
	if err != nil || len(all) != 2 {
		t.Fatalf("%+v, %v", all, err)
	}
	for i, one := range all {
		if one.Path != "a" || one.Time.Before(begin.Add(-time.Second)) || one.Time.After(time.Now().Add(time.Second)) {
			t.Errorf("%+v", one)
		}
		p.want(one.At, fmt.Sprint("first ", i+1))
	}
	// One the person took away is not named.
	p.remove(all[0].At)
	if all, err = p.SavedTexts("chat"); err != nil || len(all) != 1 {
		t.Errorf("%+v, %v", all, err)
	}
	if all, err = p.SavedTexts("another"); err != nil || len(all) != 0 {
		t.Errorf("%+v, %v", all, err)
	}
}

// A text kept in aside/ is named only by the chat's log, so the log stays.
func TestDropSession_WaitsForATextKeptAside(t *testing.T) {
	p, pl := late(t, "replaced")
	p.put(".orchestra/turns/saved", "a file in the folder's place")
	looks := 0
	p.at = func(at, _ string) {
		if at == atChecked {
			if looks++; looks == 2 {
				p.put("a", "first")
			}
		}
		if at == atDisplaced {
			p.put("a", "second")
		}
	}
	if res := p.restore(pl, "talk"); verdicts(res.Skipped) != "a changed kept" {
		t.Fatalf("%+v", res)
	}
	p.at = nil
	if err := p.DropSession("chat"); err == nil {
		t.Error("dropped while a text of it lies in aside/")
	}
	if all, err := p.SavedTexts("chat"); err != nil || len(all) != 1 {
		t.Errorf("%+v, %v", all, err)
	}
	p.remove(".orchestra/turns/saved")
	if err := p.DropSession("chat"); err != nil {
		t.Error(err)
	}
	if saved := p.savedTexts(); fmt.Sprint(saved) != "[first]" {
		t.Errorf("saved: %q", saved)
	}
	p.want("a", "second")
}

func TestPlan_NamesAKeptTextOnlyWhileItIsThere(t *testing.T) {
	p, pl := late(t, "replaced")
	looks := 0
	p.at = func(at, _ string) {
		if at == atChecked {
			if looks++; looks == 2 {
				p.put("a", "first")
			}
		}
		if at == atDisplaced {
			p.put("a", "second")
		}
	}
	p.restore(pl, "talk")
	p.at = nil
	it := p.plan("chat", "t1").Items[0]
	if it.Reason != reasonKept || it.Saved == "" {
		t.Fatalf("%+v", it)
	}
	p.remove(it.Saved)
	if it = p.plan("chat", "t1").Items[0]; it.Verdict != VerdictChanged || it.Reason == reasonKept || it.Saved != "" {
		t.Errorf("%+v", it)
	}
}

// A text of a finished rewind cannot go back, so it is named at once, wherever
// it has to lie.
func TestSavedTexts_NamesATextOfAFinishedRewindInAside(t *testing.T) {
	p, pl := late(t, "replaced")
	res := p.restore(pl, "talk")
	if err := p.CloseUndo("chat"); err != nil {
		t.Fatal(err)
	}
	p.put(".orchestra/turns/saved", "a file in the folder's place")
	p.leave(res.ID, "r", "old", "a person's")
	p.reopen(Limits{})
	all, err := p.SavedTexts("chat")
	if err != nil || len(all) != 1 {
		t.Fatalf("%+v, %v", all, err)
	}
	p.want(all[0].At, "a person's")
	p.want("a", "A")
	p.remove(".orchestra/turns/saved")
	p.reopen(Limits{})
	if all, err = p.SavedTexts("chat"); err != nil || len(all) != 1 {
		t.Fatalf("%+v, %v", all, err)
	}
	p.want(all[0].At, "a person's")
	p.clean("a")
}
