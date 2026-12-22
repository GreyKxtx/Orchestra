package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/orchestra/orchestra/internal/ckg"
)

// openGraph opens the code graph of the project at root as the core does: one
// that cannot be used is set aside and made anew, one of a newer version is
// left alone and another used, and errOut says so.
func openGraph(root string, errOut io.Writer) (*ckg.Store, error) {
	dir := filepath.Join(root, ".orchestra")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create %s: %w", dir, err)
	}
	store, note, err := ckg.OpenOrRebuild(filepath.Join(dir, "ckg.db"))
	if err != nil {
		return nil, fmt.Errorf("open the code graph: %w", err)
	}
	if note != "" {
		_, _ = fmt.Fprintln(errOut, note)
	}
	return store, nil
}
