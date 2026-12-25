package nav

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
)

// A writer that comes while the query is being embedded waits for the search,
// and the search must not then wait for the writer: explore takes the graph's
// lock itself.
func TestSemanticSearch_ExploresAfterItGaveTheGraphBack(t *testing.T) {
	root := t.TempDir()
	store, err := ckg.NewStore(filepath.Join(root, "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.RWMutex
	wrote := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		go func() {
			mu.Lock()
			defer mu.Unlock()
			close(wrote)
		}()
		for mu.TryRLock() { // until the writer waits
			mu.RUnlock()
			time.Sleep(time.Millisecond)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": []float32{1, 0}}}})
	}))
	t.Cleanup(srv.Close)
	c := NewClient(root, nil, embedAt(config.EmbedConfig{APIBase: srv.URL + "/v1", Model: "m"}), func() (CKGAccess, func()) {
		mu.RLock()
		return CKGAccess{Store: store, Provider: ckg.NewProvider(store, root)}, mu.RUnlock
	}, nil)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(root, "bank.go"), []byte("package bank\n\nfunc OpenAccount() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.RebuildCKG(ctx); err != nil {
		t.Fatal(err)
	}
	nodes, err := store.SearchWords(ctx, "account", 1)
	if err != nil || len(nodes) != 1 {
		t.Fatalf("%v, %v", nodes, err)
	}
	if err := store.SaveEmbeddings(ctx, "m", []ckg.EmbeddingItem{{NodeID: nodes[0].Node.ID, Vector: []float32{1, 0}, ContentHash: "h"}}); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		got, err := c.SemanticSearch(ctx, SemanticSearchRequest{Query: "money"})
		if err != nil || len(got.Hits) != 1 || len(got.ExploreSummaries) != 1 {
			t.Errorf("got %+v, %v", got, err)
		}
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the search and the writer wait for each other")
	}
	<-wrote
	_ = store.Close()
}

// No symbol yet is not the same as no symbol with these words.
func TestSemanticSearch_ByWordsBeforeTheGraphIsBuilt(t *testing.T) {
	root := t.TempDir()
	store, err := ckg.NewStore(filepath.Join(root, "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	c := NewClient(root, nil, func() (config.EmbedConfig, string) { return config.EmbedConfig{}, "held" },
		func() (CKGAccess, func()) { return CKGAccess{Store: store}, func() {} }, nil)
	got, err := c.SemanticSearch(context.Background(), SemanticSearchRequest{Query: "account"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.NextStep, "not built yet") || !strings.Contains(got.NextStep, "grep") {
		t.Fatalf("got %+v", got)
	}
}
