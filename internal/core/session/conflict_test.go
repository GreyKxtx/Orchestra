package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
)

func note(text string) sessionfile.UIMessage {
	return sessionfile.UIMessage{Role: "system", SystemKind: "info", Text: text}
}

func addNote(root, text string) func(*Session) error {
	return func(s *Session) error {
		s.Lock()
		defer s.Unlock()
		s.AppendUIMessage(note(text))
		return s.Snapshot(root)
	}
}

func texts(t *testing.T, root, id string) string {
	t.Helper()
	snap, err := sessionfile.Load(root, id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range snap.UIMessages {
		out = append(out, m.Text)
	}
	return strings.Join(out, "|")
}

// twoManagers hold the same chat, as two cores do.
func twoManagers(t *testing.T) (root, id string, a, b *Manager) {
	t.Helper()
	root, id = t.TempDir(), "chat"
	a, b = NewManager(), NewManager()
	a.CreateWithID(id)
	if err := a.Update(root, id, addNote(root, "first")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.GetOrLoad(root, id); err != nil {
		t.Fatal(err)
	}
	return root, id, a, b
}

func TestSnapshot_RefusesToGoOverAnothersVersion(t *testing.T) {
	root, id, a, b := twoManagers(t)
	old, err := b.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Update(root, id, addNote(root, "second")); err != nil {
		t.Fatal(err)
	}
	if err := addNote(root, "mine")(old); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("want ErrChangedOnDisk, got %v", err)
	}
	if got := texts(t, root, id); got != "first|second" {
		t.Errorf("on disk: %s", got)
	}
	if err := b.Update(root, id, addNote(root, "mine")); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, root, id); got != "first|second|mine" {
		t.Errorf("after the refresh, on disk: %s", got)
	}
}

// The clock of some systems moves in steps longer than a save takes.
func TestSnapshot_SeesAWriteOfTheSameMoment(t *testing.T) {
	root, id, _, b := twoManagers(t)
	path := filepath.Join(root, ".orchestra", "sessions", id+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	file["revision"] = file["revision"].(float64) + 1
	file["title"] = "written in the same tick"
	if raw, err = json.Marshal(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := b.GetOrLoad(root, id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Title() != "written in the same tick" {
		t.Errorf("the other write went unnoticed; title %q", s.Title())
	}
}

// A version of Orchestra from before revisions rewrites the file without one.
func TestSnapshot_SeesAWriteWithoutARevision(t *testing.T) {
	root, id, _, b := twoManagers(t)
	path := filepath.Join(root, ".orchestra", "sessions", id+".json")
	old := `{"version":4,"id":"chat","created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T03:04:06Z",` +
		`"history":[],"ui_messages":[{"role":"system","text":"by the old version"}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := b.Update(root, id, addNote(root, "mine")); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, root, id); got != "by the old version|mine" {
		t.Errorf("on disk: %s", got)
	}
}

func TestSnapshot_ARunningTurnWritesItsAnswer(t *testing.T) {
	root, id, a, b := twoManagers(t)
	s, err := b.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	s.Lock()
	s.SetCancel(func() {})
	s.Unlock()
	if err := a.Update(root, id, addNote(root, "meanwhile")); err != nil {
		t.Fatal(err)
	}
	if err := addNote(root, "the answer")(s); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, root, id); !strings.Contains(got, "the answer") {
		t.Errorf("on disk: %s", got)
	}
}

// A deletion that could not be carried out gives the chat back with what its
// turn had to say while nothing was written.
func TestEndClose_WritesTheAnswerHeldBackMeanwhile(t *testing.T) {
	root, id, a, b := twoManagers(t)
	s, err := b.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	s.Lock()
	s.SetCancel(func() {})
	s.Unlock()
	s.BeginClose()
	if err := addNote(root, "the answer")(s); err != nil {
		t.Fatal(err)
	}
	s.Lock()
	s.ClearCancel()
	s.Unlock()
	if err := a.Update(root, id, addNote(root, "meanwhile")); err != nil {
		t.Fatal(err)
	}
	if err := s.EndClose(root); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, root, id); !strings.Contains(got, "the answer") {
		t.Errorf("on disk: %s", got)
	}
}

func TestSnapshot_RefusesUnderAnotherProcessesTurn(t *testing.T) {
	root, id, _, b := twoManagers(t)
	lock := fmt.Sprintf(`{"pid":%d,"started_at":%q}`, os.Getppid(), time.Now().UTC().Format(time.RFC3339Nano))
	if err := os.WriteFile(turnLockPath(root, id), []byte(lock), 0o600); err != nil {
		t.Fatal(err)
	}
	err := b.Update(root, id, addNote(root, "mine"))
	var active *TurnActiveError
	if !errors.As(err, &active) || active.PID != os.Getppid() {
		t.Fatalf("want the other process's turn as the reason, got %v", err)
	}
	if err := os.Remove(turnLockPath(root, id)); err != nil {
		t.Fatal(err)
	}
	// What was refused does not come in with the next change.
	if err := b.Update(root, id, addNote(root, "later")); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, root, id); got != "first|later" {
		t.Errorf("on disk: %s", got)
	}
}

func TestDelete_TakesTheLockFileToo(t *testing.T) {
	root, id, _, _ := twoManagers(t)
	if err := DeleteSnapshot(root, id); err != nil {
		t.Fatal(err)
	}
	left, err := filepath.Glob(filepath.Join(root, ".orchestra", "sessions", "*"))
	if err != nil || len(left) != 0 {
		t.Errorf("left behind: %v %v", left, err)
	}
}

const (
	conflictWriters = 3
	conflictNotes   = 8
)

// Several processes change one chat at once, each by its own copy, with a turn
// now and then: everything each of them wrote is there.
func TestUpdate_SeveralProcessesLoseNothing(t *testing.T) {
	if root := os.Getenv("ORCH_SESSION_WRITER_ROOT"); root != "" {
		writeNotes(t, root, os.Getenv("ORCH_SESSION_WRITER_NAME"))
		return
	}
	root := t.TempDir()
	m := NewManager()
	m.CreateWithID("chat")
	if err := m.Update(root, "chat", addNote(root, "first")); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range conflictWriters {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestUpdate_SeveralProcessesLoseNothing$", "-test.count=1")
			cmd.Env = append(os.Environ(), "ORCH_SESSION_WRITER_ROOT="+root, fmt.Sprintf("ORCH_SESSION_WRITER_NAME=w%d", i))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("writer %d: %v\n%s", i, err, out)
			}
		}()
	}
	wg.Wait()
	got := "|" + texts(t, root, "chat") + "|"
	for i := range conflictWriters {
		for n := range conflictNotes {
			if want := fmt.Sprintf("|w%d-%d|", i, n); strings.Count(got, want) != 1 {
				t.Errorf("%s is there %d times", want, strings.Count(got, want))
			}
		}
	}
	if t.Failed() {
		t.Log(got)
	}
}

// writeNotes is one of the processes. Every fourth note is written by a turn,
// which has the chat to itself; the others wait for turns to end.
func writeNotes(t *testing.T, root, name string) {
	m := NewManager()
	deadline := time.Now().Add(90 * time.Second)
	for n := 0; n < conflictNotes; {
		if time.Now().After(deadline) {
			t.Fatalf("%s got to note %d only", name, n)
		}
		text := fmt.Sprintf("%s-%d", name, n)
		err := func() error {
			if n%4 != 3 {
				return m.Update(root, "chat", addNote(root, text))
			}
			release, err := AcquireTurnLock(root, "chat")
			if err != nil {
				return err
			}
			defer release()
			s, err := m.GetOrLoad(root, "chat")
			if err != nil {
				return err
			}
			s.Lock()
			s.SetCancel(func() {})
			s.Unlock()
			defer func() { s.Lock(); s.ClearCancel(); s.Unlock() }()
			return addNote(root, text)(s)
		}()
		var active *TurnActiveError
		switch {
		case err == nil:
			n++
		case errors.As(err, &active), errors.Is(err, ErrChangedOnDisk):
			time.Sleep(time.Millisecond)
		default:
			t.Fatal(err)
		}
	}
}

// The turn goes on while a client's rows are merged into the chat: what it says
// between the reading and the writing is not lost to the older list.
func TestFollowTurn_WhatIsSaidDuringAMergeStays(t *testing.T) {
	s := NewWithID("s")
	said, changed := "one", true
	s.Lock()
	defer s.Unlock()
	s.FollowTurn("t1", func() ([]sessionfile.UIMessage, bool) {
		was := changed
		changed = false
		return []sessionfile.UIMessage{{Role: "assistant", TurnID: "t1", Text: said}}, was
	})
	merged := append(s.UIMessages(), sessionfile.UIMessage{Role: "system", Text: "a note"})
	said, changed = "one two", true
	s.SetUIMessages(merged)
	got := s.UIMessages()
	if len(got) != 2 || got[0].Text != "one two" || got[1].Text != "a note" {
		t.Errorf("the chat is %+v", got)
	}
}
