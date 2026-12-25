package nav

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/treeparse"
)

// An answer from before an edit says that it is.
func TestExploreCodebase_NamesTheEditedFilesItCouldNotRead(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "x.ts"), []byte("export function before() { return 'old' }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := ckg.NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	snap := CKGAccess{Store: store, Provider: ckg.NewProvider(store, root)}
	staged := "export function after() {}\n"
	c := NewClient(root, nil, config.EmbedConfig{}, func() (CKGAccess, func()) { return snap, func() {} }, nil).
		WithStaged(func(context.Context) ([]ckg.StagedFile, func(string) ([]byte, bool)) {
			return []ckg.StagedFile{{Path: "x.ts", Content: []byte(staged)}},
				func(rel string) ([]byte, bool) { return []byte(staged), rel == "x.ts" }
		})
	explore := func(name string) string {
		t.Helper()
		out, err := c.ExploreCodebase(context.Background(), ExploreCodebaseRequest{SymbolName: name})
		if err != nil {
			return err.Error()
		}
		return out.Content
	}
	if got := explore("after"); strings.Contains(got, "could not be parsed") || !strings.Contains(got, "after") {
		t.Errorf("a file that is read:\n%s", got)
	}
	staged = strings.Repeat("a+", treeparse.MaxDepth+1) + "a\n"
	if got := explore("before"); !strings.Contains(got, "could not be parsed") || !strings.Contains(got, "- x.ts:") || !strings.Contains(got, "return 'old'") {
		t.Errorf("a symbol from before the edit:\n%.2000s", got)
	}
	if got := explore("after"); !strings.Contains(got, "- x.ts:") {
		t.Errorf("a symbol that is not found:\n%.2000s", got)
	}
}
