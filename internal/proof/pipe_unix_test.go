//go:build unix

package proof

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// Opening a pipe nobody writes to waits for ever.
func TestTree_PipeIsNoFile(t *testing.T) {
	p := newProject(t, sources())
	if err := os.Mkdir(filepath.Join(p.root, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(p.root, "dist", "pipe"), 0o600); err != nil {
		t.Skip("no pipes here:", err)
	}
	p.tree.SetTracked([]string{"dist/pipe"})
	open := p.tree.open
	p.tree.open = func(path string) (*os.File, error) {
		if strings.HasSuffix(path, "pipe") {
			t.Error("the pipe is opened")
			return nil, os.ErrPermission
		}
		return open(path)
	}
	ctx := context.Background()
	if files, err := p.tree.Files(ctx); err != nil || slices.Contains(files, "dist/pipe") {
		t.Errorf("a pipe is a file of the project: %v, %v", files, err)
	}
	if _, err := p.tree.Hash(ctx, "dist/pipe"); err == nil {
		t.Error("a pipe has a hash")
	}
	if _, err := p.tree.Read(ctx, "dist/pipe"); err == nil {
		t.Error("a pipe was read")
	}
}
