// Package lockscan finds two mistakes with locks in Go code without running
// it: two locks that are taken in one order here and in the other there, and a
// lock that is still held where a function ends.
//
// It knows the code as it is written and no types beyond what the files say of
// themselves. What cannot be told that way is left out, so what it finds is a
// suspicion and an empty answer is no proof that the locks are right.
package lockscan

import (
	"cmp"
	"go/ast"
	"go/token"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// The kinds of a Spot.
const (
	LockOrder = "lock_order"
	LockKept  = "lock_kept"
)

// Spot is a place to look at. A lock is named after the type and the field it
// is in, a variable by its name.
//
// For LockOrder Func holds First and takes Second at Line, and at OtherLine
// somebody who holds Second takes First. For LockKept Func ends at Line with
// First still held, which it took at OtherLine.
type Spot struct {
	Kind, File, Func, First, Second string
	Line, OtherLine                 int
	OtherFile                       string
}

// Facts is what Join needs of a file. It holds nothing of the syntax tree.
type Facts struct {
	Path string
	// Package is the folder and the name of the package.
	Package string

	dir   string
	types map[string]typeInfo
	twice map[string]bool // types this file itself has in two forms
	vars  map[string]string
	funcs []function
	locks []lock
	takes []taking
	calls []call
	kept  []keeping
}

// typeInfo is a declared type: a struct with fields, or another name for under.
type typeInfo struct {
	under  string
	fields []field
}

type field struct {
	name, typ string
	embedded  bool
}

// A type is written as a string: "m" and "rw" are the mutexes, "*" and "[]"
// stand before what they lead to or are made of, "n:" before a type of the
// package, "q:" before the path of an import, a space and a type. "" is a type
// nobody told.
const (
	typeMutex, typeRWMutex = "m", "rw"
	typeNamed, typeOther   = "n:", "q:"
)

// value says how to come to a value: from a root over fields and elements.
type value struct {
	root  string // one of the letters below and what it needs, "" when unknown
	steps []string
}

const (
	rootType        = "T:" // a value of a type
	rootVar         = "V:" // a variable of the package
	rootCall        = "F:" // what a function of the package gives, or a conversion
	rootOther       = "Q:" // the same two of another package: path, space, name
	rootOtherCall   = "G:"
	stepElement     = "[]"
	stepAssigned    = "=" // of the same type, but which one is not known
	stepMethod      = "()"
	mostSteps       = 8
	mostHeld        = 32 // more locks at once than this and the function is not judged
	mostTakes       = 64 // different locks of one function a caller is told of
	mostEdges       = 16 // different ways to take the same two locks in one order
	mostEmbedded    = 5  // structs within each other to look for a field in
	mostIndirection = 8
)

// lock is a place where something called Lock or Unlock is used.
type lock struct {
	value    value
	instance string // which one it is within the function
	name     string // of the variable, when that is all there is
}

func (l lock) owner() string {
	i := strings.LastIndexByte(l.instance, '.')
	return l.instance[:max(i, 0)]
}

type held struct {
	lock, line int
	read       bool
}

type function struct {
	receiver, name string // "" for a function without a name
	shown          string
	instance       string // of the receiver
	result         string
	takes          []held
	alone          []int // locks it lets go without having taken them
	unsure         bool
}

// taking is a lock taken while others are held.
type taking struct {
	function int
	held     []held
	took     held
}

// call is a call while locks are held.
type call struct {
	function, line int
	held           []held
	on             value // of a method
	instance       string
	method         bool
	path, name     string
}

type keeping struct{ function, lock, line, end int }

// Collect reads one file. The file set may be of this file alone.
func Collect(name string, fset *token.FileSet, file *ast.File) Facts {
	f, _ := collect(name, fset, file)
	return f
}

// Join puts the files of a project together. The order of the files does not
// matter, nor do they change.
func Join(all []Facts) []Spot {
	spots, _ := join(all)
	return spots
}

type pack struct {
	key     string
	types   map[string]typeInfo
	twice   map[string]bool
	vars    map[string]string
	funcs   map[string][]callee // by receiver and name
	takes   map[callee][]taken
	noTwice map[string]bool // variables declared in two ways
}

type callee struct{ file, function int }

// class is a lock wherever it is: all values of a type have the same one.
type class struct {
	pack        *pack
	name, owner string
}

// known is what is known of a used lock.
type known struct {
	class  class
	ok     bool
	shared bool // reached through a pointer, so two names may be one mutex
	local  bool
}

type taken struct {
	class    class
	read     bool
	receiver bool // it is in the receiver itself
}

// typeOf is a type with the package its names are of.
type typeOf struct {
	typ  string
	pack *pack
}

type joiner struct {
	all    []Facts
	packs  map[string]*pack
	dirs   map[string]*pack
	paths  map[string]*pack
	known  [][]known
	steps  int
	alone  map[class]bool
	orders map[[2]class][]order
	pairs  [][2]class // in the order they came
}

// order is one place where the second of two locks is taken.
type order struct {
	held, took  bool // only to read
	around      []heldClass
	file, line  int
	shown, path string
}

type heldClass struct {
	class class
	read  bool
	owner string
}

func join(files []Facts) ([]Spot, int) {
	j := &joiner{all: slices.Clone(files), packs: map[string]*pack{}, dirs: map[string]*pack{}, paths: map[string]*pack{},
		alone: map[class]bool{}, orders: map[[2]class][]order{}}
	slices.SortStableFunc(j.all, func(a, b Facts) int { return cmp.Compare(a.Path, b.Path) })
	j.index()
	j.know()
	for i := range j.all {
		j.takings(i)
	}
	spots := append(j.orderSpots(), j.keptSpots()...)
	slices.SortStableFunc(spots, func(a, b Spot) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.First, b.First), cmp.Compare(a.Second, b.Second))
	})
	return slices.Compact(spots), j.steps
}

func (j *joiner) index() {
	for i := range j.all {
		f := &j.all[i]
		p := j.packs[f.Package]
		if p == nil {
			p = &pack{key: f.Package, types: map[string]typeInfo{}, twice: map[string]bool{}, vars: map[string]string{},
				funcs: map[string][]callee{}, takes: map[callee][]taken{}, noTwice: map[string]bool{}}
			j.packs[f.Package] = p
			if !strings.HasSuffix(f.Package, "_test") {
				j.dirs[f.dir] = p
			}
		}
		for name, t := range f.types {
			j.steps++
			if had, ok := p.types[name]; ok && !reflect.DeepEqual(had, t) {
				p.twice[name] = true
			}
			p.types[name] = t
		}
		for name := range f.twice {
			p.twice[name] = true
		}
		for name, t := range f.vars {
			j.steps++
			if had, ok := p.vars[name]; ok && had != t {
				p.noTwice[name] = true
			}
			p.vars[name] = t
		}
		for n, fn := range f.funcs {
			j.steps++
			if fn.name != "" {
				key := fn.receiver + "." + fn.name
				p.funcs[key] = append(p.funcs[key], callee{i, n})
			}
		}
	}
}

// know resolves every lock that is used, and notes those that some function
// lets go for another.
func (j *joiner) know() {
	j.known = make([][]known, len(j.all))
	for i := range j.all {
		f := &j.all[i]
		j.known[i] = make([]known, len(f.locks))
		for n, l := range f.locks {
			j.known[i][n] = j.lock(j.packs[f.Package], l)
		}
		for _, fn := range f.funcs {
			for _, n := range fn.alone {
				j.steps++
				if k := j.known[i][n]; k.ok {
					j.alone[k.class] = true
				}
			}
		}
	}
}

// other is the package an import path leads to, nil when it is not one of
// these files or cannot be told.
func (j *joiner) other(importPath string) *pack {
	if p, ok := j.paths[importPath]; ok {
		return p
	}
	var found *pack
	// Without a point in front it may be of the standard library.
	if first, rest, _ := strings.Cut(importPath, "/"); strings.Contains(first, ".") && len(importPath) < 1000 {
		for rest != "" && found == nil {
			j.steps++
			found = j.dirs[rest]
			_, rest, _ = strings.Cut(rest, "/")
		}
	}
	j.paths[importPath] = found
	return found
}

// plain takes pointers and other names off a type, until a struct, a mutex or
// something made of elements is left.
func (j *joiner) plain(t typeOf) typeOf {
	for range mostIndirection {
		j.steps++
		switch {
		case t.pack == nil:
			return typeOf{}
		case strings.HasPrefix(t.typ, "*"):
			t.typ = t.typ[1:]
		case strings.HasPrefix(t.typ, typeOther):
			where, name, _ := strings.Cut(t.typ[len(typeOther):], " ")
			t = typeOf{typeNamed + name, j.other(where)}
		case strings.HasPrefix(t.typ, typeNamed):
			name := t.typ[len(typeNamed):]
			info, ok := t.pack.types[name]
			if !ok || t.pack.twice[name] {
				return typeOf{}
			}
			// A new type of a mutex is not a mutex: it has no Lock.
			if info.under == "" || info.under == typeMutex || info.under == typeRWMutex {
				return t
			}
			t.typ = info.under
		default:
			return t
		}
	}
	return typeOf{}
}

// field finds a field, in embedded structs too, and the struct it is in.
func (j *joiner) field(t typeOf, name string) (owner typeOf, typ typeOf) {
	level := []typeOf{t}
	for range mostEmbedded {
		var next []typeOf
		for _, t := range level {
			t = j.plain(t)
			if !strings.HasPrefix(t.typ, typeNamed) {
				continue
			}
			for _, f := range t.pack.types[t.typ[len(typeNamed):]].fields {
				j.steps++
				if f.name == name {
					return t, typeOf{f.typ, t.pack}
				}
				if f.embedded && len(next) < mostHeld {
					next = append(next, typeOf{f.typ, t.pack})
				}
			}
		}
		level = next
	}
	return typeOf{}, typeOf{}
}

// embeddedMutex finds the mutex whose Lock a struct has as its own.
func (j *joiner) embeddedMutex(t typeOf) (owner typeOf, f field) {
	level := []typeOf{t}
	for range mostEmbedded {
		var next []typeOf
		for _, t := range level {
			t = j.plain(t)
			if !strings.HasPrefix(t.typ, typeNamed) {
				continue
			}
			name := t.typ[len(typeNamed):]
			if t.pack.funcs[name+".Lock"] != nil || t.pack.funcs[name+".Unlock"] != nil {
				return typeOf{}, field{}
			}
			for _, f := range t.pack.types[name].fields {
				j.steps++
				if !f.embedded {
					continue
				}
				if isMutex(f.typ) {
					return t, f
				}
				if len(next) < mostHeld {
					next = append(next, typeOf{f.typ, t.pack})
				}
			}
		}
		level = next
	}
	return typeOf{}, field{}
}

func isMutex(typ string) bool {
	typ = strings.TrimPrefix(typ, "*")
	return typ == typeMutex || typ == typeRWMutex
}

func (j *joiner) root(p *pack, root string) typeOf {
	if root == "" {
		return typeOf{}
	}
	kind, name := root[:2], root[2:]
	switch kind {
	case rootType:
		return typeOf{name, p}
	case rootOther, rootOtherCall:
		where, rest, _ := strings.Cut(name, " ")
		p, name = j.other(where), rest
		if p == nil {
			return typeOf{}
		}
	}
	if kind == rootVar || kind == rootOther {
		if p.noTwice[name] {
			return typeOf{}
		}
		return typeOf{p.vars[name], p}
	}
	if fn := j.function(p, "", name); fn != nil {
		return typeOf{fn.result, p}
	}
	if _, ok := p.types[name]; ok {
		return typeOf{typeNamed + name, p}
	}
	return typeOf{}
}

// function is the only one of that name, or nil.
func (j *joiner) function(p *pack, receiver, name string) *function {
	if found := p.funcs[receiver+"."+name]; len(found) == 1 {
		return &j.all[found[0].file].funcs[found[0].function]
	}
	return nil
}

// method finds the method a call on a value of a type runs.
func (j *joiner) method(t typeOf, name string) (callee, bool) {
	level := []typeOf{t}
	for range mostEmbedded {
		var next []typeOf
		for _, t := range level {
			t = j.plain(t)
			if !strings.HasPrefix(t.typ, typeNamed) {
				continue
			}
			typ := t.typ[len(typeNamed):]
			if found := t.pack.funcs[typ+"."+name]; len(found) > 0 {
				return found[0], len(found) == 1
			}
			for _, f := range t.pack.types[typ].fields {
				j.steps++
				if f.embedded && len(next) < mostHeld {
					next = append(next, typeOf{f.typ, t.pack})
				}
			}
		}
		level = next
	}
	return callee{}, false
}

// follow gives the type of a value.
func (j *joiner) follow(p *pack, v value) typeOf {
	t := j.root(p, v.root)
	for _, s := range v.steps {
		j.steps++
		switch {
		case s == stepAssigned:
		case s == stepElement:
			t = j.plain(t)
			if !strings.HasPrefix(t.typ, stepElement) {
				return typeOf{}
			}
			t.typ = t.typ[len(stepElement):]
		case strings.HasPrefix(s, stepMethod):
			c, ok := j.method(t, s[len(stepMethod):])
			if !ok {
				return typeOf{}
			}
			f := &j.all[c.file]
			t = typeOf{f.funcs[c.function].result, j.packs[f.Package]}
		default:
			_, t = j.field(t, s)
		}
	}
	return t
}

func shown(typ string) string {
	return strings.ReplaceAll(strings.TrimPrefix(typ, typeNamed), "{}", "")
}

// lock says which lock is meant.
func (j *joiner) lock(p *pack, l lock) known {
	v := l.value
	t := j.follow(p, v)
	if t.pack == nil {
		return known{}
	}
	if !isMutex(t.typ) {
		owner, f := j.embeddedMutex(t)
		if owner.pack == nil {
			return known{}
		}
		name := shown(owner.typ)
		return known{class: class{owner.pack, name + "." + f.name, name}, ok: true, shared: strings.HasPrefix(f.typ, "*")}
	}
	k := known{ok: true, shared: strings.HasPrefix(t.typ, "*")}
	at := len(v.steps)
	for at > 0 && v.steps[at-1] == stepElement {
		at--
	}
	switch {
	case at > 0 && !strings.HasPrefix(v.steps[at-1], stepMethod) && v.steps[at-1] != stepAssigned:
		owner, _ := j.field(j.follow(p, value{v.root, v.steps[:at-1]}), v.steps[at-1])
		if owner.pack == nil {
			return known{}
		}
		name := shown(owner.typ)
		k.class = class{owner.pack, name + "." + v.steps[at-1], name}
	case at == 0 && (strings.HasPrefix(v.root, rootVar) || strings.HasPrefix(v.root, rootOther)):
		k.class = class{t.pack, v.root[strings.LastIndexAny(v.root, " :")+1:], ""}
	default:
		k.local, k.class = true, class{p, l.name, ""}
	}
	return k
}

func (j *joiner) heldClasses(file int, all []held) []heldClass {
	f := &j.all[file]
	var out []heldClass
	for _, h := range all {
		j.steps++
		if k := j.known[file][h.lock]; k.ok && !k.local && !k.shared {
			out = append(out, heldClass{k.class, h.read, f.locks[h.lock].owner()})
		}
	}
	return out
}

// takings notes the order of all locks taken in a file.
func (j *joiner) takings(file int) {
	f := &j.all[file]
	for _, t := range f.takes {
		if f.funcs[t.function].unsure {
			continue
		}
		if took := j.heldClasses(file, []held{t.took}); len(took) == 1 {
			j.note(file, t.function, t.took.line, j.heldClasses(file, t.held), took[0])
		}
	}
	p := j.packs[f.Package]
	for _, c := range f.calls {
		if f.funcs[c.function].unsure {
			continue
		}
		to, ok := j.callee(p, c)
		if !ok {
			continue
		}
		around := j.heldClasses(file, c.held)
		if len(around) == 0 {
			continue
		}
		for _, t := range j.takesOf(to) {
			owner := "?"
			if t.receiver {
				owner = c.instance
			}
			j.note(file, c.function, c.line, around, heldClass{t.class, t.read, owner})
		}
	}
}

func (j *joiner) callee(p *pack, c call) (callee, bool) {
	if c.method {
		return j.method(j.follow(p, c.on), c.name)
	}
	if c.path != "" {
		if p = j.other(c.path); p == nil {
			return callee{}, false
		}
	}
	found := p.funcs["."+c.name]
	if len(found) != 1 {
		return callee{}, false
	}
	return found[0], true
}

// takesOf is the different locks a function takes itself.
func (j *joiner) takesOf(c callee) []taken {
	f := &j.all[c.file]
	p := j.packs[f.Package]
	if had, ok := p.takes[c]; ok {
		return had
	}
	fn := f.funcs[c.function]
	seen := map[taken]bool{}
	out := []taken{}
	for _, h := range j.heldClasses(c.file, fn.takes) {
		t := taken{h.class, h.read, fn.instance != "" && h.owner == fn.instance}
		if !seen[t] && len(out) < mostTakes {
			seen[t] = true
			out = append(out, t)
		}
	}
	p.takes[c] = out
	return out
}

func (j *joiner) note(file, function, line int, around []heldClass, took heldClass) {
	for _, h := range around {
		j.steps++
		if h.class == took.class {
			return // it holds this one already, or one like it: which, nobody told
		}
	}
	for _, h := range around {
		j.steps++
		a, b := h.class, took.class
		if a.owner != "" && a.owner == b.owner && a.pack == b.pack && h.owner != took.owner {
			continue // locks of two values
		}
		key := [2]class{a, b}
		had := j.orders[key]
		o := order{held: h.read, took: took.read, around: around, file: file, line: line, shown: j.all[file].funcs[function].shown, path: j.all[file].Path}
		if len(had) >= mostEdges || slices.ContainsFunc(had, func(x order) bool {
			return x.held == o.held && x.took == o.took && slices.EqualFunc(x.around, o.around, func(a, b heldClass) bool { return a.class == b.class && a.read == b.read })
		}) {
			continue
		}
		if had == nil {
			j.pairs = append(j.pairs, key)
		}
		j.orders[key] = append(had, o)
	}
}

func (j *joiner) orderSpots() []Spot {
	var spots []Spot
	done := map[[2]class]bool{}
	for _, key := range j.pairs {
		back := [2]class{key[1], key[0]}
		if done[back] {
			continue
		}
		done[key] = true
		if a, b, ok := j.against(key, j.orders[key], j.orders[back]); ok {
			if cmp.Or(cmp.Compare(b.path, a.path), cmp.Compare(b.line, a.line)) < 0 {
				a, b, key = b, a, back
			}
			spots = append(spots, Spot{Kind: LockOrder, File: a.path, Func: a.shown, First: key[0].name, Second: key[1].name,
				Line: a.line, OtherFile: b.path, OtherLine: b.line})
		}
	}
	return spots
}

// against finds two places that can wait for each other.
func (j *joiner) against(key [2]class, there, back []order) (a, b order, ok bool) {
	for _, a := range there {
		for _, b := range back {
			j.steps++
			// Who only reads does not wait for who only reads.
			if a.held && b.took || a.took && b.held || j.guarded(key, a, b) {
				continue
			}
			return a, b, true
		}
	}
	return a, b, false
}

// guarded reports a third lock both hold, which lets only one of them in.
func (j *joiner) guarded(key [2]class, a, b order) bool {
	for _, x := range a.around {
		for _, y := range b.around {
			j.steps++
			if x.class == y.class && x.class != key[0] && x.class != key[1] && !(x.read && y.read) {
				return true
			}
		}
	}
	return false
}

// saysSo is in the names of functions whose work it is to take a lock.
var saysSo = regexp.MustCompile(`(?i)lock|acquire`)

func (j *joiner) keptSpots() []Spot {
	var spots []Spot
	for i := range j.all {
		f := &j.all[i]
		for _, k := range f.kept {
			j.steps++
			fn, lock := f.funcs[k.function], j.known[i][k.lock]
			if fn.unsure || !lock.ok || !lock.local && j.alone[lock.class] || saysSo.MatchString(fn.name) {
				continue
			}
			spots = append(spots, Spot{Kind: LockKept, File: f.Path, Func: fn.shown, First: lock.class.name, Line: k.end, OtherFile: f.Path, OtherLine: k.line})
		}
	}
	return spots
}

func dirOf(name string) string { return path.Dir(path.Clean(strings.ReplaceAll(name, `\`, "/"))) }
