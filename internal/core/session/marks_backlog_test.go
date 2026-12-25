package session

import (
	"testing"

	"github.com/orchestra/orchestra/internal/sessionfile"
)

// The person ties the chat to a task while its turn runs: in the same core, and
// in another one, whose change this copy only finds in the file.
func TestMarks_BacklogIDSurvivesARunningTurn(t *testing.T) {
	for _, where := range []string{"same core", "another core"} {
		t.Run(where, func(t *testing.T) {
			dir := t.TempDir()
			turns := NewManager()
			s := turns.CreateWithID("s")
			s.Lock()
			if err := s.Snapshot(dir); err != nil {
				t.Fatal(err)
			}
			s.SetCancel(func() {}) // a turn runs
			s.Unlock()
			before, err := sessionfile.Load(dir, "s")
			if err != nil {
				t.Fatal(err)
			}

			marks := turns
			if where == "another core" {
				marks = NewManager()
			}
			held, err := marks.GetOrLoad(dir, "s")
			if err != nil {
				t.Fatal(err)
			}
			held.Lock()
			meta, err := held.ChangeMarks(dir, func(m *sessionfile.Marks) { m.BacklogID = "ORC-12" })
			held.Unlock()
			if err != nil || meta.BacklogID != "ORC-12" || held.BacklogID() != "ORC-12" {
				t.Fatalf("the answer says %q, the session %q, %v", meta.BacklogID, held.BacklogID(), err)
			}
			now, err := sessionfile.Load(dir, "s")
			if err != nil {
				t.Fatal(err)
			}
			if now.BacklogID != "ORC-12" || !now.UpdatedAt.Equal(before.UpdatedAt) {
				t.Errorf("on disk %q, updated_at %v, was %v", now.BacklogID, now.UpdatedAt, before.UpdatedAt)
			}

			s.Lock()
			s.AppendUIMessage(sessionfile.UIMessage{Role: "assistant", Text: "the answer"})
			err = s.Snapshot(dir)
			s.ClearCancel()
			s.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			after, err := LoadFromDisk(dir, "s")
			if err != nil {
				t.Fatal(err)
			}
			if after.BacklogID() != "ORC-12" || s.BacklogID() != "ORC-12" || len(after.UIMessages()) != 1 {
				t.Errorf("after the turn's save: %q on disk, %q in memory, %d rows", after.BacklogID(), s.BacklogID(), len(after.UIMessages()))
			}
		})
	}
}
