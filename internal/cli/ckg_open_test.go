package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The commands that read the code graph opened its database by themselves and
// died on a damaged one, which the core sets aside and builds again.
func TestOpenGraph_ADamagedDatabaseIsMadeAnew(t *testing.T) {
	root := t.TempDir()
	db := filepath.Join(root, ".orchestra", "ckg.db")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db, []byte(strings.Repeat("not a database\n", 500)), 0o644); err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	store, err := openGraph(root, &said)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.DB().ExecContext(context.Background(), `SELECT count(*) FROM nodes`); err != nil {
		t.Errorf("the new graph cannot be read: %v", err)
	}
	if !strings.Contains(said.String(), "ckg.db.bad") {
		t.Errorf("nobody was told where the old one went: %q", said.String())
	}
}

// A project nothing has run in yet has no .orchestra directory.
func TestOpenGraph_MakesItsDirectory(t *testing.T) {
	store, err := openGraph(t.TempDir(), &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
}
