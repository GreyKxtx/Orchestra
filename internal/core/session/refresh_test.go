package session

import (
	"context"
	"testing"
	"time"

	"github.com/orchestra/orchestra/llm"
)

// TestRefresh_PicksUpExternalWrite: simulates a detached
// background core finishing a turn — a *different* Session instance writes a
// newer snapshot, and the cached manager copy must pick it up.
func TestRefresh_PicksUpExternalWrite(t *testing.T) {
	dir := t.TempDir()

	// "Foreground" core: session cached in the manager.
	seed := NewWithID("refresh-1")
	seed.AppendHistory([]llm.Message{{Role: llm.RoleUser, Content: "q1"}})
	seed.Lock()
	if err := seed.Snapshot(dir); err != nil {
		t.Fatal(err)
	}
	seed.Unlock()

	m := NewManager()
	cached, err := m.GetOrLoad(dir, "refresh-1")
	if err != nil {
		t.Fatal(err)
	}

	// Nothing new on disk yet → no refresh.
	if cachedCopy(t, m, "refresh-1").refresh(dir) {
		t.Fatal("refresh with no external write should be a no-op")
	}

	// "Background" core: separate instance loads, appends the finished turn,
	// snapshots. Sleep past the 1s snapshot timestamp granularity edge.
	time.Sleep(20 * time.Millisecond)
	other, err := LoadFromDisk(dir, "refresh-1")
	if err != nil {
		t.Fatal(err)
	}
	other.AppendHistory([]llm.Message{{Role: llm.RoleAssistant, Content: "finished in background"}})
	other.Lock()
	if err := other.Snapshot(dir); err != nil {
		t.Fatal(err)
	}
	other.Unlock()

	if !cachedCopy(t, m, "refresh-1").refresh(dir) {
		t.Fatal("expected refresh after external write")
	}
	cached.Lock()
	n := len(cached.History)
	last := ""
	if n > 0 {
		last = cached.History[n-1].Content
	}
	cached.Unlock()
	if n != 2 || last != "finished in background" {
		t.Fatalf("history not refreshed: len=%d last=%q", n, last)
	}

	// Idempotent: same disk version again → no-op.
	if cachedCopy(t, m, "refresh-1").refresh(dir) {
		t.Fatal("second refresh with same disk state should be a no-op")
	}
}

// TestRefresh_PicksUpTurnBoundaries: refresh
// copies field by field, so a field it forgets goes stale exactly when the
// history beside it changes. Turn boundaries index into that history, and
// SessionMessage refreshes immediately before a turn — stale boundaries here
// would make fork cut a branch in the wrong place.
func TestRefresh_PicksUpTurnBoundaries(t *testing.T) {
	dir := t.TempDir()
	seed := NewWithID("refresh-turns")
	seed.AppendTurnStart(0)
	seed.AppendHistory([]llm.Message{{Role: llm.RoleAssistant, Content: "a1"}})
	seed.Lock()
	if err := seed.Snapshot(dir); err != nil {
		t.Fatal(err)
	}
	seed.Unlock()

	m := NewManager()
	cached, err := m.GetOrLoad(dir, "refresh-turns")
	if err != nil {
		t.Fatal(err)
	}

	// A background core finishes a second turn.
	time.Sleep(20 * time.Millisecond)
	other, err := LoadFromDisk(dir, "refresh-turns")
	if err != nil {
		t.Fatal(err)
	}
	other.AppendTurnStart(len(other.History))
	other.AppendHistory([]llm.Message{{Role: llm.RoleAssistant, Content: "a2"}})
	other.Lock()
	if err := other.Snapshot(dir); err != nil {
		t.Fatal(err)
	}
	other.Unlock()

	if !cachedCopy(t, m, "refresh-turns").refresh(dir) {
		t.Fatal("expected refresh after external write")
	}
	cached.Lock()
	got := cached.TurnStarts()
	histLen := len(cached.History)
	cached.Unlock()
	if len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("TurnStarts = %v, want [0 1] — boundaries must refresh with the history they index", got)
	}
	if histLen != 2 {
		t.Fatalf("History = %d, want 2", histLen)
	}
}

// TestRefresh_SkipsBusySession: a running local turn must
// never be clobbered by a disk reload.
func TestRefresh_SkipsBusySession(t *testing.T) {
	dir := t.TempDir()
	seed := NewWithID("refresh-busy")
	seed.Lock()
	if err := seed.Snapshot(dir); err != nil {
		t.Fatal(err)
	}
	seed.Unlock()

	m := NewManager()
	cached, err := m.GetOrLoad(dir, "refresh-busy")
	if err != nil {
		t.Fatal(err)
	}

	// External newer write.
	time.Sleep(20 * time.Millisecond)
	other, err := LoadFromDisk(dir, "refresh-busy")
	if err != nil {
		t.Fatal(err)
	}
	other.AppendHistory([]llm.Message{{Role: llm.RoleAssistant, Content: "external"}})
	other.Lock()
	if err := other.Snapshot(dir); err != nil {
		t.Fatal(err)
	}
	other.Unlock()

	// Mark the cached copy busy (turn in flight).
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	cached.Lock()
	cached.SetCancel(cancel)
	cached.Unlock()

	if cachedCopy(t, m, "refresh-busy").refresh(dir) {
		t.Fatal("busy session must not be refreshed")
	}

	cached.Lock()
	cached.ClearCancel()
	cached.Unlock()
	if !cachedCopy(t, m, "refresh-busy").refresh(dir) {
		t.Fatal("refresh should proceed once the session is idle")
	}
}

// TestRefresh_OwnSnapshotIgnored: our own Snapshot() writes
// must not be mistaken for external updates.
func TestRefresh_OwnSnapshotIgnored(t *testing.T) {
	dir := t.TempDir()
	m := NewManager()
	s := m.Create()
	s.AppendHistory([]llm.Message{{Role: llm.RoleUser, Content: "hi"}})
	s.Lock()
	if err := s.Snapshot(dir); err != nil {
		t.Fatal(err)
	}
	s.Unlock()

	if cachedCopy(t, m, s.ID).refresh(dir) {
		t.Fatal("own snapshot must not trigger a refresh")
	}
}

func cachedCopy(t *testing.T, m *Manager, id string) *Session {
	t.Helper()
	s, err := m.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
