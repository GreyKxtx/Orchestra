package rules

import (
	"context"
	"go/ast"
	"time"

	sitter "github.com/smacker/go-tree-sitter"
)

// stopped is what a check is unwound with when its time is up or the run is
// cancelled. Only the run catches it.
type stopped struct{}

// Checkpoint is for the loops of a check that can be long and go through
// neither Walk nor Inspect. When the run is cancelled, or the check has had
// its time with this file, it does not return: the check is left, and the run
// says the file was not looked at. It leaves by a panic: a check that recovers
// from its own swallows this one too, and cannot be stopped.
func (f *File) Checkpoint() { checkpoint(f.ctx, f.until) }

func checkpoint(ctx context.Context, until time.Time) {
	if ctx != nil && ctx.Err() != nil || !until.IsZero() && time.Now().After(until) {
		panic(stopped{})
	}
}

// Walk visits node and everything below it, a parent before its children and
// those in their order; visit returns false to pass over what is below. It
// needs no recursion, so no source is nested too deep for it, and it is a
// Checkpoint at every node.
func (f *File) Walk(node *sitter.Node, visit func(*sitter.Node) bool) {
	if node == nil {
		return
	}
	c := sitter.NewTreeCursor(node)
	defer c.Close()
	for {
		f.Checkpoint()
		if visit(c.CurrentNode()) && c.GoToFirstChild() {
			continue
		}
		for !c.GoToNextSibling() {
			if !c.GoToParent() {
				return
			}
		}
	}
}

// Inspect is Walk for the tree of a Go file: ast.Inspect that is a Checkpoint
// at every node. As there, visit is called with nil after a node's children.
func (f *File) Inspect(node ast.Node, visit func(ast.Node) bool) {
	if node == nil {
		return
	}
	ast.Inspect(node, func(n ast.Node) bool {
		f.Checkpoint()
		return visit(n)
	})
}
