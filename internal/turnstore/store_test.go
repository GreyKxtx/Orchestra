package turnstore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// project is a store over a temporary folder, with what a test does to it.
type project struct {
	t    *testing.T
	root string
	*Store
}

func newProject(t *testing.T, lim Limits) *project {
	t.Helper()
	p := &project{t: t, root: t.TempDir()}
	p.reopen(lim)
	return p
}

// reopen is the core started again: nothing but the disk is left.
func (p *project) reopen(lim Limits) {
	p.t.Helper()
	s, err := Open(p.root, lim)
	if err != nil {
		p.t.Fatal(err)
	}
	p.Store = s
}

func (p *project) abs(rel string) string { return filepath.Join(p.root, filepath.FromSlash(rel)) }

// put writes a file past the journal: the person, or a command.
func (p *project) put(rel, text string) {
	p.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p.abs(rel)), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(p.abs(rel), []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) want(rel, text string) {
	p.t.Helper()
	got, err := os.ReadFile(p.abs(rel))
	if err != nil {
		p.t.Fatalf("%s: %v", rel, err)
	}
	if string(got) != text {
		p.t.Fatalf("%s holds %q, want %q", rel, got, text)
	}
}

// write is a turn's change through the journal.
func (p *project) write(session, turn, rel, text string) {
	p.t.Helper()
	next := []Next{{Path: rel, Hash: hashOf(text), Data: []byte(text)}}
	if err := p.Record(context.Background(), session, turn, SourceWrite, next, func() error {
		p.put(rel, text)
		return nil
	}); err != nil {
		p.t.Fatal(err)
	}
}

// start is the start of a turn with what waits for a decision.
func (p *project) start(session, turn, pending string) {
	p.t.Helper()
	if err := p.TurnStarted(session, turn, []byte(pending)); err != nil {
		p.t.Fatal(err)
	}
}

// records are the session's changes as the disk tells them.
func (p *project) records(session string) []*record {
	p.t.Helper()
	s, err := Open(p.root, Limits{})
	if err != nil {
		p.t.Fatal(err)
	}
	defer s.enter(false)()
	sess, err := s.load(session)
	if err != nil {
		p.t.Fatal(err)
	}
	return sess.records
}

func hashOf(text string) string { return fsutil.ComputeSHA256([]byte(text)) }

// linkDir makes a link to a folder, or skips where the system allows none.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if err := junction(target, link); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
}

func TestRecord_KeepsRawBytes(t *testing.T) {
	p := newProject(t, Limits{})
	for rel, before := range map[string]string{
		"a.bin": "\x00\xff\xfe\x01\r\n\x00",
		"b.txt": "\xef\xbb\xbfone\r\ntwo\r\n",
		"empty": "",
	} {
		p.put(rel, before)
		p.write("chat", "t1", rel, "new "+rel)
		recs := p.records("chat")
		last := recs[len(recs)-1]
		if last.outcome != landed || last.Before.Hash != hashOf(before) || last.After.Hash != hashOf("new "+rel) || last.Before.Mode == 0 {
			t.Fatalf("%s: %+v", rel, last)
		}
		got, err := p.Body(context.Background(), last.Before)
		if err != nil || !bytes.Equal(got, []byte(before)) {
			t.Fatalf("%s: body %q, %v", rel, got, err)
		}
	}
}

func TestRecord_BodyAndIntentComeBeforeTheDisk(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a.txt", "old")
	calls := 0
	err := p.Record(context.Background(), "chat", "t1", SourceWrite, []Next{{Path: "a.txt", Hash: hashOf("new")}}, func() error {
		calls++
		if got, err := os.ReadFile(p.blobPath(hashOf("old"))); err != nil || string(got) != "old" {
			t.Errorf("body inside do: %q, %v", got, err)
		}
		log, err := os.ReadFile(p.logPath("chat"))
		if err != nil || !strings.Contains(string(log), hashOf("new")) || !strings.HasSuffix(string(log), "\n") {
			t.Errorf("intent inside do: %q, %v", log, err)
		}
		p.put("a.txt", "new")
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("err %v, calls %d", err, calls)
	}
}

func TestOpen_JudgesAnUnfinishedIntent(t *testing.T) {
	for _, tc := range []struct {
		disk string
		want outcome
	}{{"new", landed}, {"old", missed}, {"half", unclear}} {
		p := newProject(t, Limits{})
		p.put("a.txt", "old")
		// The process dies inside do: no outcome is written.
		sess := func() *chatLog {
			defer p.enter(true)()
			sess, err := p.load("chat")
			if err != nil {
				t.Fatal(err)
			}
			p.intend(sess, "chat", "t1", SourceWrite, []Next{{Path: "a.txt", Hash: hashOf("new")}})
			return sess
		}()
		if len(sess.records) != 1 || sess.records[0].outcome != open {
			t.Fatalf("before: %+v", sess.records)
		}
		p.put("a.txt", tc.disk)
		p.reopen(Limits{})
		p.put("a.txt", "whatever comes later")
		if got := p.records("chat"); len(got) != 1 || got[0].outcome != tc.want {
			t.Errorf("disk %q: judged %+v, want %s", tc.disk, got[0], tc.want)
		}
	}
}

func TestRecord_ErrorOfDoIsReturnedAndJudged(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a.txt", "a")
	p.put("b.txt", "b")
	failed := errors.New("disk said no")
	err := p.Record(context.Background(), "chat", "t1", SourceOps, []Next{{Path: "a.txt", Hash: hashOf("a2")}, {Path: "b.txt", Hash: hashOf("b2")}}, func() error {
		p.put("a.txt", "a2")
		return failed
	})
	if err != failed {
		t.Fatalf("err = %v", err)
	}
	recs := p.records("chat")
	if recs[0].outcome != landed || recs[1].outcome != missed {
		t.Fatalf("%+v %+v", recs[0], recs[1])
	}
}

func TestRecord_OwnerIsSettledAtOnce(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a.txt", "A")
	for i, text := range []string{"B", "C", "B"} {
		turn := fmt.Sprintf("t%d", i+1)
		if err := p.NoteVersion("chat", "a.txt", hashOf(text), Origin{Turn: turn, Model: "m" + turn}); err != nil {
			t.Fatal(err)
		}
		p.write("chat", turn, "a.txt", text)
	}
	for i, r := range p.records("chat") {
		if want := fmt.Sprintf("t%d", i+1); r.Owner.Turn != want || r.Owner.Model != "m"+want {
			t.Errorf("record %d belongs to %+v, want %s", i, r.Owner, want)
		}
	}
	if o, ok := p.OriginOf("chat", "a.txt", hashOf("B")); !ok || o.Turn != "t3" {
		t.Errorf("OriginOf = %+v, %v", o, ok)
	}
	if _, ok := p.OriginOf("other", "a.txt", hashOf("B")); ok {
		t.Error("another chat's version was given")
	}
}

func TestRecord_TooLargeIsSaidNotKept(t *testing.T) {
	p := newProject(t, Limits{File: 4, Total: 6})
	p.put("big", "12345")
	p.write("chat", "t1", "big", "x")
	p.put("one", "1234")
	p.write("chat", "t1", "one", "x")
	p.put("two", "abcd")
	p.write("chat", "t1", "two", "x")
	recs := p.records("chat")
	if b := recs[0].Before; b.Kept || b.Why != "size" || b.Hash != hashOf("12345") || b.Size != 5 {
		t.Errorf("big: %+v", b)
	}
	if b := recs[1].Before; !b.Kept || b.Why != "" {
		t.Errorf("one: %+v", b)
	}
	if b := recs[2].Before; b.Kept || b.Why != "total" {
		t.Errorf("two: %+v", b)
	}
}

func TestRecord_JournalFailureDoesNotStopTheWrite(t *testing.T) {
	for name, spoil := range map[string]func(p *project){
		"no journal at all": func(p *project) { p.put(".orchestra/turns", "a file in the folder's place") },
		"no bodies":         func(p *project) { p.put(".orchestra/turns/blobs", "a file in the folder's place") },
		"no log":            func(p *project) { p.put(".orchestra/turns/chat", "a file in the folder's place") },
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, Limits{})
			p.start("chat", "t1", "")
			if err := os.RemoveAll(p.abs(".orchestra/turns")); err != nil {
				t.Fatal(err)
			}
			spoil(p)
			p.put("a.txt", "old")
			p.write("chat", "t1", "a.txt", "new")
			p.write("chat", "t1", "made.txt", "made")
			p.want("a.txt", "new")
			p.want("made.txt", "made")

			defer p.enter(false)()
			sess := p.sessions[dirName("chat")]
			if len(sess.records) != 2 {
				t.Fatalf("records: %+v", sess.records)
			}
			if b := sess.records[0].Before; b.Kept || b.Why != "journal" {
				t.Errorf("a.txt: %+v", b)
			}
		})
	}
}

func TestRecord_RefusesOutsideTheRootAndGit(t *testing.T) {
	p := newProject(t, Limits{})
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.put(".git/config", "theirs")
	p.put(".orchestra/state.md", "theirs")
	linkDir(t, outside, p.abs("link"))
	for _, rel := range []string{"link/secret", ".git/config", ".GIT/config", ".orchestra/state.md", "../secret", "sub/../.git/config"} {
		calls := 0
		if err := p.Record(context.Background(), "chat", "t1", SourceWrite, []Next{{Path: rel, Hash: hashOf("x")}}, func() error { calls++; return nil }); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Errorf("%s: do ran %d times", rel, calls)
		}
	}
	if recs := p.records("chat"); len(recs) != 0 {
		t.Errorf("recorded: %+v", recs[0])
	}
	if _, err := os.Stat(p.blobPath(hashOf("theirs"))); !os.IsNotExist(err) {
		t.Errorf("a body was kept: %v", err)
	}
}

// One file is one chain, whatever name it was written by.
func TestRecord_LinkedFolderIsTheSameFile(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("real/a.txt", "A")
	linkDir(t, p.abs("real"), p.abs("link"))
	p.write("chat", "t1", "link/a.txt", "B")
	if recs := p.records("chat"); len(recs) != 1 || recs[0].Path != "real/a.txt" {
		t.Fatalf("%+v", recs)
	}
}

// The journal itself must not be led out of the project.
func TestRecord_JournalBehindALinkIsNotWritten(t *testing.T) {
	p := newProject(t, Limits{})
	outside := t.TempDir()
	if err := os.MkdirAll(p.abs(".orchestra"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir(t, outside, p.abs(".orchestra/turns"))
	p.put("a.txt", "old")
	p.write("chat", "t1", "a.txt", "new")
	p.want("a.txt", "new")
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Fatalf("written outside: %v", left)
	}
}

func TestBlob_WrongHashIsRefused(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a.txt", "old")
	p.write("chat", "t1", "a.txt", "new")
	st := p.records("chat")[0].Before
	if err := os.WriteFile(p.blobPath(st.Hash), []byte("odd"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Body(context.Background(), st); err == nil {
		t.Fatalf("body %q was given", got)
	}
	for _, hash := range []string{"", "sha256:", "sha256:../../x", "old"} {
		if _, err := p.Body(context.Background(), State{Kept: true, Hash: hash}); err == nil {
			t.Errorf("hash %q was read", hash)
		}
	}
	// Kept again, the body is mended.
	p.put("b.txt", "old")
	p.write("chat", "t1", "b.txt", "new")
	if got, err := p.Body(context.Background(), st); err != nil || string(got) != "old" {
		t.Fatalf("after keeping it again: %q, %v", got, err)
	}
}

func TestPrune_KeepsWhatAnotherChatNames(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a.txt", "shared")
	p.write("one", "t1", "a.txt", "only one")
	p.write("one", "t1", "a.txt", "x")
	p.put("b.txt", "shared")
	p.start("two", "t1", "drafts")
	p.write("two", "t1", "b.txt", "x")
	if err := p.Prune(map[string]bool{"two": true}); err != nil {
		t.Fatal(err)
	}
	for text, kept := range map[string]bool{"shared": true, "drafts": true, "only one": false} {
		if _, err := os.Stat(p.blobPath(hashOf(text))); (err == nil) != kept {
			t.Errorf("%q: kept %v, want %v", text, err == nil, kept)
		}
	}
	if recs := p.records("one"); len(recs) != 0 {
		t.Errorf("one is still there: %+v", recs)
	}
	if recs := p.records("two"); len(recs) != 1 {
		t.Errorf("two: %+v", recs)
	}
	if err := p.DropSession("two"); err != nil {
		t.Fatal(err)
	}
	if err := p.Prune(nil); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(p.abs(".orchestra/turns/blobs")); len(left) != 0 {
		t.Errorf("bodies nobody names: %v", left)
	}
}

// A line that cannot be read may name any body.
func TestPrune_DamagedJournalKeepsTheBodies(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a.txt", "old")
	p.write("one", "t1", "a.txt", "new")
	p.write("two", "t1", "a.txt", "newer")
	if err := os.WriteFile(p.logPath("two"), []byte("not a line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.reopen(Limits{})
	if err := p.Prune(map[string]bool{"two": true}); err == nil {
		t.Error("nothing was said")
	}
	for _, text := range []string{"old", "new"} {
		if _, err := os.Stat(p.blobPath(hashOf(text))); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
	if _, err := os.Stat(p.logPath("one")); !os.IsNotExist(err) {
		t.Errorf("the other chat's journal is still there: %v", err)
	}
}

func TestLog_TornTailIsDropped(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a.txt", "A")
	p.write("chat", "t1", "a.txt", "B")
	f, err := os.OpenFile(p.logPath("chat"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"kind":"intent","id":9,"chan`); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	p.reopen(Limits{})
	p.write("chat", "t2", "a.txt", "C")
	recs := p.records("chat")
	if len(recs) != 2 || recs[0].After.Hash != hashOf("B") || recs[1].After.Hash != hashOf("C") || recs[1].outcome != landed {
		t.Fatalf("%+v", recs)
	}
	if log, _ := os.ReadFile(p.logPath("chat")); strings.Contains(string(log), `"id":9`) {
		t.Error("the torn line is still in the log")
	}
}

func TestRecord_TwoSessionsAtOnce(t *testing.T) {
	p := newProject(t, Limits{})
	other, err := Open(p.root, Limits{}) // a second core on the same project
	if err != nil {
		t.Fatal(err)
	}
	const writes = 10
	var wg sync.WaitGroup
	for i, s := range []*Store{p.Store, p.Store, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			chat, file := fmt.Sprintf("chat%d", i), fmt.Sprintf("f%d.txt", i)
			for n := range writes {
				text := fmt.Sprintf("%d-%d", i, n)
				if err := s.NoteVersion(chat, file, hashOf(text), Origin{Turn: "t"}); err != nil {
					t.Error(err)
				}
				if err := s.Record(context.Background(), chat, "t", SourceWrite, []Next{{Path: file, Hash: hashOf(text)}}, func() error {
					return os.WriteFile(filepath.Join(p.root, file), []byte(text), 0o644)
				}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	for i := range 3 {
		recs := p.records(fmt.Sprintf("chat%d", i))
		if len(recs) != writes {
			t.Fatalf("chat%d: %d records", i, len(recs))
		}
		for n, r := range recs {
			if r.outcome != landed || r.Seq != int64(n+1) || n > 0 && !same(recs[n-1].After, r.Before) {
				t.Errorf("chat%d record %d: %+v", i, n, r)
			}
		}
	}
}

func TestStore_SessionNamesStayInTheirFolder(t *testing.T) {
	seen := map[string]string{}
	for _, id := range []string{"", "blobs", "gaps", "aside", "saved", "..", "a/b", `a\b`, "nul", "Chat", "chat", "a.", strings.Repeat("x", 300)} {
		name := dirName(id)
		if name == "" || name == "blobs" || name == "gaps" || name == "aside" || name == "saved" || strings.ContainsAny(name, `/\.`) || len(name) > 100 {
			t.Errorf("%q is kept in %q", id, name)
		}
		if was, dup := seen[strings.ToLower(name)]; dup {
			t.Errorf("%q and %q share %q", id, was, name)
		}
		seen[strings.ToLower(name)] = id
	}
}

// The tools drop the spaces around a name, and so does the journal: it is the
// same file.
func TestRecord_NameIsTrimmedAsTheToolsDo(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	if err := p.Record(context.Background(), "chat", "t1", SourceWrite, []Next{{Path: "a ", Hash: hashOf("B")}}, func() error {
		p.put("a", "B")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if recs := p.records("chat"); len(recs) != 1 || recs[0].Path != "a" || recs[0].outcome != landed {
		t.Fatalf("%+v", recs)
	}
}

// Another core dropped the chat's log and wrote a longer one.
func TestLog_DroppedAndGrownAgainIsReadAnew(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.write("chat", "t1", "a", "B")
	other, err := Open(p.root, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if err := other.DropSession("chat"); err != nil {
		t.Fatal(err)
	}
	mine := p.Store
	p.Store = other
	for i := range 5 {
		p.write("chat", "t2", "b", fmt.Sprint(i))
	}
	p.Store = mine
	p.write("chat", "t3", "a", "C")
	recs := mine.sessions["chat"].records
	if len(recs) != 6 || recs[0].Path != "b" || recs[5].Path != "a" || len(p.records("chat")) != 6 {
		t.Fatalf("%d records, %d on the disk", len(recs), len(p.records("chat")))
	}
}

func TestBlob_MendedBodyCountsOnce(t *testing.T) {
	p := newProject(t, Limits{File: 10, Total: 10})
	p.put("a", "123456")
	p.write("chat", "t1", "a", "B")
	if err := os.WriteFile(p.blobPath(hashOf("123456")), []byte("damage"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.put("b", "123456")
	p.write("chat", "t1", "b", "B")
	p.put("c", "1234")
	p.write("chat", "t1", "c", "B")
	if recs := p.records("chat"); !recs[1].Before.Kept || !recs[2].Before.Kept {
		t.Fatalf("%+v, %+v", recs[1].Before, recs[2].Before)
	}
}

// A chat may have a marker and no folder: its first line could not be written.
func TestPrune_DropsMarkersOfChatsThatAreGone(t *testing.T) {
	p := newProject(t, Limits{})
	p.put(".orchestra/turns/gone", "a file in the folder's place")
	p.put(".orchestra/turns/kept", "a file in the folder's place")
	for _, chat := range []string{"gone", "kept"} {
		if err := p.NoteOutside(chat, "t1", "command", "go test"); err == nil {
			t.Fatal("it was written")
		}
	}
	p.reopen(Limits{})
	if err := p.Prune(map[string]bool{"kept": true}); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(p.abs(".orchestra/turns/gaps"))
	if err != nil || len(left) != 1 || !strings.HasPrefix(left[0].Name(), "kept~") {
		t.Fatalf("%v, %v", left, err)
	}
}

// While the log cannot be read, what is told of a turn is remembered, and the
// next process knows that something is missing.
func TestNote_IsKeptWhileTheLogCannotBeRead(t *testing.T) {
	for _, restart := range []bool{false, true} {
		p := newProject(t, Limits{})
		p.put("a", "A")
		p.start("chat", "t1", "")
		p.start("chat", "t2", "")
		// The log is out of reach for a while.
		log, aside := p.logPath("chat"), p.abs("log-aside")
		if err := os.Rename(log, aside); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(log, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := p.NoteVersion("chat", "a", hashOf("B"), Origin{Turn: "t1"}); err == nil {
			t.Error("a version: nothing was said")
		}
		if err := p.NoteOutside("chat", "t2", "command", "go test"); err == nil {
			t.Error("a command: nothing was said")
		}
		if err := os.Remove(log); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(aside, log); err != nil {
			t.Fatal(err)
		}
		if restart {
			p.reopen(Limits{})
			if pl := p.plan("chat", "t2"); !pl.Known || !pl.Incomplete || pl.Why != "lost" {
				t.Errorf("after a restart: %+v", pl)
			}
			continue
		}
		p.write("chat", "t2", "a", "B") // a version of turn 1, accepted in turn 2
		if pl := p.plan("chat", "t2"); len(pl.Items) != 0 || len(pl.Outside) != 1 || pl.Incomplete {
			t.Errorf("%+v", pl)
		}
	}
}
