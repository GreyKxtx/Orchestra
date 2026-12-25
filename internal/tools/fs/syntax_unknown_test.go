package fs_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// Whether a text the parser is not given (internal/treeparse) is correct is
// not known, and the syntax gate stops only what is known to be wrong. That is
// so for a preview, for a write that lands and for an edit.
func TestSyntaxGate_LetsThroughWhatIsNotParsed(t *testing.T) {
	deep := strings.Repeat("{a:", 5_000) + "1" + strings.Repeat("}", 5_000) + "\n"
	for name, dryRun := range map[string]bool{"preview": true, "apply": false} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			r, err := tools.NewRunner(root, tools.RunnerOptions{DryRun: dryRun})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { r.Close() })
			ctx := context.Background()
			if _, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: "deep.ts", Content: deep, MustNotExist: true}); err != nil {
				t.Fatalf("write: %v", err)
			}
			read, err := r.FSRead(ctx, tools.FSReadRequest{Path: "deep.ts"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.FSEdit(ctx, tools.FSEditRequest{Path: "deep.ts", Search: "{a:1}", Replace: "{a:2}", FileHash: read.FileHash}); err != nil {
				t.Fatalf("edit: %v", err)
			}
			if _, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: "broken.ts", Content: "function f( {\n", MustNotExist: true}); err == nil {
				t.Error("a text that is known to be wrong passed")
			}
			if !dryRun {
				if b, err := os.ReadFile(filepath.Join(root, "deep.ts")); err != nil || !strings.Contains(string(b), "{a:2}") {
					t.Errorf("the edit did not land: %v", err)
				}
			}
		})
	}
}
