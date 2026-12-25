package secreview

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
)

// What a piece of code leads to is found by its names. While Take has the tree
// of a file, every name in it that could stand for code is noted with its line,
// whatever is done with it: called, passed on, or a list that is asked. A packet
// is whole when each of them is in it, or is known to be of no code of the
// project. What is known to be so has rules; the rest, whatever its form, is
// named as not known.

type useKind int8

const (
	useName   useKind = iota // something declared outside of functions, or not in the file
	useMember                // something of a value
	useNew                   // a class something is made of
	useLocal                 // a variable of the function around
	useGiven                 // what the function around was given
	useLost                  // a place nothing can be said of
)

// use is a name as a file uses it.
type use struct {
	name string // as it is told
	kind useKind
	// called: else it is passed on, or only asked.
	called bool
	// picked: it is one of a list of functions that is called.
	picked bool
	// ref is what it leads to. A script has the names a.b.c in ops.
	ref goRef
	// The lines a local name is declared in.
	line, end int32
	changed   bool // it is given something else later
}

// fileUses are the uses of a file, and the lines they are in, in their order.
type fileUses struct {
	list []use
	at   []usedAt
}

type usedAt struct{ line, use int32 }

type useKey struct {
	name, ref string
	kind      useKind
	flags     [2]bool
	line      int32
}

// noted gathers the uses of a file.
type noted struct {
	*fileUses
	had map[useKey]int32
}

func newNoted() noted { return noted{&fileUses{}, map[useKey]int32{}} }

func (n noted) add(line int, u use) {
	key := useKey{u.name, u.ref.String(), u.kind, [2]bool{u.called, u.picked}, u.line}
	i, ok := n.had[key]
	if !ok {
		i = int32(len(n.list))
		n.had[key] = i
		n.list = append(n.list, u)
	}
	n.at = append(n.at, usedAt{int32(line), i})
}

func (n noted) done() *fileUses {
	slices.SortStableFunc(n.at, func(a, b usedAt) int { return cmp.Compare(a.line, b.line) })
	n.list, n.at = slices.Clip(n.list), slices.Clip(slices.Compact(n.at))
	return n.fileUses
}

var reWord = regexp.MustCompile(`[\p{L}_$][\p{L}\p{N}_$]*`)

// lookup is one piece while its names are looked up.
type lookup struct {
	*index
	src  *source
	at   piece
	c    *callees
	had  map[piece]bool
	told map[string]bool
	err  error
}

// callsOf is what a piece leads to.
func (x *index) callsOf(ctx context.Context, p piece) (*callees, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if c := x.called[p]; c != nil {
		return c, nil
	}
	x.ctx = ctx
	l := &lookup{index: x, src: x.files[p.file], at: p, c: &callees{}, had: map[piece]bool{}, told: map[string]bool{}}
	text := l.src.text(p.line, p.end)
	uses := x.uses[p.file]
	if len(text) > maxPieceBytes {
		l.unsure("code too long to look into")
		return l.c, nil
	}
	l.types()
	if uses == nil {
		words, language := map[string]bool{}, family(l.src.Language)
		for _, at := range reWord.FindAllStringIndex(text, -1) {
			if w := text[at[0]:at[1]]; !words[w] {
				words[w] = true
				l.guess(w, nil, nameKey{w, language, false}, nameKey{w, language, true})
			}
		}
		l.unsure("names in " + x.path(p.file) + ", which is not read")
	} else {
		i, _ := slices.BinarySearchFunc(uses.at, p.line, func(u usedAt, line int) int { return cmp.Or(cmp.Compare(int(u.line), line), 1) })
		done := map[int32]bool{}
		for ; i < len(uses.at) && int(uses.at[i].line) <= p.end && l.err == nil; i++ {
			l.err = x.step()
			if n := uses.at[i].use; !done[n] {
				done[n] = true
				l.use(&uses.list[n])
			}
		}
	}
	if l.err != nil {
		return nil, l.err
	}
	x.called[p] = l.c
	return l.c, nil
}

// types are the types of the file that the piece names. Where the file names
// them is found once: pieces lie in each other.
func (l *lookup) types() {
	src := l.src
	if src.typed == nil && len(src.types) > 0 {
		line, last := 1, 0
		for _, at := range reWord.FindAllStringIndex(src.Text, -1) {
			tick()
			if t, ok := src.types[src.Text[at[0]:at[1]]]; ok {
				line += strings.Count(src.Text[last:at[0]], "\n")
				last = at[0]
				if n := len(src.typed); n == 0 || src.typed[n-1] != (typeAt{line, t}) {
					src.typed = append(src.typed, typeAt{line, t})
				}
			}
		}
	}
	i, _ := slices.BinarySearchFunc(src.typed, l.at.line, func(t typeAt, line int) int { return cmp.Or(cmp.Compare(t.line, line), 1) })
	had := map[piece]bool{}
	for ; i < len(src.typed) && src.typed[i].line <= l.at.end; i++ {
		tick()
		if t := src.typed[i].of; !had[t] && (t.end < l.at.line || l.at.end < t.line) {
			had[t] = true
			l.c.types = append(l.c.types, t)
		}
	}
}

// use looks a name up. What no rule knows is not known.
func (l *lookup) use(u *use) {
	switch u.kind {
	case useLocal, useGiven:
		decl := piece{file: l.at.file, line: int(u.line), end: int(u.end), name: u.name}
		switch {
		case l.at.line <= decl.line && decl.line <= l.at.end: // it is in the piece
		case u.kind == useGiven || decl.covers(l.at):
			l.unsure(u.name)
		default:
			l.code(decl, true)
			if u.changed {
				l.unsure(u.name)
			}
		}
	case useLost:
		l.unsure(u.name)
	default:
		if l.src.Language == "go" {
			l.goUse(u)
		} else {
			l.webUse(u)
		}
	}
}

func (l *lookup) code(to piece, sure bool) {
	if l.at.covers(to) || l.had[to] {
		return
	}
	l.had[to] = true
	l.c.to = append(l.c.to, step{piece: to, sure: sure})
}

// function adds the bodies of a function, and says whether there are any.
func (l *lookup) function(bodies []piece) bool {
	for _, b := range bodies {
		l.code(b, true)
	}
	return len(bodies) > 0
}

// changes adds the places where a variable is given something else, or tells
// that there are more than a few.
func (l *lookup) changes(name string, at []piece) {
	if len(at) > maxGuesses {
		l.unsure(name)
		at = at[:maxGuesses]
	}
	for _, p := range at {
		l.code(p, true)
	}
}

func (l *lookup) unsure(name string) {
	if !l.told[name] {
		l.told[name] = true
		l.c.unsure = append(l.c.unsure, name)
	}
}

// guess adds the functions a name may stand for, and tells it when it may stand
// for more. false when the project has none.
func (l *lookup) guess(told string, keep func(bodyKey) bool, names ...nameKey) bool {
	of, all, err := l.pick(l.src, names, keep)
	if err != nil {
		l.err = err
		return true
	}
	for _, key := range of {
		for _, b := range l.bodiesIn(key.fqn, key.file) {
			l.code(b, false)
		}
	}
	if !all {
		l.unsure(told)
	}
	if len(of) == 0 && all {
		return false
	}
	l.c.guessed = append(l.c.guessed, told)
	return true
}
