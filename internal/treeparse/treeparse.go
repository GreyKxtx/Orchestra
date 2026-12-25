// Package treeparse is the one place source text meets tree-sitter.
//
// The library's cost for a file has no bound of its own, and what goes wrong
// inside it takes the process along: C has no recover. Four things bound it:
//
//   - look (look.go) refuses text nested deeper than MaxNesting before the
//     parser sees it, and the few other chains whose cost the parser cannot be
//     stopped in;
//   - the parse runs on a thread whose stack is sized for the text (stack.go):
//     the parser recurses once per ambiguous entry of its own stack, which has
//     no more entries than the text has bytes, whatever the text looks like;
//   - the parse ends with its context and after a fixed time;
//   - a tree deeper than MaxDepth is not handed out, so a caller may walk any
//     tree it gets by recursion.
package treeparse

import (
	"context"
	"errors"
	"fmt"
	"time"

	sitter "github.com/smacker/go-tree-sitter"
)

var (
	// ErrTooDeep is the refusal of text, or of a tree, nested too deep.
	ErrTooDeep = errors.New("treeparse: nested too deep to parse")
	// ErrTooSlow is a parse that did not end within the time a file gets.
	ErrTooSlow = errors.New("treeparse: took too long to parse")
)

const (
	// MaxNesting is how deep brackets may nest in a text.
	MaxNesting = 500
	// MaxDepth is how deep a tree may be. A sum of a thousand terms is a
	// thousand levels, so this is far above MaxNesting.
	MaxDepth = 10_000

	// timeLimit is what one text gets. The parser looks at the clock between
	// its steps; half a megabyte of ordinary code takes a second or two.
	timeLimit = 10 * time.Second
)

// Refused reports an error that says nothing about the text but that it was
// not parsed: whether it is correct, and what is in it, stays unknown. The
// same text is refused again, so there is no use in trying it twice.
func Refused(err error) bool {
	return errors.Is(err, ErrTooDeep) || errors.Is(err, ErrTooSlow)
}

// Parse parses src. The error is ctx's own when that ended the parse,
// ErrTooDeep or ErrTooSlow when src was refused. The caller closes the tree.
func Parse(ctx context.Context, lang *sitter.Language, src []byte) (*sitter.Tree, error) {
	return parse(ctx, lang, src, timeLimit)
}

func parse(ctx context.Context, lang *sitter.Language, src []byte, limit time.Duration) (*sitter.Tree, error) {
	if lang == nil {
		return nil, sitter.ErrNoLanguage
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := look(lang, src); err != nil {
		return nil, err
	}
	var tree *sitter.Tree
	var err error
	if serr := onStack(stackFor(len(src)), func() { tree, err = run(ctx, lang, src, limit) }); serr != nil {
		return nil, serr
	}
	if err != nil {
		return nil, err
	}
	if deeperThan(tree.RootNode(), MaxDepth) {
		tree.Close()
		return nil, fmt.Errorf("%w: the tree has more than %d levels", ErrTooDeep, MaxDepth)
	}
	return tree, nil
}

// run is one parse by a parser of its own. An interrupted parser holds
// everything it had read and would go on from there with the next text, so
// none is used twice; it is closed here and not by its finalizer, because
// letting go of what it holds recurses as deep as the parse did.
func run(ctx context.Context, lang *sitter.Language, src []byte, limit time.Duration) (*sitter.Tree, error) {
	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(lang)
	p.SetOperationLimit(int(limit.Microseconds()))
	tree, err := p.ParseCtx(ctx, nil, src)
	if cerr := ctx.Err(); cerr != nil {
		if tree != nil {
			tree.Close()
		}
		return nil, cerr
	}
	if errors.Is(err, sitter.ErrOperationLimit) {
		return nil, fmt.Errorf("%w: more than %v", ErrTooSlow, limit)
	}
	return tree, err
}

// deeperThan reports a tree of more than limit levels. It does not recurse,
// and it leaves out what is too short to reach that far: no grammar makes
// eight levels of one byte.
func deeperThan(root *sitter.Node, limit int) bool {
	c := sitter.NewTreeCursor(root)
	defer c.Close()
	for depth := 1; ; {
		n := c.CurrentNode()
		if depth > limit {
			return true
		}
		if depth+8*int(n.EndByte()-n.StartByte())+64 > limit && c.GoToFirstChild() {
			depth++
			continue
		}
		for !c.GoToNextSibling() {
			if !c.GoToParent() {
				return false
			}
			depth--
		}
	}
}
