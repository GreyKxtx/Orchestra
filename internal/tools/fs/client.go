package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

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
	// GateChange judges a file about to be written. o is the overlay it goes to,
	// nil for the disk; was is its old path when it moves, else "". The note is
	// for the model: what could not be judged. See OperationOf for ctx.
	GateChange func(ctx context.Context, o *Overlay, was, relSlash, content string) (note string, err error)
	// GatesChange tells by the names alone whether GateChange has something to
	// judge there, for a caller that would have to find out the content first.
	// Two empty names ask whether it ever has.
	GatesChange func(was, relSlash string) bool
	// OriginsOf is what the imports of files that are about to move lead to
	// now, one for each. o is the overlay the move is made in, nil for the disk.
	OriginsOf func(ctx context.Context, o *Overlay, files []string) []Origin
	// GateRemoval says of files that were deleted what it means for others.
	GateRemoval func(files []string) (note string)
	// CheckResult looks at the text a file is about to have, before it is
	// written or staged. An error refuses the change.
	CheckResult func(ctx context.Context, relSlash, before, after string) error
	// CheckPlaces returns what looks at where the paths of one application of
	// ops lead, asked under the applier's lock, right before anything is
	// written. staged: the ops are edits that were staged.
	CheckPlaces func(staged bool) func(relSlash string) error
}

// Operation is the whole of what one call of a tool changes, as far as that is
// known before its first file is judged.
type Operation struct {
	Present, Gone []string
	// Texts are what files are about to hold that are staged all at once.
	Texts map[string]string
	// Unanswered is for the gate: why it could judge nothing in this call, so
	// that it need not wait again for every file.
	Unanswered string
	// Origin is what the file being judged had before it was moved.
	Origin Origin
	// Spent is the time the gate took in this call, and Late are the files it
	// left out because that was too much.
	Spent time.Duration
	Late  []string
}

type operationKey struct{}

// OperationOf is the call that GateChange is asked in; never nil.
func OperationOf(ctx context.Context) *Operation {
	if op, ok := ctx.Value(operationKey{}).(*Operation); ok {
		return op
	}
	return &Operation{}
}

// call is what a client made for one call of a tool (at) carries: stageChange
// has no context of its own.
type call struct {
	ctx   context.Context
	op    *Operation
	notes []string
	// moving is what the files of a move had before it, by their new names.
	moving map[string]Origin
}

// Client executes filesystem tools inside a workspace root.
type Client struct {
	Root        string
	ExcludeDirs []string
	Overlay     *Overlay
	Hooks       Hooks

	call *call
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
func (c *Client) gateEditResult(relSlash string, opsList []ops.AnyOp) error {
	if c == nil || len(opsList) == 0 {
		return nil
	}
	syntax := c.Overlay != nil && c.Overlay.ASTGate
	if !syntax && !c.gatesChange("", relSlash) {
		return nil
	}
	preview, err := applier.ApplyAnyOps(c.Root, opsList, applier.ApplyOptions{DryRun: true})
	if err != nil {
		// The real apply below will surface this properly; the gate is not
		// the place to report a resolution failure.
		return nil
	}
	for _, d := range preview.Diffs {
		if syntax {
			if err := ckg.ValidateEdit(d.Path, []byte(d.Before), []byte(d.After)); err != nil {
				return err
			}
		}
		if err := c.gateChange(nil, "", d.Path, d.After); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) gatesChange(was, relSlash string) bool {
	return c != nil && c.Hooks.GateChange != nil && (c.Hooks.GatesChange == nil || c.Hooks.GatesChange(was, relSlash))
}

// gateChange asks whether the file may be written and keeps the note.
func (c *Client) gateChange(o *Overlay, was, relSlash, content string) error {
	if !c.gatesChange(was, relSlash) {
		return nil
	}
	ctx := context.Background()
	if c.call != nil {
		ctx = c.call.ctx
		c.call.op.Origin = c.originOf(relSlash)
	}
	note, err := c.Hooks.GateChange(ctx, o, was, relSlash, content)
	if err == nil {
		c.note(note)
	}
	return err
}

func (c *Client) note(note string) {
	if note != "" && c.call != nil && !slices.Contains(c.call.notes, note) {
		c.call.notes = append(c.call.notes, note)
	}
}

// gateRemoval notes what files that were deleted settled for others.
func (c *Client) gateRemoval(files []string) {
	if len(files) > 0 && c.Hooks.GateRemoval != nil && c.gatesChange("", "") {
		c.note(c.Hooks.GateRemoval(files))
	}
}

// moveDone keeps where the files of this call's move came from, once they have
// moved.
func (c *Client) moveDone(onDisk bool) {
	if c.call != nil {
		c.Overlay.moved(c.call.moving, onDisk)
		c.call.moving = nil
	}
}

// gateMove judges every file of a tree that is about to move, before the first
// one does.
func (c *Client) gateMove(o *Overlay, files []string, relSrc, relDst string) error {
	if !c.gatesChange("", "") {
		return nil
	}
	if c.call != nil {
		var had []Origin
		if c.Hooks.OriginsOf != nil {
			had = c.Hooks.OriginsOf(c.call.ctx, o, files)
		}
		moving := make(map[string]Origin, len(files))
		for i, rel := range files {
			to, was := movedTo(rel, relSrc, relDst), c.Overlay.origin(rel)
			if i < len(had) {
				was = was.and(had[i])
			}
			moving[to] = was
			c.call.op.Present = append(c.call.op.Present, to)
		}
		c.call.op.Gone, c.call.moving = files, moving
	}
	for _, rel := range files {
		to := movedTo(rel, relSrc, relDst)
		if !c.gatesChange(rel, to) {
			continue
		}
		// Of what cannot be read the place is judged.
		content, ok := c.currentText(rel)
		if err := c.gateChange(o, rel, to, content); err != nil {
			return err
		}
		if !ok && c.call != nil {
			c.call.notes = append(c.call.notes, "boundaries not checked in "+to+": it cannot be read")
		}
	}
	return nil
}

// AlsoWrites tells the gate of another file this call is going to write.
func (c *Client) AlsoWrites(relSlash string) {
	if c != nil && c.call != nil {
		c.call.op.Present = append(c.call.op.Present, relSlash)
	}
}

// Boundaries is what could not be judged of this call's changes, in a line.
func (c *Client) Boundaries() string {
	if c == nil || c.call == nil {
		return ""
	}
	const most = 5
	notes := slices.Clone(c.call.notes)
	if n := len(notes) - most; n > 0 {
		notes = append(notes[:most], fmt.Sprintf("and %d more files", n))
	}
	if late := c.call.op.Late; len(late) > 0 {
		notes = append(notes, fmt.Sprintf("boundaries not checked in %d files, %s the first: the others of this call took all the time there is for one", len(late), late[0]))
	}
	return strings.Join(notes, "; ")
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
