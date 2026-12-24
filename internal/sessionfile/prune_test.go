package sessionfile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func saveWithAge(t *testing.T, root, id string, age time.Duration) {
	t.Helper()
	if err := Save(root, &Snapshot{ID: id, Title: id}); err != nil {
		t.Fatal(err)
	}
	// Save stamps UpdatedAt with now; rewrite the file with the wanted age.
	snap, err := Load(root, id)
	if err != nil {
		t.Fatal(err)
	}
	snap.UpdatedAt = time.Now().Add(-age)
	data, _ := json.MarshalIndent(snap, "", "  ")
	if err := os.WriteFile(snapshotPath(root, id), data, 0o600); err != nil {
		t.Fatal(err)
	}
	// A sidecar, so the test sees it go with the session.
	if err := os.WriteFile(filepath.Join(sessionsDir(root), id+".events.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Prune keeps the newest keep sessions and everything a core still holds,
// and removes what is older than maxAge; sidecars go with their session.
func TestPrune_KeepsTheNewestAndTheProtected(t *testing.T) {
	root := t.TempDir()
	saveWithAge(t, root, "oldest", 72*time.Hour)
	saveWithAge(t, root, "older", 48*time.Hour)
	saveWithAge(t, root, "held", 36*time.Hour)
	saveWithAge(t, root, "newest", time.Hour)

	removed, err := Prune(root, 2, 0, map[string]bool{"held": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 || removed[0] != "older" || removed[1] != "oldest" {
		t.Fatalf("removed %v, want [older oldest]", removed)
	}
	metas, _ := ListMeta(root)
	if len(metas) != 2 || metas[0].ID != "newest" || metas[1].ID != "held" {
		t.Fatalf("left %+v", metas)
	}
	if _, err := os.Stat(filepath.Join(sessionsDir(root), "older.events.jsonl")); !os.IsNotExist(err) {
		t.Fatal("the pruned session's sidecar survived")
	}
}

func TestPrune_ByAgeAndUnbounded(t *testing.T) {
	root := t.TempDir()
	saveWithAge(t, root, "old", 10*24*time.Hour)
	saveWithAge(t, root, "recent", time.Hour)
	if removed, err := Prune(root, -1, 0, nil); err != nil || len(removed) != 0 {
		t.Fatalf("unbounded prune removed %v, %v", removed, err)
	}
	removed, err := Prune(root, -1, 7*24*time.Hour, nil)
	if err != nil || len(removed) != 1 || removed[0] != "old" {
		t.Fatalf("removed %v, %v; want [old]", removed, err)
	}
}

// What the person pinned or archived is theirs to delete, and takes no place
// from the chats retention counts.
func TestPrune_KeepsPinnedAndArchived(t *testing.T) {
	root := t.TempDir()
	saveWithAge(t, root, "pinned", time.Minute)
	saveWithAge(t, root, "newest", time.Hour)
	saveWithAge(t, root, "ordinary", 24*time.Hour)
	saveWithAge(t, root, "archived", 72*time.Hour)
	mark := func(id string, change func(*Marks)) {
		t.Helper()
		if _, err := UpdateMarks(root, id, change); err != nil {
			t.Fatal(err)
		}
	}
	mark("pinned", func(m *Marks) { m.Pinned = true })
	mark("archived", func(m *Marks) { m.Archived = true })

	removed, err := Prune(root, 1, 48*time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != "ordinary" {
		t.Fatalf("removed %v, want [ordinary]", removed)
	}
	metas, _ := ListMeta(root)
	if len(metas) != 3 || !metas[0].Pinned || metas[1].ID != "newest" || !metas[2].Archived {
		t.Fatalf("left %+v", metas)
	}
}

// The person pins a chat, in another process, after the list was read.
func TestPrune_LooksAgainBeforeItDeletes(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"pinned", "archived", "ordinary"} {
		saveWithAge(t, root, id, time.Hour)
	}
	metas, err := ListMeta(root)
	if err != nil {
		t.Fatal(err)
	}
	for id, change := range map[string]func(*Marks){
		"pinned":   func(m *Marks) { m.Pinned = true },
		"archived": func(m *Marks) { m.Archived = true },
	} {
		if _, err := UpdateMarks(root, id, change); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := pruneListed(root, metas, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != "ordinary" {
		t.Errorf("removed %v, want [ordinary]", removed)
	}
	if left, _ := ListMeta(root); len(left) != 2 {
		t.Errorf("left %+v", left)
	}
	if _, err := os.Stat(lockPath(root, "ordinary")); !os.IsNotExist(err) {
		t.Errorf("the deleted chat's lock file: %v", err)
	}
}

func TestPrune_KeepsWhatItCannotLock(t *testing.T) {
	root := t.TempDir()
	saveWithAge(t, root, "s", time.Hour)
	unlockable(t, root, "s")
	if removed, err := Prune(root, 0, 0, nil); len(removed) != 0 || err == nil {
		t.Errorf("removed %v, error %v", removed, err)
	}
}
