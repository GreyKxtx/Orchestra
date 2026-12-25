package secreview

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/ckg"
)

// maxSteps is how many calls away from a handler its code is looked for.
const maxSteps = 3

// maxPieceBytes is the longest piece that is looked into for calls. No packet
// has room for one.
const maxPieceBytes = 256 << 10

// index is the facts by what they are asked for. Take makes it once and every
// Pack uses it: made for each entry anew, it would cost the entries times the
// project. What it works out later is kept under mu.
type index struct {
	facts Facts
	files map[string]*source
	// bodies are the functions by full name and file: one that is declared once
	// per build has a body in each of its files.
	bodies map[bodyKey][]ckg.SymbolSpan
	in     map[string][]string // a full name's files
	calls  map[bodyKey][]ckg.CallLink
	byName map[string][]bodyKey // functions outside of tests by the last part of their name
	// imports are the packages a Go file imports, near those that any file of
	// its folder does. None are known to an index that no Take filled.
	imports, near map[string]map[string]bool

	mu      sync.Mutex
	called  map[piece]*callees
	cleaned map[piece]cleaned
	sinks   map[string][]int // lines, by file
	hints   map[string][]Hint
}

// of says whether the index was made from these facts. It keeps what it works
// out of them, so facts are not changed in place under it.
func (x *index) of(f Facts) bool {
	return x != nil && sameSlice(x.facts.Files, f.Files) && sameSlice(x.facts.Symbols, f.Symbols) &&
		sameSlice(x.facts.Calls, f.Calls) && sameSlice(x.facts.Hints, f.Hints)
}

func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

type bodyKey struct{ fqn, file string }

// source is a file and what is asked of its lines.
type source struct {
	*File
	starts []int
	spans  []ckg.SymbolSpan // its functions, from outer to inner
	owner  []int32          // the innermost of them at each line, from 1; 0 for none
	types  map[string]piece // declared in it, by name
	masked []string         // its lines without secrets, once somebody asked
}

// piece is a run of lines that is sent, or left out, as one.
type piece struct {
	file      string
	line, end int
	name      string
	// owner is the function whose calls these are. A piece that is a part of it
	// has only those that its text names.
	owner bodyKey
	part  bool
}

func (p piece) place() Place { return Place{File: p.file, Line: p.line, EndLine: p.end} }

type callees struct {
	to      []step
	unknown []string // called, and one of several functions of the project
	types   []piece  // of the same file, that its text names
}

type step struct {
	piece
	depth   int
	sure    bool // every call on the way there is certain
	unknown []string
}

func isFunc(kind string) bool { return kind == "func" || kind == "method" }

func newIndex(f Facts) *index {
	x := &index{
		facts: f, files: make(map[string]*source, len(f.Files)), bodies: map[bodyKey][]ckg.SymbolSpan{}, in: map[string][]string{},
		calls: map[bodyKey][]ckg.CallLink{}, byName: map[string][]bodyKey{}, imports: map[string]map[string]bool{}, near: map[string]map[string]bool{}, called: map[piece]*callees{},
	}
	for i := range f.Files {
		file := &f.Files[i]
		src := &source{File: file, starts: []int{0}}
		for at := 0; ; {
			n := strings.IndexByte(file.Text[at:], '\n')
			if n < 0 {
				break
			}
			at += n + 1
			src.starts = append(src.starts, at)
		}
		x.files[file.Path] = src
	}
	for _, s := range f.Symbols {
		src := x.files[s.File]
		if src == nil || s.Line < 1 || s.Line > src.lines() {
			continue // the file changed since the graph read it
		}
		s.EndLine = min(max(s.EndLine, s.Line), src.lines())
		if !isFunc(s.Kind) {
			if src.types == nil {
				src.types = map[string]piece{}
			}
			src.types[s.Name] = piece{file: s.File, line: s.Line, end: s.EndLine, name: s.Name}
			continue
		}
		key := bodyKey{s.FQN, s.File}
		if len(x.bodies[key]) == 0 {
			x.in[s.FQN] = append(x.in[s.FQN], s.File)
			if !src.Test {
				x.byName[lastName(s.FQN)] = append(x.byName[lastName(s.FQN)], key)
			}
		}
		x.bodies[key] = append(x.bodies[key], s)
		src.spans = append(src.spans, s)
	}
	for _, src := range x.files {
		src.paint()
	}
	for _, c := range f.Calls {
		key := bodyKey{c.From, c.FromFile}
		x.calls[key] = append(x.calls[key], c)
	}
	return x
}

// paint finds the innermost function of each line in one pass.
func (s *source) paint() {
	slices.SortStableFunc(s.spans, func(a, b ckg.SymbolSpan) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return b.EndLine - a.EndLine
	})
	s.owner = make([]int32, len(s.starts)+1)
	var open []int32
	next := 0
	for line := 1; line < len(s.owner); line++ {
		for len(open) > 0 && s.spans[open[len(open)-1]-1].EndLine < line {
			open = open[:len(open)-1]
		}
		for ; next < len(s.spans) && s.spans[next].Line == line; next++ {
			open = append(open, int32(next+1))
		}
		if len(open) > 0 {
			s.owner[line] = open[len(open)-1]
		}
	}
}

// lines is how many the file has, as an editor numbers them.
func (s *source) lines() int {
	if n := len(s.starts); n > 1 && s.starts[n-1] == len(s.Text) {
		return n - 1
	}
	return len(s.starts)
}

// text is the lines from one to another as they are.
func (s *source) text(line, end int) string {
	to := len(s.Text)
	if end < len(s.starts) {
		to = s.starts[end]
	}
	return s.Text[s.starts[line-1]:to]
}

func (x *index) enclosing(file string, line int) (ckg.SymbolSpan, bool) {
	src := x.files[file]
	if src == nil || line < 1 || line >= len(src.owner) || src.owner[line] == 0 {
		return ckg.SymbolSpan{}, false
	}
	return src.spans[src.owner[line]-1], true
}

// bodiesIn are the bodies of a function in one file.
func (x *index) bodiesIn(fqn, file string) []piece {
	key := bodyKey{fqn, file}
	var out []piece
	for _, s := range x.bodies[key] {
		out = append(out, piece{file: file, line: s.Line, end: s.EndLine, name: s.Name, owner: key})
	}
	return out
}

// bodiesOf are the bodies of a function in all its files outside of tests.
func (x *index) bodiesOf(fqn string) []piece {
	var out []piece
	for _, file := range x.in[fqn] {
		if !x.files[file].Test {
			out = append(out, x.bodiesIn(fqn, file)...)
		}
	}
	return out
}

func lastName(fqn string) string { return fqn[strings.LastIndexAny(fqn, ".:/")+1:] }

var (
	reWord = regexp.MustCompile(`[\p{L}_$][\p{L}\p{N}_$]*`)
	reCall = regexp.MustCompile(`([\p{L}_$][\p{L}\p{N}_$]*)\(`)
)

// callsOf is what a piece calls. In Go what is not ByName is certain; in the
// other languages the graph has no certain link but to a named module.
func (x *index) callsOf(p piece) *callees {
	x.mu.Lock()
	defer x.mu.Unlock()
	if c := x.called[p]; c != nil {
		return c
	}
	c := &callees{}
	x.called[p] = c
	src := x.files[p.file]
	text := src.text(p.line, p.end)
	if len(text) > maxPieceBytes {
		return c
	}
	had := map[piece]bool{p: true}
	add := func(to piece, sure bool) {
		if !had[to] {
			had[to] = true
			c.to = append(c.to, step{piece: to, sure: sure})
		}
	}
	unknown := map[string]bool{}
	guess := func(name string, on bool) {
		if unknown[name] {
			return
		}
		unknown[name] = true
		of, many := x.candidates(src, name, on)
		if many {
			c.unknown = append(c.unknown, name)
		}
		for _, key := range of {
			for _, b := range x.bodiesIn(key.fqn, key.file) {
				add(b, false)
			}
		}
	}
	named := map[string]int{} // the words of the text, by where they are first
	for _, at := range reWord.FindAllStringIndex(text, -1) {
		w := text[at[0]:at[1]]
		if _, twice := named[w]; twice {
			continue
		}
		named[w] = at[0]
		if t, ok := src.types[w]; ok && t != (piece{file: p.file, line: p.line, end: p.end, name: p.name}) {
			c.types = append(c.types, t)
		}
	}
	if p.owner.fqn == "" { // the graph has no calls from outside of a function
		for _, m := range reCall.FindAllStringSubmatch(text, -1) {
			guess(m[1], false)
		}
		return c
	}
	links := slices.Clone(x.calls[p.owner])
	slices.SortStableFunc(links, func(a, b ckg.CallLink) int { return named[lastName(a.To)] - named[lastName(b.To)] })
	for _, l := range links {
		name := lastName(l.To)
		if _, in := named[name]; p.part && !in || l.Relation != "calls" || l.External {
			continue
		}
		if l.Linked {
			if to := x.files[l.ToFile]; to != nil && !to.Test {
				for _, b := range x.bodiesIn(l.To, l.ToFile) {
					add(b, !l.ByName)
				}
				// A method found by its name is one of those it may be.
				if l.ByName && x.isMethod(bodyKey{l.To, l.ToFile}) {
					guess(name, true)
				}
			}
		} else if name == l.To {
			guess(name, true)
		}
	}
	return c
}

// maxGuesses is how many functions of one name a call may be to and still
// have them all beside it.
const maxGuesses = 2

// candidates are the functions a call of this name may be to, when all that is
// known is the name: those of the file, else those near it. For Go that is
// its package and what that imports. With more than a few it is not known.
// What is called on something, as all of these are in Go, is a method, and
// the file it is called in says nothing of it.
func (x *index) candidates(src *source, name string, on bool) (of []bodyKey, many bool) {
	isGo := src.Language == "go"
	all := x.byName[name]
	var here []bodyKey
	for _, key := range all {
		if key.file == src.Path && len(here) <= maxGuesses {
			here = append(here, key)
		}
	}
	if len(here) > 0 && !isGo && !on {
		return here[:min(len(here), maxGuesses)], len(here) > maxGuesses
	}
	imports, known := x.near[dirOf(src.Path)]
	for _, key := range all {
		if isGo && on && !x.isMethod(key) {
			continue
		}
		to := x.files[key.file]
		if (to.Language == "go") != isGo || !isGo && !isWeb(to.Language) {
			continue
		}
		if isGo && known && dirOf(key.file) != dirOf(src.Path) && !imports[packageOf(key.fqn)] {
			continue
		}
		if len(of) == maxGuesses {
			return nil, true
		}
		of = append(of, key)
	}
	return of, false
}

func (x *index) isMethod(key bodyKey) bool {
	b := x.bodies[key]
	return len(b) > 0 && b[0].Kind == "method"
}

func dirOf(file string) string { return file[:max(strings.LastIndexByte(file, '/'), 0)] }

// packageOf is the import path in a Go function's full name.
func packageOf(fqn string) string {
	slash := strings.LastIndexByte(fqn, '/') + 1
	if dot := strings.IndexByte(fqn[slash:], '.'); dot >= 0 {
		return fqn[:slash+dot]
	}
	return fqn
}

// reach is what can be called from the starts in maxSteps calls, breadth
// first, the starts among them. With sureOnly it goes by certain calls alone.
// Pack collects with it, and Take asks it whether a hint is on somebody's way:
// if the two saw different code, a hint could be taken for sent and not be.
func (x *index) reach(ctx context.Context, starts []piece, sureOnly bool) ([]step, error) {
	var out []step
	at := map[piece]int{}
	for _, p := range starts {
		if _, had := at[p]; !had {
			at[p] = len(out)
			out = append(out, step{piece: p, sure: true})
		}
	}
	for i := 0; i < len(out); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if out[i].depth == maxSteps {
			continue
		}
		c := x.callsOf(out[i].piece)
		out[i].unknown = c.unknown
		for _, to := range c.to {
			if sureOnly && !to.sure {
				continue
			}
			if _, had := at[to.piece]; had {
				continue
			}
			at[to.piece] = len(out)
			out = append(out, step{piece: to.piece, depth: out[i].depth + 1, sure: out[i].sure && to.sure})
		}
	}
	return out, nil
}

// touches says whether the code behind an entry has one of these functions in
// it. It may be by a guess: a question too many costs less than one not asked.
func (x *index) touches(ctx context.Context, starts []piece, fns map[bodyKey]bool) (bool, error) {
	steps, err := x.reach(ctx, starts, false)
	return slices.ContainsFunc(steps, func(s step) bool { return s.owner.fqn != "" && fns[s.owner] }), err
}
