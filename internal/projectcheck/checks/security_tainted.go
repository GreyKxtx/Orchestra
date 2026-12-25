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
	key    string // what it is written as in the function: two of one text are one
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
	file   string       // of the place
	line   int
	at     int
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

func taintedDone(_ *rules.Project, got []rules.Got) rules.Outcome {
	o := rules.Outcome{State: rules.StateDone}
	byFile := map[string][]taintedFound{}
	var files []string
	for _, found := range taintedWays(got) {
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
	for _, g := range got {
		if g.Fact.(*taintedFact).cut {
			o.Unseen = append(o.Unseen, g.Path)
		}
	}
	if n := len(o.Unseen); n > 0 {
		o.Partial = fmt.Sprintf("too long to follow every value in: %s", strings.Join(o.Unseen[:min(n, 5)], ", "))
	}
	return o
}

// taintedFaults are the places in one file other checks leave to this one:
// those all of whose way is in the file. Their line is that of the place, and
// not that of the source, which a finding names first.
func taintedFaults(c *codeFile) []fault {
	if c.g == nil {
		return nil
	}
	var faults []fault
	for _, found := range taintedWays([]rules.Got{{Path: c.f.Path, Fact: taintedLook(c.g)}}) {
		found.hit.Line = found.line
		faults = append(faults, fault{Hit: found.hit, at: []int{found.at}})
	}
	return faults
}

// taintedWays ties the ends up: a source and a place in one function, or in
// two of a package of which one calls the other. A place is found once.
func taintedWays(got []rules.Got) []taintedFound {
	type name struct{ dir, fn string }
	type end struct {
		name
		index int
	}
	type reach struct {
		taintedReach
		file string
	}
	type pass struct {
		taintedPass
		file string
	}
	decls := map[name][]string{} // the files a function is declared in
	inside := map[end][]reach{}  // what a function does with what it is given
	gives := map[end][]pass{}
	for _, g := range got {
		dir, fact := path.Dir(g.Path), g.Fact.(*taintedFact)
		for _, fn := range fact.decls {
			decls[name{dir, fn}] = append(decls[name{dir, fn}], g.Path)
		}
		for _, r := range fact.reaches {
			if r.from.kind == taintedParam {
				e := end{name{dir, r.in}, r.from.index}
				inside[e] = append(inside[e], reach{r, g.Path})
			}
		}
		for _, p := range fact.gives {
			e := end{name{dir, p.fn}, p.index}
			gives[e] = append(gives[e], pass{p, g.Path})
		}
	}
	// agree reports whether every declaration of a function is among the files.
	agree := func(of name, files []string) bool {
		return len(decls[of]) > 0 && !slices.ContainsFunc(decls[of], func(f string) bool { return !slices.Contains(files, f) }) &&
			len(decls[of]) <= 2
	}
	var out []taintedFound
	type spot struct {
		file string
		at   int
	}
	had := map[spot]bool{}
	add := func(r reach, from taintedFrom, shape taintedShape, start string, in string, way []arch.Place, called []string) {
		p := taintedPlaces[r.place]
		s := spot{r.file, r.at}
		if had[s] || !slices.Contains(p.from, from.kind) || !taintedHolds(r.place, from.kind, shape) {
			return
		}
		had[s] = true
		note := fmt.Sprintf(p.note, taintedSays[from.kind])
		if called != nil {
			note += taintedCallNote
		} else {
			note += taintedNote
		}
		out = append(out, taintedFound{
			hit: rules.Hit{
				Kind: p.kind, Line: from.line, Symbol: in, Subject: from.name + " → " + r.call, Note: note, Grave: true,
			},
			places: taintedPlacesOf(arch.Place{File: start, Line: from.line}, way, arch.Place{File: r.file, Line: r.line}, called),
			file:   r.file, line: r.line, at: r.at,
		})
	}
	for _, g := range got {
		dir, fact := path.Dir(g.Path), g.Fact.(*taintedFact)
		for _, r := range fact.reaches {
			at := reach{r, g.Path}
			switch r.from.kind {
			case taintedParam: // see passes
			case taintedCall:
				of := end{name{dir, r.from.callee}, r.from.index}
				all := gives[of]
				var files []string
				for _, back := range all {
					files = append(files, back.file)
				}
				if !agree(of.name, files) {
					continue
				}
				for _, back := range all {
					from, start, in := back.from, back.file, back.in
					shape := r.shape.in(back.shape)
					way := taintedLines(back.file, back.steps, back.line)
					switch {
					case from.kind == taintedCall:
						continue // two calls
					case from.kind == taintedParam:
						i := slices.IndexFunc(r.from.given, func(p taintedPass) bool { return p.index == from.index && p.request == from.reads })
						if i < 0 {
							continue
						}
						if given := r.from.given[i]; !from.reads {
							way = append(taintedLines(g.Path, given.steps, given.line), way...)
							from, start, in, shape = given.from, g.Path, r.in, shape.in(given.shape)
						} else {
							from.kind = given.from.kind
						}
					}
					way = append(way, taintedLines(g.Path, append([]int{r.from.line}, r.steps...), 0)...)
					add(at, from, shape, start, in, way, files)
				}
			default:
				add(at, r.from, r.shape, g.Path, r.in, taintedLines(g.Path, r.steps, 0), nil)
			}
		}
		for _, p := range fact.passes {
			if p.from.kind == taintedParam || p.from.kind == taintedCall {
				continue // two calls
			}
			of := end{name{dir, p.fn}, p.index}
			var files []string
			for _, r := range inside[of] {
				files = append(files, r.file)
			}
			if !agree(of.name, files) {
				continue
			}
			for _, r := range inside[of] {
				if r.from.reads != p.request {
					continue
				}
				way := append(taintedLines(g.Path, p.steps, p.line), taintedLines(r.file, r.steps, 0)...)
				if r.from.reads { // the source is in the function called
					from := r.from
					from.kind = p.from.kind
					add(r, from, r.shape, r.file, r.in, append(taintedLines(g.Path, nil, p.line), taintedLines(r.file, r.steps, 0)...), files)
					continue
				}
				add(r, p.from, r.shape.in(p.shape), g.Path, p.in, way, files)
			}
		}
	}
	return out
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
