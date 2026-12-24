package sessionfile

import (
	"errors"
	"io/fs"
	"os"
	"testing"
	"time"
)

func TestUpdateMarks_ChangesNothingElse(t *testing.T) {
	root := t.TempDir()
	saveWithAge(t, root, "s", time.Hour)
	before, stamp, err := LoadStamped(root, "s")
	if err != nil {
		t.Fatal(err)
	}
	up, err := UpdateMarks(root, "s", func(m *Marks) { m.Title, m.Pinned = "a name", true })
	if err != nil {
		t.Fatal(err)
	}
	after, now, err := LoadStamped(root, "s")
	if err != nil {
		t.Fatal(err)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("updated_at went from %v to %v", before.UpdatedAt, after.UpdatedAt)
	}
	if after.Title != "a name" || !after.Pinned || after.Archived || up.Meta.Title != "a name" || !up.Meta.Pinned {
		t.Errorf("the file has %+v, the answer %+v", after.Marks(), up.Meta)
	}
	if up.Before != stamp || up.After != now || stamp == now {
		t.Errorf("stamps %+v → %+v, the answer says %+v → %+v", stamp, now, up.Before, up.After)
	}
	if _, err := UpdateMarks(root, "nobody", func(*Marks) {}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a session that is not there: %v", err)
	}
}

// Whoever holds an older copy — another core in its turn — saves its answer
// and not its old marks.
func TestSave_KeepsMarksNewerThanItsCopy(t *testing.T) {
	root := t.TempDir()
	if err := Save(root, &Snapshot{ID: "s", Title: "first"}); err != nil {
		t.Fatal(err)
	}
	copied, err := Load(root, "s")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateMarks(root, "s", func(m *Marks) { m.Title, m.Archived = "renamed", true }); err != nil {
		t.Fatal(err)
	}
	copied.UIMessages = append(copied.UIMessages, UIMessage{Role: "assistant", Text: "the answer"})
	if err := Save(root, copied); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root, "s")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "renamed" || !got.Archived || len(got.UIMessages) != 1 {
		t.Errorf("on disk: %+v, %d rows", got.Marks(), len(got.UIMessages))
	}
	if copied.Title != "renamed" {
		t.Errorf("the copy still says %q", copied.Title)
	}
}

func TestFork_IsNeitherPinnedNorArchived(t *testing.T) {
	src := &Snapshot{ID: "s", Title: "t", Pinned: true, Archived: true, MarksRevision: 4, TurnStarts: []int{0, 0},
		UIMessages: []UIMessage{{Role: "user", Text: "a"}, {Role: "assistant"}, {Role: "user", Text: "b"}}}
	branch, err := ForkSnapshot(src, 2, "branch")
	if err != nil {
		t.Fatal(err)
	}
	if branch.Pinned || branch.Archived {
		t.Errorf("the branch has the original's marks: %+v", branch.Marks())
	}
}

// unlockable has Lock fail for the session.
func unlockable(t *testing.T, root, id string) {
	t.Helper()
	_ = os.Remove(lockPath(root, id))
	if err := os.Mkdir(lockPath(root, id), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Without the lock the conversation just read may not be the last any more.
func TestUpdateMarks_NotWithoutTheLock(t *testing.T) {
	root := t.TempDir()
	saveWithAge(t, root, "s", time.Hour)
	unlockable(t, root, "s")
	_, err := UpdateMarks(root, "s", func(m *Marks) { m.Pinned = true })
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error %v", err)
	}
	if got, err := Load(root, "s"); err != nil || got.Pinned {
		t.Errorf("written without the lock: %+v %v", got.Marks(), err)
	}
}
