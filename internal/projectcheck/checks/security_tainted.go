package checks

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "security.tainted_path", Rev: 1,
		// Off until there is something to try it on. The projects had few servers
		// that open files or start programs, and nothing was found in them.
		Trial: "five projects and a collection of some 280 modules, in Go: 0 found, so nothing is known of how many are right. " +
			"With the arguments of a program believed to be foreign everywhere it was 60, all followed rightly and none of them a fault: that is off",
		Langs: []string{"go"},
		Join: &rules.Join{
			Collect: taintedCollect,
			Done:    taintedDone,
			// A function may be declared once more for another system, and check
			// there what it is given.
			CouldHold: func(f arch.Finding, u rules.Unseen) bool {
				return strings.HasSuffix(f.Note, taintedCallNote) && u.Language == "go" && !rules.IsTestFile(u.Path) &&
					path.Dir(u.Path) == path.Dir(f.Places[0].File)
			},
		},
	})
}

// Where a value comes from.
const (
	taintedRequest  = "request"  // what a request says
	taintedBody     = "body"     // what was decoded from the body of one
	taintedArgs     = "args"     // what the program was started with
	taintedSettings = "settings" // what a file of settings says
	// The two below are ends that a function of the package ties up.
	taintedParam = "param" // the function was given it
	taintedCall  = "call"  // another function gave it
)

// taintedPlaces are where a value may do harm, with the sources that are told
// of there. Whoever starts a program or writes its settings may open the files
// and start the programs they name: that is what the program is for. What they
// say spliced into a command or a query is another thing.
var taintedPlaces = map[string]struct {
	kind, note string
	from       []string
}{
	"program": {"tainted_command", "%s decides which program is started", []string{taintedRequest, taintedBody}},
	"shell":   {"tainted_command", "%s is part of a command a shell reads", []string{taintedRequest, taintedBody, taintedArgs, taintedSettings}},
	"file":    {"tainted_file", "%s decides which file it is", []string{taintedRequest, taintedBody}},
	"address": {"tainted_address", "%s decides which server is asked", []string{taintedRequest, taintedBody}},
	"query":   {"tainted_query", "%s is part of the text of a query", []string{taintedRequest, taintedBody, taintedArgs, taintedSettings}},
}

var taintedSays = map[string]string{
	taintedRequest: "what a request says", taintedBody: "what a request says",
	taintedArgs: "what the program is started with", taintedSettings: "what the settings say",
}

const (
	taintedNote     = "; no check of it is in sight in this function"
	taintedCallNote = "; no check of it is in sight here or in the one function called on the way. More calls, and interfaces, are not followed"
)

// taintedMost is how many places a finding names.
const taintedMost = 6

// taintedWork is how many ends one file may be tried with. No file of a person
// comes near it.
const taintedWork = 200_000

// taintedFact is what a file tells of the ways of its values.
type taintedFact struct {
	decls   []string // the functions declared
	reaches []taintedReach
	passes  []taintedPass
	gives   []taintedPass
	cut     bool // there was more than is followed
}

// taintedFrom is where a value comes from. It is made of words and numbers:
// it outlives the file.
type taintedFrom struct {
	kind   string
	key    int    // of a taintedWalk, and of no use after it
	name   string // the call or the field, for people
	line   int
	index  int  // which parameter, or which result
	reads  bool // the parameter is the request, and this was read from it here
	callee string
	given  []taintedPass // what the callee was given
}

// taintedShape is how a value was put together.
type taintedShape struct {
	lead   bool // nothing stands before it, or no more than http://
	joined bool // it is part of a longer text
	sql    bool // that begins as a statement in SQL
}

func (s taintedShape) in(outer taintedShape) taintedShape {
	return taintedShape{s.lead && outer.lead, s.joined || outer.joined, s.sql || outer.sql}
}

// taintedPass is a value given to a function, or given back by one.
type taintedPass struct {
	fn      string // the function given to, or giving back
	index   int    // which parameter or result
	in      string // the function it happens in
	from    taintedFrom
	shape   taintedShape
	request bool // it is the request itself
	steps   []int
	line    int
}

// taintedReach is a value at a place where it may do harm.
type taintedReach struct {
	in    string
	from  taintedFrom
	shape taintedShape
	steps []int
	place string // of taintedPlaces
	call  string // "os.Open"
	line  int
	at    int
}

// taintedFound is a way from a source to a place.
type taintedFound struct {
	hit    rules.Hit
	places []arch.Place // all but the first
}

func taintedCollect(f *rules.File) any {
	c := codeFileOf(f)
	if !c.ok || c.g == nil {
		return nil
	}
	fact := taintedLook(c.g)
	if len(fact.decls) == 0 && len(fact.reaches) == 0 && !fact.cut {
		return nil
	}
	return fact
}

func taintedDone(p *rules.Project, got []rules.Got) rules.Outcome {
	o := rules.Outcome{State: rules.StateDone}
	ways, cut := taintedWays(got, taintedWork, p.Checkpoint)
	byFile := map[string][]taintedFound{}
	var files []string
	for _, found := range ways {
		file := found.places[0].File
		if byFile[file] == nil {
			files = append(files, file)
		}
		byFile[file] = append(byFile[file], found)
	}
	slices.Sort(files)
	for _, file := range files {
		all := byFile[file]
		// FindingsOf puts them in this order too.
		slices.SortStableFunc(all, func(a, b taintedFound) int { return a.hit.Line - b.hit.Line })
		hits := make([]rules.Hit, len(all))
		for i, f := range all {
			hits[i] = f.hit
		}
		findings := rules.FindingsOf("security.tainted_path", file, hits)
		for i := range findings {
			findings[i].Places = all[i].places
		}
		o.Findings = append(o.Findings, findings...)
	}
	o.Unseen = cut
	if n := len(cut); n > 0 {
		o.Partial = fmt.Sprintf("too long to follow every value in: %s", strings.Join(cut[:min(n, 5)], ", "))
	}
	return o
}

// taintedEnd is a parameter or a result of a function, where what one file
// tells of a value meets what another does.
type taintedEnd struct {
	dir, fn string
	index   int
}

// taintedAt is what a function does with a value, and the file it does it in.
type taintedAt[T any] struct {
	of   T
	file string
}

// taintedTie ties the ends up.
type taintedTie struct {
	decls  map[taintedEnd][]string // the files a function is declared in, index 0
	inside map[taintedEnd][]taintedAt[taintedReach]
	gives  map[taintedEnd][]taintedAt[taintedPass]
	giving map[taintedEnd][]string // the files gives are in
	sure   map[taintedAsked]bool
	had    map[taintedAt[int]]bool // the places found
	out    []taintedFound
}

// taintedAsked is an end as a parameter, or as a result.
type taintedAsked struct {
	taintedEnd
	result bool
}

// taintedLike is all of a value that says whether it does harm at the places
// inside a function. A second one alike finds nothing the first did not.
type taintedLike struct {
	taintedEnd
	kind    string
	shape   taintedShape
	request bool
}

// taintedWays are the ways from a source to a place in one function, or in
// two of a package of which one calls the other. A place is found once. When
// a file asks for more than most steps, the rest of it is left out and it is
// among cut. step is called at each of them, and may not return.
func taintedWays(got []rules.Got, most int, step func()) (out []taintedFound, cut []string) {
	t := &taintedTie{
		decls: map[taintedEnd][]string{}, inside: map[taintedEnd][]taintedAt[taintedReach]{},
		gives: map[taintedEnd][]taintedAt[taintedPass]{}, giving: map[taintedEnd][]string{},
		sure: map[taintedAsked]bool{}, had: map[taintedAt[int]]bool{},
	}
	type given struct {
		end  taintedEnd
		kind string
		// of a parameter
		index int
		reads bool
		shape taintedShape
	}
	alike := map[given]bool{}
	for _, g := range got {
		dir, fact := path.Dir(g.Path), g.Fact.(*taintedFact)
		for _, fn := range fact.decls {
			step()
			e := taintedEnd{dir: dir, fn: fn}
			t.decls[e] = append(t.decls[e], g.Path)
		}
		for _, r := range fact.reaches {
			step()
			if r.from.kind == taintedParam {
				e := taintedEnd{dir, r.in, r.from.index}
				t.inside[e] = append(t.inside[e], taintedAt[taintedReach]{r, g.Path})
			}
		}
		for _, p := range fact.gives {
			step()
			e := taintedEnd{dir, p.fn, p.index}
			if files := t.giving[e]; len(files) == 0 || files[len(files)-1] != g.Path {
				t.giving[e] = append(files, g.Path)
			}
			like := given{end: e, kind: p.from.kind, shape: p.shape}
			if p.from.kind == taintedParam {
				like.index, like.reads = p.from.index, p.from.reads
			}
			if !alike[like] {
				alike[like] = true
				t.gives[e] = append(t.gives[e], taintedAt[taintedPass]{p, g.Path})
			}
		}
	}
	tried := map[taintedLike]bool{}
	for _, g := range got {
		dir, fact := path.Dir(g.Path), g.Fact.(*taintedFact)
		left := most
		more := func() bool {
			step()
			left--
			return left >= 0
		}
		for _, r := range fact.reaches {
			if !more() {
				break
			}
			at := taintedAt[taintedReach]{r, g.Path}
			switch r.from.kind {
			case taintedParam: // see passes
			case taintedCall:
				e := taintedEnd{dir, r.from.callee, r.from.index}
				files := t.giving[e]
				if !t.agree(taintedAsked{e, true}, files) {
					continue
				}
				for _, back := range t.gives[e] {
					if !more() || t.had[taintedAt[int]{r.at, g.Path}] {
						break
					}
					t.back(at, back, files)
				}
			default:
				t.add(at, r.from, r.shape, g.Path, r.in, nil, func() []arch.Place { return taintedLines(g.Path, r.steps, 0) })
			}
		}
		for _, p := range fact.passes {
			if !more() {
				break
			}
			if p.from.kind == taintedParam || p.from.kind == taintedCall {
				continue // two calls
			}
			e := taintedEnd{dir, p.fn, p.index}
			like := taintedLike{e, p.from.kind, p.shape, p.request}
			if tried[like] {
				continue
			}
			var files []string
			for _, r := range t.inside[e] {
				if len(files) == 0 || files[len(files)-1] != r.file {
					files = append(files, r.file)
				}
			}
			if !t.agree(taintedAsked{e, false}, files) {
				tried[like] = true
				continue
			}
			for _, r := range t.inside[e] {
				if !more() {
					break
				}
				t.into(r, taintedAt[taintedPass]{p, g.Path}, files)
			}
			tried[like] = left >= 0
		}
		if left < 0 || fact.cut {
			cut = append(cut, g.Path)
		}
	}
	return t.out, cut
}

// agree reports whether every declaration of a function is among the files,
// and whether a finding can name them all.
func (t *taintedTie) agree(e taintedAsked, files []string) bool {
	sure, ok := t.sure[e]
	if !ok {
		decls := t.decls[taintedEnd{dir: e.dir, fn: e.fn}]
		sure = len(decls) > 0 && len(decls) <= taintedMost-2 &&
			!slices.ContainsFunc(decls, func(f string) bool { return !slices.Contains(files, f) })
		t.sure[e] = sure
	}
	return sure
}

// back ties up a place and what the function called before it gives back.
func (t *taintedTie) back(at taintedAt[taintedReach], back taintedAt[taintedPass], files []string) {
	r, from, start, in := at.of, back.of.from, back.file, back.of.in
	shape := r.shape.in(back.of.shape)
	var given *taintedPass
	switch from.kind {
	case taintedCall:
		return // two calls
	case taintedParam:
		i, ok := slices.BinarySearchFunc(r.from.given, from.index, func(p taintedPass, index int) int { return p.index - index })
		if !ok || r.from.given[i].request != from.reads {
			return
		}
		if from.reads {
			from.kind = r.from.given[i].from.kind
			break
		}
		given = &r.from.given[i]
		from, start, in, shape = given.from, at.file, r.in, shape.in(given.shape)
	}
	t.add(at, from, shape, start, in, files, func() []arch.Place {
		var way []arch.Place
		if given != nil {
			way = taintedLines(at.file, given.steps, given.line)
		}
		way = append(way, taintedLines(back.file, back.of.steps, back.of.line)...)
		return append(way, taintedLines(at.file, append([]int{r.from.line}, r.steps...), 0)...)
	})
}

// into ties up a place in a function and what that is given.
func (t *taintedTie) into(at taintedAt[taintedReach], p taintedAt[taintedPass], files []string) {
	r := at.of
	if r.from.reads != p.of.request {
		return
	}
	if r.from.reads { // the source is in the function called
		from := r.from
		from.kind = p.of.from.kind
		t.add(at, from, r.shape, at.file, r.in, files, func() []arch.Place {
			return append(taintedLines(p.file, nil, p.of.line), taintedLines(at.file, r.steps, 0)...)
		})
		return
	}
	t.add(at, p.of.from, r.shape.in(p.of.shape), p.file, p.of.in, files, func() []arch.Place {
		return append(taintedLines(p.file, p.of.steps, p.of.line), taintedLines(at.file, r.steps, 0)...)
	})
}

// add is a way found, unless the place has one. The way itself is only made
// for one that is.
func (t *taintedTie) add(at taintedAt[taintedReach], from taintedFrom, shape taintedShape, start, in string, called []string, way func() []arch.Place) {
	r := at.of
	p := taintedPlaces[r.place]
	spot := taintedAt[int]{r.at, at.file}
	if t.had[spot] || !slices.Contains(p.from, from.kind) || !taintedHolds(r.place, from.kind, shape) {
		return
	}
	t.had[spot] = true
	note := fmt.Sprintf(p.note, taintedSays[from.kind])
	if called != nil {
		note += taintedCallNote
	} else {
		note += taintedNote
	}
	t.out = append(t.out, taintedFound{
		hit:    rules.Hit{Kind: p.kind, Line: from.line, Symbol: in, Subject: from.name + " → " + r.call, Note: note, Grave: true},
		places: taintedPlacesOf(arch.Place{File: start, Line: from.line}, way(), arch.Place{File: at.file, Line: r.line}, called),
	})
}

// taintedHolds reports whether a value put together so does harm at a place.
func taintedHolds(place, kind string, s taintedShape) bool {
	switch place {
	case "query":
		return s.sql && s.joined
	case "address":
		return s.lead // after a server written out it is a path there
	case "shell":
		// A whole command in the settings or typed by somebody is meant to be one.
		return s.joined || kind == taintedRequest || kind == taintedBody
	}
	return true
}

func taintedLines(file string, steps []int, last int) []arch.Place {
	var out []arch.Place
	for _, l := range steps {
		out = append(out, arch.Place{File: file, Line: l})
	}
	if last > 0 {
		out = append(out, arch.Place{File: file, Line: last})
	}
	return out
}

// taintedPlacesOf is the way from the source to the place, each line once. When
// it is too long, steps in the middle are left out, but no file.
func taintedPlacesOf(start arch.Place, way []arch.Place, end arch.Place, files []string) []arch.Place {
	out := []arch.Place{start}
	for _, p := range way {
		if !slices.Contains(out, p) && p != end {
			out = append(out, p)
		}
	}
	for _, f := range files {
		if f != end.File && !slices.ContainsFunc(out, func(p arch.Place) bool { return p.File == f }) {
			out = append(out, arch.Place{File: f})
		}
	}
	for i := len(out) - 1; i > 0 && len(out) >= taintedMost; i-- {
		file := out[i].File
		n := 0
		for _, p := range out {
			if p.File == file {
				n++
			}
		}
		if n > 1 || file == end.File {
			out = slices.Delete(out, i, i+1)
		}
	}
	if end == start {
		return out
	}
	return append(out, end)
}
