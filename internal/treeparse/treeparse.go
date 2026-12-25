// Package treeparse is the one place source text meets tree-sitter.
//
// A text gets a tree or a refusal, and either within bounds:
//
//   - a text longer than MaxSize is not read;
//   - the parser gives up a text whose readings, or whose grammar's own
//     scanner, need more than their share (the core in ./sitter counts it);
//   - the parse ends with its context and after a fixed time;
//   - no more than maxParallel trees are made or held at once, and one of a
//     large text; who waits for a place does so for placeWait at most;
//   - a tree is read out by a Reader, which has bounds of its own (reader.go);
//   - a tree deeper than MaxDepth is not handed out, so a caller may walk any
//     tree it gets by recursion.
package treeparse

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/smacker/go-tree-sitter/kotlin"
	"github.com/smacker/go-tree-sitter/ruby"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

var (
	// ErrTooLarge is the refusal of a text of more than MaxSize bytes.
	ErrTooLarge = errors.New("treeparse: too large to parse")
	// ErrTooDeep is the refusal of a tree of more than MaxDepth levels.
	ErrTooDeep = errors.New("treeparse: nested too deep to parse")
	// ErrTooComplex is a parse the parser gave up: the text can be read in too
	// many ways, takes too much work, or has more strings open than its grammar
	// keeps.
	ErrTooComplex = errors.New("treeparse: too complex to parse")
	// ErrTooSlow is a parse that did not end within the time a file gets.
	ErrTooSlow = errors.New("treeparse: took too long to parse")
	// ErrNoPlace is a text that was not tried: no other tree was closed in the
	// time a parse waits for its place.
	ErrNoPlace = errors.New("treeparse: no place to parse; other trees are read slowly or were not closed")
)

const (
	// MaxSize is how long a text may be, in bytes. A tree takes up to a
	// thousand times its text while it is made.
	MaxSize = 1 << 20
	// largeText is the size over which a text is parsed only when no other
	// such text is, nor its tree held.
	largeText = 256 << 10
	// MaxDepth is how deep a tree may be. A sum of a thousand terms is a
	// thousand levels.
	MaxDepth = 5_000

	// timeLimit is what one text gets. The parser looks at the clock between
	// its steps; half a megabyte of ordinary code takes a second or two.
	timeLimit = 10 * time.Second
	// placeWait is how long a text waits for its place: longer than the parse
	// and the reading of the one before it take together.
	placeWait = 30 * time.Second
)

// maxWork is what a text of n bytes may take of the parser, in its own count.
// Ordinary files take up to a hundred for a byte; a broken one more, since what
// was skipped is gone over again. The most is some five seconds.
func maxWork(n int) uint64 { return min(50_000_000+400*uint64(n), 200_000_000) }

// Refused reports an error that says nothing about the text but that it was
// not parsed: whether it is correct, and what is in it, stays unknown.
func Refused(err error) bool {
	return Settled(err) || errors.Is(err, ErrTooSlow) || errors.Is(err, ErrNoPlace)
}

// Settled reports a refusal that depends on the text alone, so there is no use
// in trying the same one twice. One for time is not: the computer may have
// been busy. Nor is one for want of a place.
func Settled(err error) bool {
	return errors.Is(err, ErrTooLarge) || errors.Is(err, ErrTooDeep) || errors.Is(err, ErrTooComplex)
}

// maxParallel is how many trees there are at once, for the memory each takes.
var maxParallel = min(max(runtime.GOMAXPROCS(0), 2), 4)

var (
	parsing      = make(chan struct{}, maxParallel)
	parsingLarge = make(chan struct{}, 1)
)

type waitKey struct{}

// WithPlaceWait has the parses under ctx wait for a place for no longer than d.
func WithPlaceWait(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, waitKey{}, d)
}

// place waits for a place for a text of size bytes; release gives it back,
// once. A large text takes the large ones' place first, so that several of
// them do not keep the others waiting.
func place(ctx context.Context, size int) (release func(), err error) {
	places := []chan struct{}{parsing}
	if size > largeText {
		places = []chan struct{}{parsingLarge, parsing}
	}
	wait := placeWait
	if d, ok := ctx.Value(waitKey{}).(time.Duration); ok {
		wait = d
	}
	over := time.NewTimer(wait)
	defer over.Stop()
	taken := 0
	release = sync.OnceFunc(func() {
		for _, p := range places[:taken] {
			<-p
		}
	})
	for _, p := range places {
		select {
		case p <- struct{}{}:
			taken++
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		case <-over.C:
			release()
			return nil, fmt.Errorf("%w (waited %v)", ErrNoPlace, wait)
		}
	}
	return release, nil
}

// scannerChecks are the grammars whose own scanner has a bound on what it
// keeps, by their tables.
var scannerChecks = map[sitter.Language]sitter.ScannerCheck{
	*sitter.Grammar(kotlin.GetLanguage()): sitter.ScannerCheckRoom,
	*sitter.Grammar(ruby.GetLanguage()):   sitter.ScannerCheckRuby,
}

// Parse parses src. The error is ctx's own when that ended the parse, and one
// that Refused knows when src was refused. The caller closes the tree, and does
// so before it parses another text: the tree keeps its place until then.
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
	if len(src) > MaxSize {
		return nil, fmt.Errorf("%w: %d bytes, and %d are read", ErrTooLarge, len(src), MaxSize)
	}
	// The wait for a place is not the text's time.
	release, err := place(ctx, len(src))
	if err != nil {
		return nil, err
	}
	tree, err := run(ctx, lang, src, limit)
	if err != nil {
		release()
		return nil, err
	}
	tree.OnClose(release)
	deep := deeperThan(ctx, tree.RootNode(), MaxDepth)
	if err := ctx.Err(); err != nil {
		tree.Close()
		return nil, err
	}
	if deep {
		tree.Close()
		return nil, fmt.Errorf("%w: the tree has more than %d levels", ErrTooDeep, MaxDepth)
	}
	return tree, nil
}

// run is one parse by a parser of its own. An interrupted parser holds
// everything it had read and would go on from there with the next text, so
// none is used twice.
func run(ctx context.Context, lang *sitter.Language, src []byte, limit time.Duration) (*sitter.Tree, error) {
	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(lang)
	p.SetScannerCheck(scannerChecks[*lang])
	p.SetMaxWork(maxWork(len(src)))
	p.SetOperationLimit(int(limit.Microseconds()))
	tree, err := p.ParseCtx(ctx, nil, src)
	if cerr := ctx.Err(); cerr != nil {
		if tree != nil {
			tree.Close()
		}
		return nil, cerr
	}
	switch {
	case errors.Is(err, sitter.ErrTooComplex):
		return nil, ErrTooComplex
	case errors.Is(err, sitter.ErrOperationLimit):
		return nil, fmt.Errorf("%w: more than %v", ErrTooSlow, limit)
	}
	return tree, err
}

// deeperThan reports a tree of more than limit levels. It does not recurse,
// and it leaves out what is too short to reach that far: no grammar makes
// eight levels of one byte. When ctx ends its answer means nothing.
func deeperThan(ctx context.Context, root *sitter.Node, limit int) bool {
	c := sitter.NewTreeCursor(root)
	defer c.Close()
	for depth, seen := 1, 1; ; seen++ {
		if seen%clockEvery == 0 && ctx.Err() != nil {
			return false
		}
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
