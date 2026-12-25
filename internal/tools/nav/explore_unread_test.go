package nav

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/embedindex"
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

// The same of a file on disk: what the graph has of it is said to be old, and
// is not shown over the new text.
func TestAnswers_NameTheFilesOnDiskTheGraphCouldNotRead(t *testing.T) {
	srv := fakeEmbedServer(t, []float32{1, 0, 0})
	defer srv.Close()
	root := t.TempDir()
	path := filepath.Join(root, "x.ts")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store, err := ckg.NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	snap := CKGAccess{Store: store, Provider: ckg.NewProvider(store, root)}
	emb := config.EmbedConfig{APIBase: srv.URL + "/v1", Model: "m"}
	c := NewClient(root, nil, emb, func() (CKGAccess, func()) { return snap, func() {} }, nil)
	explore := func(name string) string {
		t.Helper()
		out, err := c.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: name})
		if err != nil {
			t.Fatal(err)
		}
		return out.Content
	}
	write("export function before() { return 'old' }\n")
	if got := explore("before"); !strings.Contains(got, "return 'old'") || strings.Contains(got, "Note:") {
		t.Fatalf("a file that is read:\n%s", got)
	}
	if _, err := embedindex.Run(ctx, embedindex.Options{ProjectRoot: root, Store: store, Embed: emb}); err != nil {
		t.Fatal(err)
	}
	write("export function after() { return 'new' }\n" + strings.Repeat("a+", treeparse.MaxDepth+1) + "a\n")
	for _, name := range []string{"before", "after"} {
		if got := explore(name); !strings.Contains(got, "- x.ts:") || !strings.Contains(got, "earlier version") || strings.Contains(got, "return '") {
			t.Errorf("explore %s:\n%.2000s", name, got)
		}
	}
	res, err := c.SemanticSearch(ctx, SemanticSearchRequest{Query: "q", Snippet: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) == 0 || !strings.Contains(res.Note, "- x.ts:") || res.Hits[0].Snippet != "" {
		t.Errorf("semantic search: %+v", res)
	}
	// No vector is made of the old name and the new text.
	if done, err := embedindex.Run(ctx, embedindex.Options{ProjectRoot: root, Store: store, Embed: emb, Rebuild: true}); err != nil || done.Indexed != 0 || done.Skipped != 1 {
		t.Errorf("embedded: %+v, %v", done, err)
	}
	write("export function after() { return 'new' }\n")
	if got := explore("after"); !strings.Contains(got, "return 'new'") || strings.Contains(got, "Note:") {
		t.Errorf("read again:\n%s", got)
	}
}

func TestUnreadNote_NamesSome(t *testing.T) {
	files := map[string]error{"": os.ErrPermission}
	for i := range 2 * unreadShown {
		files[fmt.Sprintf("f%02d.ts", i)] = treeparse.ErrTooDeep
	}
	got := unreadNote(unreadOnDisk, files)
	if !strings.Contains(got, "- .: ") || !strings.Contains(got, "… and 11 more") || strings.Count(got, "\n- f") != unreadShown-1 {
		t.Errorf("got:\n%s", got)
	}
}

// The first context after a start is from the graph as it was left; until a
// pass went over the files it says so, since what it could not read is not
// known either.
func TestFetchCKGContext_SaysWhenTheGraphWasNotComparedYet(t *testing.T) {
	root, db := t.TempDir(), filepath.Join(t.TempDir(), "ckg.db")
	if err := os.WriteFile(filepath.Join(root, "x.ts"), []byte("export function before() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, start := range []string{"first", "second"} {
		store, err := ckg.NewStore(db)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		snap := CKGAccess{Store: store, Provider: ckg.NewProvider(store, root)}
		c := NewClient(root, nil, config.EmbedConfig{}, func() (CKGAccess, func()) { return snap, func() {} }, nil)
		if start == "second" {
			if got := c.FetchCKGContext(ctx, "before"); !strings.Contains(got, "x.ts") || !strings.Contains(got, "not compared") {
				t.Errorf("before a pass:\n%s", got)
			}
		}
		if _, err := c.ExploreCodebase(ctx, ExploreCodebaseRequest{SymbolName: "before"}); err != nil {
			t.Fatal(err)
		}
		if got := c.FetchCKGContext(ctx, "before"); got == "" || strings.Contains(got, "Note:") {
			t.Errorf("%s start, after a pass:\n%s", start, got)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
