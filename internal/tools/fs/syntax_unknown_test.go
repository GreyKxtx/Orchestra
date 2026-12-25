package fs_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/lsp"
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
			unchecked := func(d []lsp.ToolDiagnostic) bool {
				return len(d) == 1 && d[0].Severity == "warning" && strings.Contains(d[0].Message, "not checked")
			}
			for path, content := range map[string]string{"deep.ts": deep, "large.go": "package p\n" + strings.Repeat("// a line\n", 110_000)} {
				if res, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: path, Content: content, MustNotExist: true}); err != nil || !unchecked(res.Diagnostics) {
					t.Fatalf("write %s: %+v, %v", path, res, err)
				}
			}
			if res, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: "ok.go", Content: "package p\n", MustNotExist: true}); err != nil || len(res.Diagnostics) != 0 {
				t.Errorf("a text that is checked: %+v, %v", res, err)
			}
			read, err := r.FSRead(ctx, tools.FSReadRequest{Path: "deep.ts"})
			if err != nil {
				t.Fatal(err)
			}
			if res, err := r.FSEdit(ctx, tools.FSEditRequest{Path: "deep.ts", Search: "{a:1}", Replace: "{a:2}", FileHash: read.FileHash}); err != nil || !unchecked(res.Diagnostics) {
				t.Fatalf("edit: %+v, %v", res, err)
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
