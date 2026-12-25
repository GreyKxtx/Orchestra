package secreview

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/secretscan"
)

const (
	maxSteps      = 3         // how many steps away from a handler its code is looked for
	maxPieceBytes = 256 << 10 // the longest piece that is looked into; no packet has room for one
	maxGuesses    = 2         // functions of one name that are taken when only the name is known
	maxLook       = 64        // of the functions of one name, or of the places near a file, that are looked at
	maxReach      = 1000      // pieces of one entry; no packet has room for them
)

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
	// named are the functions outside of tests by the last part of their name,
	// placed the same by where they are: a Go function by its folder, any other
	// by its file.
	named  map[nameKey][]bodyKey
	placed map[placeKey][]bodyKey
	uses   map[string]*fileUses // of the files that were read
	of     *collector           // what is known of the declarations
	near   map[string][]string  // the places a file's code knows of, by its own

	paths, fileOf map[string]string // a file to the name it goes on by, and back

	modelsAt lineNumbers // the calls to a model

	ctx     context.Context // of Take, and nobody's after it
	mu      sync.Mutex
	called  map[piece]*callees
	leads   map[leadKey]bool
	cleaned map[piece]cleaned
	sinks   lineNumbers
	hints   map[string][]Hint
}

// from says whether the index was made from these facts. It keeps what it works
// out of them, so facts are not changed in place under it.
func (x *index) from(f Facts) bool {
	return x != nil && sameSlice(x.facts.Files, f.Files) && sameSlice(x.facts.Symbols, f.Symbols) &&
		sameSlice(x.facts.Calls, f.Calls) && sameSlice(x.facts.Hints, f.Hints)
}

func sameSlice[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

type bodyKey struct{ fqn, file string }

// nameKey is a name in the languages that can call each other.
type nameKey struct {
	name, language string
	method         bool
}

type placeKey struct {
	nameKey
	place string
}

type leadKey struct {
	piece
	left int8
}

func family(language string) string {
	if isWeb(language) {
		return "script"
	}
	return language
}

// placeOf is where a file's functions are placed.
func placeOf(file, language string) string {
	if language == "go" {
		return dirOf(file)
	}
	return file
}

// source is a file and what is asked of its lines.
type source struct {
	*File
	starts []int
	spans  []ckg.SymbolSpan // its functions, from outer to inner
	owner  []int32          // the innermost of them at each line, from 1; 0 for none
	types  map[string]piece // declared in it, by name
	typed  []typeAt         // where it names them, once somebody asked
	masked []string         // its lines without secrets, once somebody asked

	scanned bool // for secrets, whose places are in the next one
	secrets []secretscan.Match
}

type typeAt struct {
	line int
	of   piece
}

// outermost are the pieces that lie in no other of them. What the others name
// is named in these.
func outermost(pieces []piece) (out []piece) {
	pieces = slices.Clone(pieces)
	slices.SortStableFunc(pieces, func(a, b piece) int {
		return cmp.Or(strings.Compare(a.file, b.file), a.line-b.line, b.end-a.end)
	})
	for _, p := range pieces {
		if tick(); len(out) == 0 || !out[len(out)-1].covers(p) {
			out = append(out, p)
		}
	}
	return out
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

// callees are what a piece names, each thing once.
type callees struct {
	to      []step
	types   []piece  // of the same file
	unsure  []string // not known what it is, or which of several
	guessed []string // known by its name alone: what it stands for changes with other code
}

type step struct {
	piece
	depth  int
	sure   bool // every step on the way there is certain
	known  *callees
	deeper []string // the project's code named here and too far away
}

func isFunc(kind string) bool { return kind == "func" || kind == "method" }

// work counts what was done, for the tests: they see by it, and not by the
// clock, that it goes by the length of a project and not by its square.
var work atomic.Int64

// tick is one unit of it. Every loop over a stranger's text has one.
func tick() { work.Add(1) }

// step is a unit of work that asks whether to go on.
func (x *index) step() error {
	tick()
	return x.ctx.Err()
}

func newIndex(ctx context.Context, f Facts) (*index, error) {
	x := &index{ctx: ctx,
		facts: f, files: make(map[string]*source, len(f.Files)), bodies: map[bodyKey][]ckg.SymbolSpan{}, in: map[string][]string{},
		named: map[nameKey][]bodyKey{}, placed: map[placeKey][]bodyKey{}, uses: map[string]*fileUses{}, near: map[string][]string{},
		called: map[piece]*callees{}, leads: map[leadKey]bool{},
	}
	if err := x.namePaths(); err != nil {
		return nil, err
	}
	for i := range f.Files {
		if err := x.step(); err != nil {
			return nil, err
		}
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
		if err := x.step(); err != nil {
			return nil, err
		}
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
				name := nameKey{lastName(s.FQN), family(src.Language), s.Kind == "method"}
				place := placeKey{name, placeOf(s.File, src.Language)}
				x.named[name] = append(x.named[name], key)
				x.placed[place] = append(x.placed[place], key)
			}
		}
		x.bodies[key] = append(x.bodies[key], s)
		src.spans = append(src.spans, s)
	}
	for _, src := range x.files {
		src.paint()
	}
	return x, ctx.Err()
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

// pick finds the functions a call may be to when its name is all that is known.
// Those near the file come first, which are its package or itself and what it
// imports, and what is far away is only taken when none is near: code that has
// nothing to do with it then changes nothing. all says that there are no others.
func (x *index) pick(src *source, names []nameKey, keep func(bodyKey) bool) (of []bodyKey, all bool, err error) {
	take := func(list []bodyKey) (n int, err error) {
		for _, key := range list[:min(len(list), maxLook)] {
			if err := x.step(); err != nil {
				return 0, err
			}
			if keep != nil && !keep(key) {
				continue
			}
			if n++; len(of) < maxGuesses && !slices.Contains(of, key) {
				of = append(of, key)
			}
		}
		return n, nil
	}
	some := false
	for _, name := range names {
		some = some || len(x.named[name]) > 0
	}
	if !some {
		return nil, true, x.step()
	}
	for _, place := range x.nearTo(src) {
		for _, name := range names {
			if _, err := take(x.placed[placeKey{name, place}]); err != nil {
				return nil, false, err
			}
		}
	}
	near := of
	total := 0
	for _, name := range names {
		n, err := take(x.named[name])
		if err != nil {
			return nil, false, err
		}
		if total += n; len(x.named[name]) > maxLook {
			total += maxGuesses + 1
		}
	}
	if len(near) > 0 {
		of = near
	}
	return of, total <= len(of), nil
}

// nearTo are the places a file's code knows of: its own first, then what it
// imports, and for a script what that imports.
func (x *index) nearTo(src *source) []string {
	own := placeOf(src.Path, src.Language)
	if near, ok := x.near[own]; ok || x.of == nil {
		return near
	}
	near := []string{own}
	add := func(places []string) {
		for _, p := range places {
			if tick(); len(near) < maxLook && !slices.Contains(near, p) {
				near = append(near, p)
			}
		}
	}
	if src.Language == "go" {
		add(x.of.importedFolders(own))
	} else if isWeb(src.Language) {
		add(x.of.importedFiles(own))
		for _, file := range near[1:] {
			add(x.of.importedFiles(file))
		}
	}
	x.near[own] = near
	return near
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

// reached is how far reach goes.
type reached struct {
	sure  bool // by certain steps alone
	steps int
	most  int // pieces, 0 for any number
}

// ofPacket is the way that is sent, or named.
var ofPacket = reached{steps: maxSteps, most: maxReach}

// reach is what the code of the starts names, and what that names, breadth
// first, the starts among them. beyond names what there were too many for.
func (x *index) reach(ctx context.Context, starts []piece, how reached) (out []step, beyond []string, err error) {
	at := map[piece]bool{}
	for _, p := range starts {
		if !at[p] {
			at[p] = true
			out = append(out, step{piece: p, sure: true})
		}
	}
	for i := 0; i < len(out); i++ {
		s := out[i]
		c, err := x.callsOf(ctx, s.piece)
		if err != nil {
			return nil, nil, err
		}
		out[i].known = c
		for _, to := range c.to {
			tick()
			switch {
			case how.sure && !to.sure || at[to.piece]:
			case s.depth >= how.steps:
				out[i].deeper = append(out[i].deeper, to.name)
			case how.most > 0 && len(out) >= how.most:
				beyond = append(beyond, to.name)
			default:
				at[to.piece] = true
				out = append(out, step{piece: to.piece, depth: s.depth + 1, sure: s.sure && to.sure})
			}
		}
	}
	return out, beyond, nil
}

// leadsToModel says whether a piece calls a model in so many steps. It may be
// by a guess: a question too many costs less than one not asked. Every answer
// is kept, so that all entries together cost what one of all their code would.
func (x *index) leadsToModel(ctx context.Context, p piece, left int8) (bool, error) {
	key := leadKey{p, left}
	if known, ok := x.leads[key]; ok {
		return known, nil
	}
	leads := x.modelsAt.in(p)
	if !leads && left > 0 {
		c, err := x.callsOf(ctx, p)
		if err != nil {
			return false, err
		}
		for _, to := range c.to {
			tick()
			if leads, err = x.leadsToModel(ctx, to.piece, left-1); leads || err != nil {
				break
			}
		}
		if err != nil {
			return false, err
		}
	}
	x.leads[key] = leads
	return leads, nil
}

// lineNumbers are the lines of something, by file.
type lineNumbers map[string][]int

func (l lineNumbers) sort() {
	for _, lines := range l {
		slices.Sort(lines)
	}
}

func (l lineNumbers) in(p piece) bool {
	lines := l[p.file]
	i, _ := slices.BinarySearch(lines, p.line)
	return i < len(lines) && lines[i] <= p.end
}
