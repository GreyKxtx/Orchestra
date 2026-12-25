package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol"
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
// It is conservative by construction: no grammar for the extension, empty
// content or a text the parser is not given all pass, so only a real
// ERROR/MISSING node refuses the write.
func (c *Client) gateSyntax(relSlash, content string) error {
	if c == nil || c.Overlay == nil || !c.Overlay.ASTGate {
		return nil
	}
	return syntaxFault(relSlash, content)
}

// syntaxFault is the syntax error of a content, nil when it has none or when
// that is not known: a text that could not be parsed is no reason to refuse it.
func syntaxFault(relSlash, content string) error {
	err := ckg.ValidateSyntax(relSlash, []byte(content))
	if _, found := protocol.AsError(err); found {
		return err
	}
	return nil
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
		if err := syntaxFault(d.Path, d.After); err != nil {
			return err
		}
	}
	return nil
}

// extraDiagnostics is what is said of a written content beside the language
// server's word.
func (c *Client) extraDiagnostics(relSlash, content string) []ToolDiagnostic {
	if c == nil {
		return nil
	}
	var out []ToolDiagnostic
	if c.Overlay != nil && c.Overlay.ASTGate {
		if err := ckg.SyntaxUnchecked(relSlash, []byte(content)); err != nil {
			out = append(out, ToolDiagnostic{StartLine: 1, StartCol: 1, EndLine: 1, EndCol: 1, Severity: "warning", Source: "orchestra",
				Message: fmt.Sprintf("the syntax of this file was not checked: %v", err)})
		}
	}
	if c.Hooks.ExtraDiagnostics != nil {
		out = append(out, c.Hooks.ExtraDiagnostics(content)...)
	}
	return out
}
