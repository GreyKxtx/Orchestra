package sessionfile

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A read that runs out of time has read the chats worked in last: the files are
// taken by the time they were written, not by name.
func TestEachMeta_TakesTheNewestFilesFirst(t *testing.T) {
	root := t.TempDir()
	// By name a, b, c; by time b, c, a.
	ages := map[string]time.Duration{"a": 3 * time.Hour, "b": time.Hour, "c": 2 * time.Hour}
	for id, age := range ages {
		if err := Save(root, &Snapshot{ID: id}); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(sessionsDir(root), id+".json"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var read []string
	err := EachMeta(ctx, root, func(m Meta) {
		read = append(read, m.ID)
		if len(read) == 2 {
			cancel() // the time is up
		}
	})
	if err == nil || !slices.Equal(read, []string{"b", "c"}) {
		t.Fatalf("read %v, err %v; want the two newest, b and c, and the time run out", read, err)
	}
}
