// Package secreview finds where a project takes something from outside and puts
// together the code behind each such entry, for a model to review. It gets
// plain values and gives plain values: it reads no file, asks no network and
// runs nothing.
//
// The project's text is data written by strangers. What goes on from here is
// in Packet, with the secrets hidden and every name bounded. Inventory still
// has the paths and the full names as the graph has them, since they are its
// keys: whoever shows one hides what is in it first.
package secreview

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/secretscan"
)

type Place struct {
	File          string
	Line, EndLine int
}

// File is a file of the project. The caller reads it and says what it is.
type File struct {
	Path, Language, Text string
	Test, Generated      bool
}

// Facts are what the review is made from.
type Facts struct {
	Files   []File
	Symbols []ckg.SymbolSpan
	Calls   []ckg.CallLink
	Hints   []Hint
}

// Hint is a dangerous path that a rule found.
type Hint struct {
	At   Place
	Kind string
}

// Area is what is asked about an entry.
type Area string

const (
	AreaAccess Area = "access" // who may come in and what they may do
	AreaLogic  Area = "logic"  // going round the rules of the program
	AreaPrompt Area = "prompt" // text of others that reaches a model
)

// Entry is a place where something comes in from outside.
type Entry struct {
	// ID is the kind, the name and the file, and no line. Of several that are
	// alike in all three the later ones have a number.
	ID   string
	Kind string // "http", "rpc", "command", "message", "file", "model", "hint"
	Name string // "POST /orders/{id}", the name of a command or of a message
	// At is where it is registered, with the handler when that is written there.
	At Place
	// Func is the full name of the handler, or of the function a handler is
	// written in. "" when the handler was not found, or is in no function.
	Func  string
	Areas []Area
}

// Sink is a place that does something worth misusing.
type Sink struct {
	Kind string // run, write, delete, db, net, auth, secret, model
	At   Place
	Func string
}

// Inventory is the list of entries and what is known not to be on it.
type Inventory struct {
	Entries []Entry
	Sinks   []Sink
	// Unread counts the files that were not looked at, or not whole, by
	// language: there are no rules for it, or the file is too large or broken.
	// "generated" counts those a program wrote.
	Unread map[string]int
	// Loose are the places that register something under a name put together
	// while the program runs, or that cannot be told from a registration.
	Loose []Place

	index *index
	how   map[string]origin // by Entry.ID
}

// origin is what Take knows of an entry's code and the Entry has no place for.
type origin struct {
	handler []piece  // all its bodies: a function may have one per build
	through []piece  // what the handler was wrapped in or stands behind
	missing []string // what of these was named and not found
}

const (
	maxFileBytes      = 1 << 20 // no file above it is read
	maxNameBytes      = 1 << 10 // a longer name is none
	maxShown          = 120     // characters of a name that goes on
	maxEntriesPerFile = 1000    // the rest of them is Loose
)

// Take lists the entries of a project. The same facts give the same list.
func Take(ctx context.Context, f Facts) (*Inventory, error) {
	x := newIndex(f)
	inv := &Inventory{Unread: map[string]int{}, index: x, how: map[string]origin{}}
	c := &collector{ctx: ctx, index: x, inv: inv, goCode: newGoCode(), web: newWebCode()}
	order := make([]*File, 0, len(f.Files))
	for i := range f.Files {
		order = append(order, &f.Files[i])
	}
	slices.SortStableFunc(order, func(a, b *File) int { return strings.Compare(a.Path, b.Path) })
	for _, file := range order {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if file.Test {
			continue
		}
		read := c.goFile
		lang := unreadKey(file)
		switch {
		case lang == "":
			continue // no code
		case file.Generated:
			inv.Unread["generated"]++
			continue
		case isWeb(file.Language):
			read = c.webFile
		case file.Language != "go":
			inv.Unread[lang]++
			continue
		}
		whole := false
		if len(file.Text) <= maxFileBytes {
			var err error
			if whole, err = read(file); err != nil {
				return nil, err
			}
		}
		if !whole {
			inv.Unread[lang]++
		}
	}
	if err := c.finish(); err != nil {
		return nil, err
	}
	return inv, nil
}

func isWeb(language string) bool {
	return slices.Contains([]string{"typescript", "tsx", "javascript", "jsx"}, language)
}

// noCode are the languages in which nothing is done, and nothing can come in.
// What is not here and has no rules is said to be unread.
var noCode = []string{"css", "scss", "less", "json", "yaml", "yml", "toml", "xml", "svg", "md", "markdown", "txt", "text", "csv",
	"sum", "mod", "work", "lock", "ini", "cfg", "conf", "env", "example", "gitignore", "gitattributes", "dockerignore", "editorconfig", "license"}

// unreadKey is what a file counts as when it is not read, "" for one with no
// code in it.
func unreadKey(f *File) string {
	key := strings.ToLower(f.Language)
	if key == "" || key == "unknown" {
		base := strings.ToLower(path.Base(f.Path))
		if key = strings.TrimPrefix(path.Ext(base), "."); key == "" {
			key = base
		}
	}
	switch {
	case slices.Contains(noCode, key):
		return ""
	case key == "html" && !strings.Contains(strings.ToLower(f.Text), "<script"):
		return ""
	case len(key) > 16 || strings.ContainsFunc(key, func(r rune) bool { return r >= unicode.MaxASCII || !unicode.IsPrint(r) }):
		return "other" // a stranger's word, and a list of them has no end
	}
	return key
}

// found is an entry before it has its number.
type found struct {
	Entry
	origin
	seq int
}

// collector is what Take gathers from the files until all of them are read.
// What a file names may be in one that comes later.
type collector struct {
	ctx     context.Context
	index   *index
	inv     *Inventory
	goCode  *goCode
	web     *webCode
	entries []found
	perFile map[string]int
	steps   int // left for the handler being looked up

	packages map[string]string // the graph's name of a Go package by its folder
	modules  map[string]string // the name of a Go module by its folder
	own      map[string]bool   // these names
	models   map[bodyKey]bool  // the functions that have an entry for a model
}

// add keeps an entry whose name is known, and says whether there was room.
func (c *collector) add(kind, name string, p piece, fn string, o origin) bool {
	if c.perFile == nil {
		c.perFile = map[string]int{}
	}
	if c.perFile[p.file]++; c.perFile[p.file] > maxEntriesPerFile || len(name) > maxNameBytes {
		c.loose(p)
		return false
	}
	c.entries = append(c.entries, found{Entry: Entry{Kind: kind, Name: shown(name), At: p.place(), Func: fn}, origin: o, seq: len(c.entries)})
	return true
}

func (c *collector) loose(p piece) { c.inv.Loose = append(c.inv.Loose, p.place()) }

func (c *collector) finish() error {
	if err := c.finishGo(); err != nil {
		return err
	}
	if err := c.finishWeb(); err != nil {
		return err
	}
	c.sortEntries()
	if err := c.addHints(); err != nil {
		return err
	}
	c.sortEntries()
	inv := c.inv
	slices.SortFunc(inv.Loose, comparePlaces)
	inv.Loose = slices.Compact(inv.Loose)
	slices.SortStableFunc(inv.Sinks, func(a, b Sink) int {
		return cmp.Or(comparePlaces(a.At, b.At), strings.Compare(a.Kind, b.Kind))
	})
	inv.Sinks = slices.Compact(inv.Sinks)

	models := map[bodyKey]bool{}
	for _, s := range inv.Sinks {
		if s.Kind == "model" {
			models[bodyKey{s.Func, s.At.File}] = true
		}
	}
	times := map[string]int{}
	for _, e := range c.entries {
		if err := c.ctx.Err(); err != nil {
			return err
		}
		id := e.Kind + ":" + e.Name + "@" + maskPath(e.At.File)
		if times[id]++; times[id] > 1 {
			id = fmt.Sprintf("%s#%d", id, times[id])
		}
		e.ID = id
		e.Areas = []Area{AreaAccess, AreaLogic}
		prompt := e.Kind == "model"
		if !prompt && len(models) > 0 {
			var err error
			if prompt, err = c.index.touches(c.ctx, slices.Concat(e.handler, e.through), models); err != nil {
				return err
			}
		}
		if prompt {
			e.Areas = append(e.Areas, AreaPrompt)
		}
		inv.Entries = append(inv.Entries, e.Entry)
		inv.how[id] = e.origin
	}
	return nil
}

func (c *collector) sortEntries() {
	slices.SortStableFunc(c.entries, func(a, b found) int {
		return cmp.Or(comparePlaces(a.At, b.At), strings.Compare(a.Kind, b.Kind), strings.Compare(a.Name, b.Name), a.seq-b.seq)
	})
}

func comparePlaces(a, b Place) int {
	return cmp.Or(strings.Compare(a.File, b.File), a.Line-b.Line, a.EndLine-b.EndLine)
}

// addHints makes an entry of every hint that no other entry leads to for
// certain: a packet of the others may be without its code. One function has
// one entry for all its hints of a kind.
func (c *collector) addHints() error {
	hints := slices.Clone(c.index.facts.Hints)
	slices.SortStableFunc(hints, func(a, b Hint) int {
		return cmp.Or(comparePlaces(a.At, b.At), strings.Compare(a.Kind, b.Kind))
	})
	if len(hints) == 0 {
		return nil
	}
	var starts []piece
	for _, e := range c.entries {
		starts = append(append(starts, e.handler...), e.through...)
	}
	steps, err := c.index.reach(c.ctx, starts, true)
	if err != nil {
		return err
	}
	seen := lineSet{}
	for _, s := range steps {
		seen.add(s.piece)
	}
	seen.sort()
	had := map[string]bool{}
	for _, h := range hints {
		if err := c.ctx.Err(); err != nil {
			return err
		}
		src := c.index.files[h.At.File]
		if src == nil || h.At.Line < 1 || h.At.Line > src.lines() {
			c.inv.Loose = append(c.inv.Loose, h.At) // there is no code to send
			continue
		}
		if src.Test || seen.has(h.At) {
			continue
		}
		p := piece{file: h.At.File, line: h.At.Line, end: min(max(h.At.EndLine, h.At.Line), src.lines())}
		name, fn := h.Kind, ""
		if s, ok := c.index.enclosing(h.At.File, h.At.Line); ok {
			name, fn = h.Kind+" "+s.Name, s.FQN
			p.name = s.Name
		}
		key := fmt.Sprintf("%s\x00%s\x00%s", h.At.File, h.Kind, fn)
		if fn != "" && had[key] {
			continue
		}
		had[key] = true
		o := origin{handler: []piece{p}}
		if fn != "" {
			o.handler = c.index.bodiesIn(fn, h.At.File)
		}
		c.add("hint", name, p, fn, o)
	}
	return nil
}

// lineSet are lines of files.
type lineSet map[string][][2]int

func (s lineSet) add(p piece) { s[p.file] = append(s[p.file], [2]int{p.line, p.end}) }

// sort joins what overlaps, so that has can look by halves.
func (s lineSet) sort() {
	for file, spans := range s {
		slices.SortFunc(spans, func(a, b [2]int) int { return cmp.Or(a[0]-b[0], a[1]-b[1]) })
		out := spans[:0]
		for _, l := range spans {
			if n := len(out); n > 0 && l[0] <= out[n-1][1] {
				out[n-1][1] = max(out[n-1][1], l[1])
			} else {
				out = append(out, l)
			}
		}
		s[file] = out
	}
}

func (s lineSet) has(p Place) bool {
	spans := s[p.File]
	i, _ := slices.BinarySearchFunc(spans, p.Line, func(l [2]int, line int) int { return l[1] - line })
	return i < len(spans) && spans[i][0] <= p.Line && max(p.Line, p.EndLine) <= spans[i][1]
}

// shown is a stranger's name as it goes on: on one line, without its secrets
// and not long. The secrets go first: half of one is not known for one.
func shown(name string) string {
	if len(name) > maxNameBytes {
		return fmt.Sprintf("(a name of %d bytes)", len(name))
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(name, "?"))
	name, _ = secretscan.Mask("", strings.TrimSpace(name))
	if runes := []rune(name); len(runes) > maxShown {
		return string(runes[:maxShown-1]) + "…"
	}
	return name
}

// maskPath is a path without a key of a known form in it. A long random name
// is usually no secret there, and a path has to stay recognisable.
func maskPath(p string) string {
	for _, m := range secretscan.Find("", p) {
		if m.Known {
			masked, _ := secretscan.Mask("", p)
			return masked
		}
	}
	return p
}
