package fs_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/lsp"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/treeparse"
	"github.com/orchestra/orchestra/internal/treeparse/sitter"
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

// A text that got no place to be parsed was not checked either, and the write
// says so. One whose turn is over while it waits is not written.
func TestSyntaxGate_WithoutAPlaceToParse(t *testing.T) {
	var trees []*sitter.Tree
	ctx := treeparse.WithPlaceWait(context.Background(), 50*time.Millisecond)
	for {
		tree, err := treeparse.Parse(ctx, ckg.SitterLanguageFor(".go"), []byte("package p\n"))
		if err != nil {
			break
		}
		defer tree.Close()
		trees = append(trees, tree)
	}
	if len(trees) == 0 {
		t.Fatal("no place to take")
	}
	for name, dryRun := range map[string]bool{"preview": true, "apply": false} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			r, err := tools.NewRunner(root, tools.RunnerOptions{DryRun: dryRun})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { r.Close() })
			unchecked := func(d []lsp.ToolDiagnostic) bool {
				return len(d) == 1 && d[0].Severity == "warning" && strings.Contains(d[0].Message, "not checked: a.ts: treeparse: no place to parse")
			}
			res, err := r.FSWrite(ctx, tools.FSWriteRequest{Path: "a.ts", Content: "let a = 1\n", MustNotExist: true})
			if err != nil || !unchecked(res.Diagnostics) {
				t.Fatalf("write: %+v, %v", res, err)
			}
			if res, err := r.FSEdit(ctx, tools.FSEditRequest{Path: "a.ts", Search: "1", Replace: "2", FileHash: res.FileHash}); err != nil || !unchecked(res.Diagnostics) {
				t.Fatalf("edit: %+v, %v", res, err)
			}
			start := time.Now()
			over, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if _, err := r.FSWrite(over, tools.FSWriteRequest{Path: "b.ts", Content: "let b = 1\n", MustNotExist: true}); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("a write whose turn is over: %v", err)
			}
			if _, err := r.FSEdit(over, tools.FSEditRequest{Path: "a.ts", Search: "2", Replace: "3"}); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("an edit whose turn is over: %v", err)
			}
			if took := time.Since(start); took > 20*time.Second { // a wait for a place takes 30
				t.Errorf("they waited %v", took)
			}
			if _, err := os.Stat(filepath.Join(root, "b.ts")); err == nil {
				t.Error("it was written")
			}
			staged := r.StagedFileContent(context.Background())
			if _, ok := staged["b.ts"]; ok || dryRun && staged["a.ts"] != "let a = 2\n" {
				t.Errorf("staged: %v", staged)
			}
		})
	}
}
