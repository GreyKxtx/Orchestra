package session

import (
	"fmt"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/llm"
)

// The person pins and unpins a chat while its turn saves a growing
// conversation: in the same core, and in another one.
func TestChangeMarks_BesideATurnsSaves(t *testing.T) {
	const saves, changes = 40, 41 // odd: it ends pinned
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
			marks := turns
			if where == "another core" {
				marks = NewManager()
			}

			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				for i := range saves {
					s.Lock()
					s.AppendUIMessage(sessionfile.UIMessage{Role: "assistant", Text: fmt.Sprint(i)})
					s.AppendHistory([]llm.Message{{Role: llm.RoleAssistant, Content: fmt.Sprint(i)}})
					err := s.Snapshot(dir)
					s.Unlock()
					if err != nil {
						t.Errorf("save %d: %v", i, err)
					}
				}
			}()
			go func() {
				defer wg.Done()
				for i := range changes {
					held, err := marks.GetOrLoad(dir, "s")
					if err != nil {
						t.Errorf("change %d: %v", i, err)
						continue
					}
					held.Lock()
					got, err := held.ChangeMarks(dir, func(m *sessionfile.Marks) { m.Pinned = !m.Pinned })
					held.Unlock()
					if err != nil || got.Pinned != (i%2 == 0) {
						t.Errorf("change %d: pinned %v, %v", i, got.Pinned, err)
					}
				}
			}()
			wg.Wait()

			snap, err := sessionfile.Load(dir, "s")
			if err != nil {
				t.Fatal(err)
			}
			if !snap.Pinned || snap.MarksRevision != changes {
				t.Errorf("marks on disk: %+v, want pinned after %d changes", snap.Marks(), changes)
			}
			if len(snap.UIMessages) != saves || len(snap.History) != saves {
				t.Fatalf("%d rows and %d messages on disk, want %d", len(snap.UIMessages), len(snap.History), saves)
			}
			for i, m := range snap.UIMessages {
				if m.Text != fmt.Sprint(i) {
					t.Errorf("row %d is %q", i, m.Text)
				}
			}
		})
	}
}
