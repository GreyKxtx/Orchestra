package turnstore

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

func (p *project) remove(rel string) {
	p.t.Helper()
	if err := os.Remove(p.abs(rel)); err != nil {
		p.t.Fatal(err)
	}
}

// delete is a turn's deletion through the journal.
func (p *project) delete(session, turn, rel string) {
	p.t.Helper()
	if err := p.Record(context.Background(), session, turn, SourceDelete, []Next{{Path: rel, Absent: true}}, func() error {
		return os.Remove(p.abs(rel))
	}); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) plan(session string, cut ...string) Plan {
	p.t.Helper()
	pl, err := p.Plan(context.Background(), session, cut)
	if err != nil {
		p.t.Fatal(err)
	}
	return pl
}

// verdicts is a plan in short: "path verdict reason".
func verdicts(items []Item) string {
	var out []string
	for _, it := range items {
		out = append(out, strings.TrimSpace(it.Path+" "+string(it.Verdict)+" "+it.Reason))
	}
	return strings.Join(out, "; ")
}

func TestPlan_FourVerdicts(t *testing.T) {
	p := newProject(t, Limits{File: 10})
	p.put("big", "more than ten bytes")
	for _, rel := range []string{"back", "same", "changed", "gone"} {
		p.put(rel, "A")
	}
	p.start("chat", "t1", "")
	p.write("chat", "t1", "before", "A") // not cut
	p.start("chat", "t2", "drafts")
	for _, rel := range []string{"back", "same", "changed", "big", "new"} {
		p.write("chat", "t2", rel, "B")
	}
	p.delete("chat", "t2", "gone")
	if err := p.NoteOutside("chat", "t1", "command", "go test"); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteOutside("chat", "t2", "commit", "a commit"); err != nil {
		t.Fatal(err)
	}
	p.put("same", "A")
	p.put("changed", "a person was here")

	p.reopen(Limits{File: 10})
	pl := p.plan("chat", "t2")
	want := "back restore; big cannot size; changed changed since; gone restore; new restore; same same"
	if got := verdicts(pl.Items); got != want {
		t.Errorf("items:\n got %s\nwant %s", got, want)
	}
	if !pl.Known || string(pl.Pending) != "drafts" || pl.Digest == "" || pl.Session != "chat" || !slices.Equal(pl.Turns, []string{"t2"}) {
		t.Errorf("plan: %+v", pl)
	}
	if len(pl.Outside) != 1 || pl.Outside[0] != (Outside{Turn: "t2", Kind: "commit", What: "a commit"}) {
		t.Errorf("outside: %+v", pl.Outside)
	}
	if again := p.plan("chat", "t2"); again.Digest != pl.Digest {
		t.Error("the digest of the same list is another")
	}
	p.put("back", "C")
	if moved := p.plan("chat", "t2"); moved.Digest == pl.Digest {
		t.Error("the digest of another list is the same")
	}
}

func TestPlan_NoRecordIsNotKnown(t *testing.T) {
	p := newProject(t, Limits{})
	if pl := p.plan("old", "t1"); pl.Known || pl.Why != "no_record" || len(pl.Items) != 0 {
		t.Errorf("a chat without a journal: %+v", pl)
	}
	if _, err := os.Stat(p.abs(".orchestra")); !os.IsNotExist(err) {
		t.Errorf("asking left something behind: %v", err)
	}
	// The journal began in the middle of the chat.
	p.start("chat", "t2", "")
	p.write("chat", "t2", "a", "B")
	if pl := p.plan("chat", "t1", "t2"); pl.Known || len(pl.Items) != 0 {
		t.Errorf("the first turn has no record: %+v", pl)
	}
	if pl := p.plan("chat", "t2", "t3"); pl.Known {
		t.Errorf("a later turn has no record: %+v", pl)
	}
	if pl := p.plan("chat"); pl.Known || pl.Digest == "" {
		t.Errorf("no turns: %+v", pl)
	}
}

func TestPlan_EditBetweenTurnsBreaksTheChain(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t2", "")
	p.write("chat", "t2", "a", "B")
	p.put("a", "C: a person's")
	p.start("chat", "t3", "")
	p.write("chat", "t3", "a", "D")
	pl := p.plan("chat", "t2", "t3")
	if got := verdicts(pl.Items); got != "a changed between" {
		t.Fatalf("items: %s", got)
	}
	res, err := p.Restore(context.Background(), pl, pl.Digest, nil)
	if err != nil || len(res.Restored) != 0 || verdicts(res.Skipped) != "a changed between" {
		t.Fatalf("%+v, %v", res, err)
	}
	p.want("a", "D")
	// To the start of turn 3 there is no gap: the person's text comes back.
	pl = p.plan("chat", "t3")
	if got := verdicts(pl.Items); got != "a restore" {
		t.Fatalf("items: %s", got)
	}
	if _, err := p.Restore(context.Background(), pl, pl.Digest, nil); err != nil {
		t.Fatal(err)
	}
	p.want("a", "C: a person's")
}

func TestPlan_AcceptedLaterBelongsToItsTurn(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.put("b", "A")
	for _, turn := range []string{"t2", "t3", "t4"} {
		p.start("chat", turn, "")
	}
	for rel, turn := range map[string]string{"a": "t2", "b": "t3"} {
		if err := p.NoteVersion("chat", rel, hashOf("B"), Origin{Turn: turn}); err != nil {
			t.Fatal(err)
		}
		p.write("chat", "t4", rel, "B") // accepted after turn 4
	}
	pl := p.plan("chat", "t3", "t4")
	if got := verdicts(pl.Items); got != "b restore" {
		t.Fatalf("items: %s", got)
	}
	if _, err := p.Restore(context.Background(), pl, pl.Digest, nil); err != nil {
		t.Fatal(err)
	}
	p.want("a", "B")
	p.want("b", "A")
}

// A version of a turn that stays, accepted over one that goes, is not undone
// with it, not even when its text is what the cut turn wrote.
func TestPlan_KeptVersionAmongCutOnesIsAGap(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	p.start("chat", "t2", "")
	p.write("chat", "t2", "a", "B")
	p.write("chat", "t1", "a", "C")
	p.write("chat", "t1", "a", "B")
	if got := verdicts(p.plan("chat", "t2").Items); got != "a changed other_turn" {
		t.Fatalf("items: %s", got)
	}
}

func TestPlan_SameContentAgain(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	for turn, text := range []string{1: "B", 2: "C", 3: "B"} {
		if turn == 0 {
			continue
		}
		id := string(rune('0' + turn))
		p.start("chat", id, "")
		if err := p.NoteVersion("chat", "a", hashOf(text), Origin{Turn: id}); err != nil {
			t.Fatal(err)
		}
		p.write("chat", id, "a", text)
	}
	pl := p.plan("chat", "2", "3")
	if got := verdicts(pl.Items); got != "a same" {
		t.Fatalf("items: %s", got)
	}
	if _, err := p.Restore(context.Background(), pl, pl.Digest, nil); err != nil {
		t.Fatal(err)
	}
	p.want("a", "B")
	// What is undone no longer stands between turn 1 and the disk.
	if got := verdicts(p.plan("chat", "1").Items); got != "a restore" {
		t.Fatalf("back to turn 1: %s", got)
	}
}

func TestPlan_WhatIsNotKnownIsNotReturned(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.put("b", "A")
	p.start("chat", "t1", "")
	// The file became something else than was said.
	if err := p.Record(context.Background(), "chat", "t1", SourceWrite, []Next{{Path: "a", Hash: hashOf("B")}}, func() error {
		p.put("a", "not B")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p.write("chat", "t1", "b", "B")
	if got := verdicts(p.plan("chat", "t1").Items); got != "a changed unknown; b restore" {
		t.Fatalf("items: %s", got)
	}
	// A body that is gone.
	if err := os.Remove(p.blobPath(hashOf("A"))); err != nil {
		t.Fatal(err)
	}
	if got := verdicts(p.plan("chat", "t1").Items); got != "a changed unknown; b cannot lost" {
		t.Fatalf("items: %s", got)
	}
	// A line of the log that cannot be read may have been about any file.
	p.write("chat", "t1", "c", "C")
	f, err := os.OpenFile(p.logPath("chat"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\x00\x00\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if pl := p.plan("chat", "t1"); !strings.HasSuffix(verdicts(pl.Items), "c cannot journal") || !pl.Known || !pl.Incomplete || pl.Why != "damaged" {
		t.Fatalf("%+v", pl)
	}
	// Not so for a turn that began after it.
	p.start("chat", "t2", "")
	p.write("chat", "t2", "c", "D")
	if pl := p.plan("chat", "t2"); verdicts(pl.Items) != "c restore" || pl.Incomplete || pl.Why != "" {
		t.Fatalf("%+v", pl)
	}
}

func TestPlan_JournalFailureIsInTheList(t *testing.T) {
	p := newProject(t, Limits{})
	p.start("chat", "t1", "")
	// Bodies have nowhere to go.
	if err := os.RemoveAll(p.abs(".orchestra/turns/blobs")); err != nil {
		t.Fatal(err)
	}
	p.put("a", "A")
	p.start("chat", "t2", "")
	if err := os.RemoveAll(p.abs(".orchestra/turns/blobs")); err != nil {
		t.Fatal(err)
	}
	p.put(".orchestra/turns/blobs", "a file in the folder's place")
	p.write("chat", "t2", "a", "B")
	p.remove(".orchestra/turns/blobs")
	p.start("chat", "t3", "")
	if got := verdicts(p.plan("chat", "t2", "t3").Items); got != "a cannot journal" {
		t.Fatalf("items: %s", got)
	}
}

// Rights a person gave the file since are not taken back with its text.
func TestPlan_ModeAPersonSetStays(t *testing.T) {
	st := func(mode uint32) State { return State{Hash: "x", Mode: mode} }
	rec := func(before, after State) *record { return &record{Change: Change{Before: before, After: after}} }
	for name, tc := range map[string]struct {
		chain []*record
		now   uint32
		want  uint32
	}{
		"a turn's doing":     {[]*record{rec(st(0o755), st(0o644))}, 0o644, 0o755},
		"after the turns":    {[]*record{rec(st(0o644), st(0o644))}, 0o600, 0o600},
		"between two turns":  {[]*record{rec(st(0o755), st(0o644)), rec(st(0o600), st(0o600))}, 0o600, 0o600},
		"deleted and made":   {[]*record{rec(st(0o755), State{Absent: true}), rec(State{Absent: true}, st(0o644))}, 0o644, 0o755},
		"made with a script": {[]*record{rec(st(0o755), State{Absent: true})}, 0, 0o755},
	} {
		if got := modeToReturn(tc.chain, st(tc.now), tc.chain[0].Before); got != tc.want {
			t.Errorf("%s: %o, want %o", name, got, tc.want)
		}
	}
}

// A change that could not be written down is told of after a restart too, and
// only of the turns it may belong to.
func TestPlan_LostLineIsToldAfterARestart(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	log := p.logPath("chat")
	if err := os.Chmod(log, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteOutside("chat", "t1", "command", "go test"); err == nil {
		t.Skip("a read-only file is written here all the same")
	}
	p.write("chat", "t1", "a", "B")
	if pl := p.plan("chat", "t1"); verdicts(pl.Items) != "a cannot journal" || pl.Incomplete {
		t.Fatalf("in the same process: %+v", pl)
	}
	if err := os.Chmod(log, 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		p.reopen(Limits{})
		if pl := p.plan("chat", "t1"); !pl.Known || !pl.Incomplete || pl.Why != "lost" {
			t.Fatalf("after a restart: %+v", pl)
		}
	}
	p.start("chat", "t2", "")
	p.write("chat", "t2", "a", "C")
	p.reopen(Limits{})
	if pl := p.plan("chat", "t1", "t2"); !pl.Incomplete || verdicts(pl.Items) != "a cannot journal" {
		t.Fatalf("both turns: %+v", pl)
	}
	if pl := p.plan("chat", "t2"); pl.Incomplete || verdicts(pl.Items) != "a restore" {
		t.Fatalf("the turn after: %+v", pl)
	}
	if left, _ := os.ReadDir(p.abs(".orchestra/turns/gaps")); len(left) != 0 {
		t.Errorf("markers left: %v", left)
	}
}

// Written after all, by the process that could not at first: nothing is missing.
func TestPlan_LineWrittenLaterIsNoGap(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.start("chat", "t1", "")
	log := p.logPath("chat")
	if err := os.Chmod(log, 0o444); err != nil {
		t.Fatal(err)
	}
	p.write("chat", "t1", "a", "B")
	if err := os.Chmod(log, 0o644); err != nil {
		t.Fatal(err)
	}
	p.write("chat", "t1", "b", "B")
	p.reopen(Limits{})
	pl := p.plan("chat", "t1")
	if left, _ := os.ReadDir(p.abs(".orchestra/turns/gaps")); len(left) != 0 || pl.Incomplete || !strings.HasSuffix(verdicts(pl.Items), "b restore") {
		t.Fatalf("%+v, markers %v", pl, left)
	}
}
