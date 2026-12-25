package nav

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
)

// The runner reads both under one lock, and a second read of it waits for ever
// once a writer waits for the first.
func TestEmbedConfigIsNotAskedForUnderTheSnapshot(t *testing.T) {
	root := t.TempDir()
	store, err := ckg.NewStore(filepath.Join(root, "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	locked := false
	c := NewClient(root, nil, func() (config.EmbedConfig, string) {
		if locked {
			t.Error("asked for under the snapshot")
		}
		return config.EmbedConfig{}, "held"
	}, func() (CKGAccess, func()) {
		locked = true
		return CKGAccess{Store: store}, func() { locked = false }
	}, nil)
	ctx := context.Background()
	if _, err := c.CKGIndexStatus(ctx); err != nil {
		t.Error(err)
	}
	if _, err := c.RunCKGEmbed(ctx, false, 0); err == nil {
		t.Error("embedded without a model")
	}
	if _, err := c.SemanticSearch(ctx, SemanticSearchRequest{Query: "word"}); err != nil {
		t.Error(err)
	}
}
