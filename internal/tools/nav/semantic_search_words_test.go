package nav

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
)

// A chat whose words may not go to the embedding service is answered from the
// names in the graph, and told why.
func TestSemanticSearch_ByWords(t *testing.T) {
	root := t.TempDir()
	store, err := ckg.NewStore(filepath.Join(root, "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	c := NewClient(root, nil, func() (config.EmbedConfig, string) { return config.EmbedConfig{}, "not here" },
		func() (CKGAccess, func()) { return CKGAccess{Store: store}, func() {} }, nil)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(root, "bank.go"), []byte("package bank\n\nfunc OpenAccount() {}\nfunc CloseAccount() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.RebuildCKG(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := c.SemanticSearch(ctx, SemanticSearchRequest{Query: "how to close an account", Snippet: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Degraded, "not here") || got.Model != "" || len(got.Hits) != 2 {
		t.Fatalf("got %+v", got)
	}
	if h := got.Hits[0]; !strings.HasSuffix(h.FQN, "CloseAccount") || h.Path != "bank.go" || h.LineStart != 4 || h.Score != 1 || got.Hits[1].Score != 0.5 || !strings.Contains(h.Snippet, "func CloseAccount") {
		t.Fatalf("got %+v", got.Hits)
	}
	if got, err = c.SemanticSearch(ctx, SemanticSearchRequest{Query: "giraffe"}); err != nil || len(got.Hits) != 0 || got.Degraded == "" || !strings.Contains(got.NextStep, "grep") {
		t.Fatalf("nothing to find: %+v, %v", got, err)
	}
	if got, err = c.SemanticSearch(ctx, SemanticSearchRequest{Query: "account", TopK: 1}); err != nil || len(got.Hits) != 1 {
		t.Fatalf("one hit: %+v, %v", got, err)
	}
}
