package treeparse

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"time"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

const (
	// ReadLimit is what the reading of one tree gets, beside the time of its
	// parse. The tree keeps its place while it is read.
	ReadLimit = 10 * time.Second
	// maxKept is how much, in bytes, may be kept of one file. Names are put
	// together from the names around them, so it may be far more than the text.
	maxKept = 32 << 20
	// clockEvery is after how many steps the clock and the context are looked at.
	clockEvery = 256
)

// Reader goes over a tree within bounds: its context, a time, and what is kept.
// Past one of them it stops for good, and Err says why; what was read until
// then is a part and no answer.
type Reader struct {
	ctx   context.Context
	until time.Time
	limit time.Duration
	steps int
	kept  *int
	err   error
}

// Read is a Reader whose time, limit, starts now. What is kept counts together
// with that of the others under a ctx of OneFile.
func Read(ctx context.Context, limit time.Duration) *Reader {
	return &Reader{ctx: ctx, until: time.Now().Add(limit), limit: limit, kept: keptOf(ctx)}
}

type keptKey struct{}

// OneFile has all that is kept under the returned context count as of one
// file: a page has several trees, and relations beside them. It is for one
// goroutine.
func OneFile(ctx context.Context) context.Context {
	return context.WithValue(ctx, keptKey{}, new(int))
}

func keptOf(ctx context.Context) *int {
	if kept, _ := ctx.Value(keptKey{}).(*int); kept != nil {
		return kept
	}
	return new(int)
}

// Keep counts n bytes kept under a ctx of OneFile; an error says that it is
// too much.
func Keep(ctx context.Context, n int) error { return keep(keptOf(ctx), n) }

func keep(kept *int, n int) error {
	if *kept += n; *kept > maxKept {
		return readError{fmt.Errorf("%w: more than %d MB of names and relations", ErrTooComplex, maxKept>>20)}
	}
	return nil
}

// readError is a refusal that came with the reading of a tree: the text could
// be parsed.
type readError struct{ error }

func (e readError) Unwrap() error { return e.error }

// InReading reports a refusal that is not of the parse but of the reading.
func InReading(err error) bool {
	var r readError
	return errors.As(err, &r)
}

// Err is why the reading ended early, nil when it did not.
func (r *Reader) Err() error {
	if r.err == nil {
		r.err = r.ctx.Err()
	}
	return r.err
}

// Steps is how many steps the reading took.
func (r *Reader) Steps() int { return r.steps }

// Step counts n steps of the reading; false says that it is over.
func (r *Reader) Step(n int) bool {
	if r.err != nil {
		return false
	}
	before := r.steps
	r.steps += n
	if before/clockEvery == r.steps/clockEvery {
		return true
	}
	if r.Err() == nil && time.Now().After(r.until) {
		r.err = readError{fmt.Errorf("%w: reading the tree took more than %v", ErrTooSlow, r.limit)}
	}
	return r.err == nil
}

// Keep counts n bytes kept of the tree; false says that the reading is over.
func (r *Reader) Keep(n int) bool {
	if err := keep(r.kept, n); err != nil && r.err == nil {
		r.err = err
	}
	return r.err == nil
}

// Walk goes over the named nodes under root, root among them, in the order of
// the text. enter gets a node and the one it is in, nil for root, and says
// whether to go on into it; leave, when there is one, gets the node after all
// in it.
func (r *Reader) Walk(root *sitter.Node, enter func(n, parent *sitter.Node) bool, leave func(n *sitter.Node)) {
	r.walk(root, true, enter, leave)
}

// WalkAll is Walk over the tokens without a name too.
func (r *Reader) WalkAll(root *sitter.Node, enter func(n, parent *sitter.Node) bool) {
	r.walk(root, false, enter, nil)
}

// walk goes by a cursor: a child by its number is looked for from the first.
func (r *Reader) walk(root *sitter.Node, named bool, enter func(n, parent *sitter.Node) bool, leave func(n *sitter.Node)) {
	c := sitter.NewTreeCursor(root)
	defer c.Close()
	var in []*sitter.Node
	var parent *sitter.Node
	for r.Step(1) {
		n := c.CurrentNode()
		if !named || n.IsNamed() || parent == nil {
			if enter(n, parent) && c.GoToFirstChild() {
				in = append(in, n)
				parent = n
				continue
			}
			if leave != nil {
				leave(n)
			}
		}
		for parent != nil && !c.GoToNextSibling() {
			c.GoToParent()
			if leave != nil {
				leave(parent)
			}
			in = in[:len(in)-1]
			parent = nil
			if len(in) > 0 {
				parent = in[len(in)-1]
			}
		}
		if parent == nil {
			return
		}
	}
}

// Children are the nodes right under n, with the field each is in, "" for none.
func (r *Reader) Children(n *sitter.Node) iter.Seq2[string, *sitter.Node] {
	return func(yield func(string, *sitter.Node) bool) {
		c := sitter.NewTreeCursor(n)
		defer c.Close()
		for ok := c.GoToFirstChild(); ok && r.Step(1); ok = c.GoToNextSibling() {
			if !yield(c.CurrentFieldName(), c.CurrentNode()) {
				return
			}
		}
	}
}
