package turnstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func (p *project) wantGone(rel string) {
	p.t.Helper()
	if _, err := os.Lstat(p.abs(rel)); !os.IsNotExist(err) {
		p.t.Fatalf("%s is there (err %v)", rel, err)
	}
}

func (p *project) restore(pl Plan, conversation string) Result {
	p.t.Helper()
	res, err := p.Restore(context.Background(), pl, pl.Digest, []byte(conversation))
	if err != nil {
		p.t.Fatal(err)
	}
	return res
}

// wantUndoable: whether a rewind of the chat can be undone, and which.
func (p *project) wantUndoable(session, id string) {
	p.t.Helper()
	got, ok := p.Undoable(session)
	if got != id || ok != (id != "") {
		p.t.Fatalf("undoable %q, %v; want %q", got, ok, id)
	}
}

func TestRestore_ChangedBetweenListAndPress(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.put("b", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	p.write("chat", "t1", "b", "B")
	pl := p.plan("chat", "t1")
	p.put("b", "a person's")
	if _, err := p.Restore(context.Background(), pl, pl.Digest, []byte("talk")); !errors.Is(err, ErrPlanMoved) {
		t.Fatalf("err = %v", err)
	}
	p.want("a", "B")
	p.want("b", "a person's")
	p.wantUndoable("chat", "")
}

func TestRestore_ChecksAgainBeforeEachWrite(t *testing.T) {
	p := newProject(t, Limits{})
	for _, rel := range []string{"a", "b", "c", "made"} {
		if rel != "made" {
			p.put(rel, "A")
		}
	}
	p.start("chat", "t1", "")
	for _, rel := range []string{"a", "b", "made"} {
		p.write("chat", "t1", rel, "B")
	}
	p.delete("chat", "t1", "c")
	pl := p.plan("chat", "t1")
	p.beforeReplace = func(path string) error {
		if path != "a" {
			p.put(path, "a person's "+path)
		}
		return nil
	}
	res := p.restore(pl, "talk")
	if fmt.Sprint(res.Restored) != "[a]" || verdicts(res.Skipped) != "b changed since; c changed since; made changed since" {
		t.Fatalf("%+v", res)
	}
	p.want("a", "A")
	for _, rel := range []string{"b", "c", "made"} {
		p.want(rel, "a person's "+rel)
	}
	// What was skipped is not undone either.
	p.beforeReplace = nil
	undo, talk, err := p.Undo(context.Background(), "chat", res.ID)
	if err != nil || string(talk) != "talk" || fmt.Sprint(undo.Restored) != "[a]" || len(undo.Skipped) != 0 {
		t.Fatalf("%+v, %q, %v", undo, talk, err)
	}
	p.want("a", "B")
	p.want("b", "a person's b")
}

func TestRestore_InterruptedCanBeRepeatedOrUndone(t *testing.T) {
	files := []string{"a", "deleted", "made", "z"}
	died := errors.New("the core stopped")
	setup := func(t *testing.T, stop int) (*project, Plan) {
		p := newProject(t, Limits{})
		for _, rel := range files {
			if rel != "made" {
				p.put(rel, "A "+rel)
			}
		}
		p.start("chat", "t1", "drafts")
		for _, rel := range files {
			if rel == "deleted" {
				p.delete("chat", "t1", rel)
			} else {
				p.write("chat", "t1", rel, "B "+rel)
			}
		}
		pl := p.plan("chat", "t1")
		n := 0
		p.beforeReplace = func(string) error {
			if n++; n > stop {
				return died
			}
			return nil
		}
		if _, err := p.Restore(context.Background(), pl, pl.Digest, []byte("talk")); !errors.Is(err, died) && stop < len(files) {
			t.Fatalf("err = %v", err)
		}
		p.reopen(Limits{})
		return p, pl
	}
	atStart := func(p *project) {
		p.t.Helper()
		p.want("a", "A a")
		p.want("deleted", "A deleted")
		p.wantGone("made")
		p.want("z", "A z")
	}
	atEnd := func(p *project) {
		p.t.Helper()
		p.want("a", "B a")
		p.wantGone("deleted")
		p.want("made", "B made")
		p.want("z", "B z")
	}
	for stop := 0; stop <= len(files); stop++ {
		t.Run(fmt.Sprintf("after %d, repeated", stop), func(t *testing.T) {
			p, shown := setup(t, stop)
			id, _ := p.Undoable("chat")
			var res Result
			if stop%2 == 0 {
				res = p.restore(p.plan("chat", "t1"), "talk")
			} else {
				res = p.restore(shown, "talk") // the list that was pressed
			}
			if len(res.Restored) != len(files) || len(res.Skipped) != 0 || res.ID != id {
				t.Fatalf("%+v, begun as %s", res, id)
			}
			atStart(p)
			if _, talk, err := p.Undo(context.Background(), "chat", res.ID); err != nil || string(talk) != "talk" {
				t.Fatalf("%q, %v", talk, err)
			}
			atEnd(p)
			p.wantUndoable("chat", "")
		})
		t.Run(fmt.Sprintf("after %d, undone", stop), func(t *testing.T) {
			p, _ := setup(t, stop)
			id, ok := p.Undoable("chat")
			if !ok {
				t.Fatal("nothing to undo")
			}
			res, talk, err := p.Undo(context.Background(), "chat", id)
			if err != nil || string(talk) != "talk" || len(res.Restored) != stop || len(res.Skipped) != 0 {
				t.Fatalf("%+v, %q, %v", res, talk, err)
			}
			atEnd(p)
			if got := p.plan("chat", "t1"); len(got.Items) != len(files) || got.Items[0].Verdict != VerdictRestore {
				t.Fatalf("after the undo: %+v", got)
			}
		})
		t.Run(fmt.Sprintf("after %d, a file edited since", stop), func(t *testing.T) {
			p, _ := setup(t, stop)
			p.put("a", "a person's")
			if res := p.restore(p.plan("chat", "t1"), "talk"); verdicts(res.Skipped) != "a changed since" || len(res.Restored) != len(files)-1 {
				t.Fatalf("%+v", res)
			}
			p.want("a", "a person's")
		})
	}
	t.Run("the undo stopped too", func(t *testing.T) {
		p, _ := setup(t, len(files))
		id, _ := p.Undoable("chat")
		p.beforeReplace = func(path string) error {
			if path == "made" {
				return died
			}
			return nil
		}
		if _, _, err := p.Undo(context.Background(), "chat", id); !errors.Is(err, died) {
			t.Fatalf("err = %v", err)
		}
		p.reopen(Limits{})
		p.wantUndoable("chat", id)
		if _, talk, err := p.Undo(context.Background(), "chat", id); err != nil || string(talk) != "talk" {
			t.Fatalf("%q, %v", talk, err)
		}
		atEnd(p)
	})
	t.Run("another cut after it", func(t *testing.T) {
		p := newProject(t, Limits{})
		p.put("a", "A")
		p.put("b", "A")
		p.start("chat", "t1", "")
		p.write("chat", "t1", "a", "B")
		p.write("chat", "t1", "b", "B")
		p.start("chat", "t2", "")
		p.write("chat", "t2", "a", "C")
		p.write("chat", "t2", "b", "C")
		pl := p.plan("chat", "t2")
		p.beforeReplace = func(path string) error {
			if path == "b" {
				return died
			}
			return nil
		}
		if _, err := p.Restore(context.Background(), pl, pl.Digest, []byte("talk 2")); !errors.Is(err, died) {
			t.Fatal(err)
		}
		p.reopen(Limits{})
		p.want("a", "B")
		p.want("b", "C")
		res := p.restore(p.plan("chat", "t1", "t2"), "talk 1")
		if len(res.Restored) != 2 {
			t.Fatalf("%+v", res)
		}
		p.want("a", "A")
		p.want("b", "A")
		// Both are undone, the last first.
		for range 2 {
			id, _ := p.Undoable("chat")
			if _, _, err := p.Undo(context.Background(), "chat", id); err != nil {
				t.Fatal(err)
			}
		}
		p.want("a", "C")
		p.want("b", "C")
	})
}

func TestUndo_ReturnsFilesAndConversation(t *testing.T) {
	p := newProject(t, Limits{})
	raw := "\x00\xffone\r\n"
	p.put("dir/a", raw)
	if err := os.Chmod(p.abs("dir/a"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.put("gone", "A")
	p.start("chat", "t1", "")
	p.delete("chat", "t1", "dir/a")
	p.remove("dir")
	p.write("chat", "t1", "new/b", "B")
	p.delete("chat", "t1", "gone")

	res := p.restore(p.plan("chat", "t1"), "talk\x00")
	if fmt.Sprint(res.Restored) != "[dir/a gone new/b]" || len(res.Skipped) != 0 || res.ID == "" {
		t.Fatalf("%+v", res)
	}
	p.want("dir/a", raw)
	p.wantGone("new/b")
	if fi, err := os.Stat(p.abs("dir/a")); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, %v", fi.Mode(), err)
	}
	if fi, err := os.Stat(p.abs("new")); err != nil || !fi.IsDir() {
		t.Errorf("the emptied folder: %v", err)
	}

	p.reopen(Limits{})
	if err := p.Prune(map[string]bool{"chat": true}); err != nil {
		t.Fatal(err)
	}
	p.wantUndoable("chat", res.ID)
	if _, _, err := p.Undo(context.Background(), "chat", "another"); !errors.Is(err, ErrNoUndo) {
		t.Errorf("another id: %v", err)
	}
	back, talk, err := p.Undo(context.Background(), "chat", res.ID)
	if err != nil || string(talk) != "talk\x00" || len(back.Restored) != 3 || len(back.Skipped) != 0 {
		t.Fatalf("%+v, %q, %v", back, talk, err)
	}
	p.wantGone("dir/a")
	p.wantGone("gone")
	p.want("new/b", "B")
	p.wantUndoable("chat", "")
	if id, ok := p.LastUndone("chat"); !ok || id != res.ID {
		t.Errorf("last undone: %q, %v", id, ok)
	}
	if _, talk, err := p.Undo(context.Background(), "chat", res.ID); err != nil || string(talk) != "talk\x00" {
		t.Errorf("asked again: %q, %v", talk, err)
	}
	// The next rewind ends that.
	again := p.restore(p.plan("chat"), "other talk")
	if _, _, err := p.Undo(context.Background(), "chat", res.ID); !errors.Is(err, ErrNoUndo) {
		t.Errorf("after another rewind: %v", err)
	}
	if _, talk, err := p.Undo(context.Background(), "chat", again.ID); err != nil || string(talk) != "other talk" {
		t.Errorf("the other one: %q, %v", talk, err)
	}
	// The turn counts again.
	if got := verdicts(p.plan("chat", "t1").Items); got != "dir/a restore; gone restore; new/b restore" {
		t.Errorf("after the undo: %s", got)
	}
}

func TestUndo_LeavesAFileChangedSince(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.put("b", "A")
	p.start("chat", "t1", "")
	for _, rel := range []string{"a", "b", "made"} {
		p.write("chat", "t1", rel, "B")
	}
	res := p.restore(p.plan("chat", "t1"), "talk")
	p.put("a", "a person's")
	p.put("made", "a person's too")
	back, _, err := p.Undo(context.Background(), "chat", res.ID)
	if err != nil || fmt.Sprint(back.Restored) != "[b]" || verdicts(back.Skipped) != "a changed since; made changed since" {
		t.Fatalf("%+v, %v", back, err)
	}
	p.want("a", "a person's")
	p.want("made", "a person's too")
	p.want("b", "B")
}

func TestCloseUndo_EndsItAndKeepsTheRewind(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	p.start("chat", "t2", "")
	p.write("chat", "t2", "a", "C")
	res := p.restore(p.plan("chat", "t2"), "talk")
	if err := p.CloseUndo("chat"); err != nil {
		t.Fatal(err)
	}
	p.reopen(Limits{})
	p.wantUndoable("chat", "")
	if _, _, err := p.Undo(context.Background(), "chat", res.ID); !errors.Is(err, ErrNoUndo) {
		t.Fatalf("err = %v", err)
	}
	// Turn 3 goes on from B, and the undone record is no gap.
	p.start("chat", "t3", "")
	p.write("chat", "t3", "a", "D")
	if got := verdicts(p.plan("chat", "t1", "t3").Items); got != "a restore" {
		t.Fatalf("items: %s", got)
	}
	// The conversation that was cut is nobody's now.
	if err := p.Prune(map[string]bool{"chat": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.blobPath(hashOf("talk"))); !os.IsNotExist(err) {
		t.Errorf("the conversation is still kept: %v", err)
	}
	p.restore(p.plan("chat", "t1", "t3"), "")
	p.want("a", "A")
}

// A chat without a journal goes back with its conversation alone, and that is
// undone too.
func TestRestore_ConversationAlone(t *testing.T) {
	p := newProject(t, Limits{})
	first := p.restore(p.plan("chat"), "long talk")
	second := p.restore(p.plan("chat"), "short talk")
	for _, want := range []struct{ id, talk string }{{second.ID, "short talk"}, {first.ID, "long talk"}} {
		p.reopen(Limits{})
		p.wantUndoable("chat", want.id)
		if _, talk, err := p.Undo(context.Background(), "chat", want.id); err != nil || string(talk) != want.talk {
			t.Fatalf("%q, %v", talk, err)
		}
	}
}

func TestRestore_LinkPutInPlaceOfAFolder(t *testing.T) {
	p := newProject(t, Limits{})
	outside := t.TempDir()
	p.put("dir/a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "dir/a", "B")
	p.write("chat", "t1", "dir/made", "B")
	swap := func() {
		if err := os.RemoveAll(p.abs("dir")); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"a", "made"} {
			if err := os.WriteFile(filepath.Join(outside, name), []byte("B"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		linkDir(t, outside, p.abs("dir"))
	}
	untouched := func() {
		t.Helper()
		for _, name := range []string{"a", "made"} {
			if got, err := os.ReadFile(filepath.Join(outside, name)); err != nil || string(got) != "B" {
				t.Fatalf("%s outside: %q, %v", name, got, err)
			}
		}
	}
	// After the list was checked, with the very bytes the journal expects.
	pl := p.plan("chat", "t1")
	swapped := false
	p.beforeReplace = func(string) error {
		if !swapped {
			swap()
			swapped = true
		}
		return nil
	}
	res := p.restore(pl, "")
	if len(res.Restored) != 0 || verdicts(res.Skipped) != "dir/a cannot outside; dir/made cannot outside" {
		t.Fatalf("%+v", res)
	}
	untouched()
	// And before it.
	p.beforeReplace = nil
	if err := p.CloseUndo("chat"); err != nil {
		t.Fatal(err)
	}
	if got := verdicts(p.plan("chat", "t1").Items); got != "dir/a cannot outside; dir/made cannot outside" {
		t.Fatalf("items: %s", got)
	}
	untouched()
}

func TestRestore_WaitsForARunningWrite(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	pl := p.plan("chat", "t1")
	inside, goOn, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_ = p.Record(context.Background(), "other", "x", SourceWrite, []Next{{Path: "b", Hash: hashOf("b")}}, func() error {
			close(inside)
			<-goOn
			p.put("b", "b")
			return nil
		})
	}()
	<-inside
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Restore(ctx, pl, pl.Digest, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	p.want("a", "B")
	close(goOn)
	<-done
	p.restore(pl, "")
	p.want("a", "A")
}

// A damaged body is found before anything is written.
func TestRestore_DamagedBodyIsLeftOut(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "Aa")
	p.put("b", "Ab")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	p.write("chat", "t1", "b", "B")
	if err := os.WriteFile(p.blobPath(hashOf("Aa")), []byte("??"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := p.restore(p.plan("chat", "t1"), "")
	if fmt.Sprint(res.Restored) != "[b]" || !strings.HasPrefix(verdicts(res.Skipped), "a cannot lost") {
		t.Fatalf("%+v", res)
	}
	p.want("a", "B")
}

// A folder that leads to another one of the project now holds other files, even
// when their bytes are the ones the journal expects.
func TestRestore_FolderLinkedInsideTheProjectIsLeft(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("dir/a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "dir/a", "B")
	p.put("mine/a", "B")
	if err := os.RemoveAll(p.abs("dir")); err != nil {
		t.Fatal(err)
	}
	linkDir(t, p.abs("mine"), p.abs("dir"))
	res := p.restore(p.plan("chat", "t1"), "")
	if len(res.Restored) != 0 || verdicts(res.Skipped) != "dir/a cannot outside" {
		t.Fatalf("%+v", res)
	}
	p.want("mine/a", "B")
}

// The caller saves the conversation after Undo gave it: a core that stops in
// between asks again.
func TestUndo_IsRepeatedUntilItIsClosed(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.put("b", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	p.write("chat", "t1", "b", "B")
	res := p.restore(p.plan("chat", "t1"), "talk")
	p.put("b", "a person's")
	first, _, err := p.Undo(context.Background(), "chat", res.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Whatever was done by hand since, a repeat gives the conversation and
	// touches no file: not even one that holds what the rewind left.
	p.put("a", "A")
	p.reopen(Limits{})
	if err := p.Prune(map[string]bool{"chat": true}); err != nil {
		t.Fatal(err)
	}
	again, talk, err := p.Undo(context.Background(), "chat", res.ID)
	if err != nil || string(talk) != "talk" || fmt.Sprint(again) != fmt.Sprint(first) || len(again.Skipped) != 1 {
		t.Fatalf("%+v, %q, %v; first %+v", again, talk, err, first)
	}
	p.want("a", "A")
	if err := p.CloseUndo("chat"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Undo(context.Background(), "chat", res.ID); !errors.Is(err, ErrNoUndo) {
		t.Errorf("after the close: %v", err)
	}
}

func TestUndo_IsNotDoneBeforeTheLogSaysSo(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	res := p.restore(p.plan("chat", "t1"), "talk")
	log := p.logPath("chat")
	p.beforeReplace = func(string) error { return os.Chmod(log, 0o444) }
	if _, _, err := p.Undo(context.Background(), "chat", res.ID); err == nil {
		t.Skip("a read-only file is written here all the same")
	}
	p.want("a", "B")
	p.wantUndoable("chat", res.ID)
	p.beforeReplace = nil
	if err := os.Chmod(log, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, talk, err := p.Undo(context.Background(), "chat", res.ID); err != nil || string(talk) != "talk" {
		t.Fatalf("again: %q, %v", talk, err)
	}
}

// Saved while its old text was being read and hashed.
func TestRestore_SaveDuringTheCheckStays(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	p.write("chat", "t1", "a", "B")
	p.write("chat", "t1", "made", "B")
	n := 0
	p.beforeReplace = func(path string) error {
		n = 0
		p.afterRead = func() {
			if n++; n == 2 { // the look before the first attempt
				p.put(path, "a person's text")
			}
		}
		return nil
	}
	res := p.restore(p.plan("chat", "t1"), "")
	if len(res.Restored) != 0 || verdicts(res.Skipped) != "a changed since; made changed since" {
		t.Fatalf("%+v", res)
	}
	p.want("a", "a person's text")
	p.want("made", "a person's text")
}
