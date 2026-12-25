package fs

import (
	"context"
	"os"
	"path/filepath"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/ops"
)

// Hooks wires optional Runner integrations (LSP, CKG, memory) without
// importing the parent tools package.
type Hooks struct {
	OnStageSync          func(relSlash, content string)
	Diagnose             func(ctx context.Context, relSlash, content string) (diags []ToolDiagnostic, pending bool)
	ExtraDiagnostics     func(content string) []ToolDiagnostic
	GoFileRedirect       func(ctx context.Context, relSlash, hash string) string
	DiscoverInstructions func(ctx context.Context, absDir string) string
	SymbolLineRange      func(ctx context.Context, relPath, symbol string) (start, end int, ok bool)
	SymbolFQNAtLine      func(ctx context.Context, relPath string, line int) string
	OnDidClose           func(ctx context.Context, relSlash string)
	// CheckResult looks at the text a file is about to have, before it is
	// written or staged. An error refuses the change.
	CheckResult func(ctx context.Context, relSlash, before, after string) error
	// CheckPlaces returns what looks at where the paths of one application of
	// ops lead, asked under the applier's lock, right before anything is
	// written. staged: the ops are edits that were staged.
	CheckPlaces func(staged bool) func(relSlash string) error
}

// Client executes filesystem tools inside a workspace root.
type Client struct {
	Root        string
	ExcludeDirs []string
	Overlay     *Overlay
	Hooks       Hooks
}

// NewClient returns a filesystem tool client. overlay may be nil (no staging).
func NewClient(root string, exclude []string, overlay *Overlay) *Client {
	return &Client{
		Root:        root,
		ExcludeDirs: exclude,
		Overlay:     overlay,
	}
}

func (c *Client) isDryRun() bool {
	if c == nil || c.Overlay == nil {
		return false
	}
	return c.Overlay.DryRun
}

// fileKnown reports whether relSlash exists as far as this client can see:
// on disk, or staged in the dry-run overlay.
func (c *Client) fileKnown(relSlash string) bool {
	if c.Overlay != nil {
		if c.Overlay.fileExistsOnDisk(relSlash) {
			return true
		}
		_, _, staged := c.Overlay.stagedContent(relSlash)
		return staged
	}
	_, err := os.Stat(filepath.Join(c.Root, filepath.FromSlash(relSlash)))
	return err == nil
}

// versionHash is the hash of the file as the caller sees it: staged, or on
// disk. Empty when there is no such file.
func (c *Client) versionHash(relSlash string) string {
	if c.Overlay != nil {
		return c.Overlay.currentHash(relSlash)
	}
	return diskHash(c.Root, relSlash)
}

// currentText is the file as the caller sees it: staged, or on disk.
func (c *Client) currentText(relSlash string) (string, bool) {
	if c.Overlay != nil {
		return c.Overlay.currentContent(c, relSlash)
	}
	b, err := os.ReadFile(filepath.Join(c.Root, filepath.FromSlash(relSlash)))
	if err != nil {
		return "", false
	}
	return string(b), true
}

// gateSyntax rejects content that does not parse, when the AST gate is on.
//
// Overlay.stageFile has always done this, which covered the dry-run path and
// only that one: an apply went straight to the applier and was never asked.
// The check therefore ran exactly where nothing could be damaged and stayed
// silent where something could — a model rewrote a Go file without its
// package clause and the workspace stopped compiling.
//
// ValidateSyntax is conservative by construction: no grammar for the
// extension, empty content or an unparseable tree all return nil, so only a
// real ERROR/MISSING node refuses the write, and only one that the file did not
// have before: a file somebody else broke can still be edited.
func (c *Client) gateSyntax(relSlash, content string) error {
	if c == nil || c.Overlay == nil || !c.Overlay.ASTGate {
		return nil
	}
	before, _ := c.currentText(relSlash)
	return ckg.ValidateEdit(relSlash, []byte(before), []byte(content))
}

// gateEditResult runs the ops through the applier without writing anything and
// checks the content each file would be left with.
func (c *Client) gateEditResult(opsList []ops.AnyOp) error {
	if c == nil || c.Overlay == nil || !c.Overlay.ASTGate || len(opsList) == 0 {
		return nil
	}
	preview, err := applier.ApplyAnyOps(c.Root, opsList, applier.ApplyOptions{DryRun: true})
	if err != nil {
		// The real apply below will surface this properly; the gate is not
		// the place to report a resolution failure.
		return nil
	}
	for _, d := range preview.Diffs {
		if err := ckg.ValidateEdit(d.Path, []byte(d.Before), []byte(d.After)); err != nil {
			return err
		}
	}
	return nil
}

// checkResult asks the CheckResult hook about a file.
func (c *Client) checkResult(ctx context.Context, relSlash, before, after string) error {
	if c == nil || c.Hooks.CheckResult == nil {
		return nil
	}
	return c.Hooks.CheckResult(ctx, relSlash, before, after)
}

// checkPlaces is the CheckPlaces hook, or a check that lets everything pass.
func (c *Client) checkPlaces(staged bool) func(relSlash string) error {
	if c.Hooks.CheckPlaces == nil {
		return func(string) error { return nil }
	}
	return c.Hooks.CheckPlaces(staged)
}

// applyCheck is checkResult for a write to disk (applier.ApplyOptions.Check).
func (c *Client) applyCheck(ctx context.Context) func(path, before, after string) error {
	return func(path, before, after string) error { return c.checkResult(ctx, path, before, after) }
}

func (c *Client) extraDiagnostics(content string) []ToolDiagnostic {
	if c == nil || c.Hooks.ExtraDiagnostics == nil {
		return nil
	}
	return c.Hooks.ExtraDiagnostics(content)
}
