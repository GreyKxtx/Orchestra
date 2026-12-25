package checks

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The names the two sides of a contract call each other by: addresses of HTTP
// and names of messages. What a file says is collected here for the condition
// and the checks alike, and put together once every file was seen: a name is
// often a constant of another file.

// contractsLangs are the languages both sides are read in.
var contractsLangs = append([]string{"go"}, rules.Scripts...)

func init() { rules.RegisterCondition("sides", contractsCondition()) }

// contractsCondition holds for a project with a name on each side, of one
// kind.
func contractsCondition() rules.Condition {
	return rules.Condition{Langs: contractsLangs, Collect: contractsCollect, Holds: func(_ *rules.Project, got []rules.Got) bool {
		return contractsOf(got).both()
	}}
}

// contractsPart is a piece of a name: words, a constant (of a package, in Go,
// by its import path), or neither for what only the running program knows.
type contractsPart struct{ Lit, Pkg, Ref string }

type contractsName []contractsPart

type contractsForm int

const (
	contractsHandles contractsForm = iota // an address or a message, as the name says
	contractsRoutes                       // an address: get("/x", handler)
	contractsFetches                      // an address, called for certain at the server of the page or at the one named
	contractsAsks                         // an address, by a client that may have a server of its own
	contractsSends                        // a message
)

// contractsUse is a name in use on one of the sides.
type contractsUse struct {
	Form   contractsForm
	Name   contractsName
	Line   int
	Symbol string
	// Opens: when nobody can tell the name, the server has routes nobody can
	// see. Of most calls with a variable first one cannot even say that.
	Opens bool
}

type contractsConst struct {
	Name  string
	Value contractsName
	Line  int
}

// contractsFacts is what one file says.
type contractsFacts struct {
	Script, Generated bool
	Consts            []contractsConst
	Uses              []contractsUse
	Named             []contractsName // texts that look like a name, in no known use
	Open              bool            // it handles addresses nobody can read off the source
}

func contractsCollect(f *rules.File) any {
	if f.Test {
		return nil
	}
	facts := contractsFacts{Script: f.Language != "go", Generated: f.Generated}
	if facts.Script {
		contractsReadScript(f, &facts)
	} else {
		contractsReadGo(f, &facts)
	}
	if !facts.Open && len(facts.Consts)+len(facts.Uses)+len(facts.Named) == 0 {
		return nil
	}
	return facts
}

const contractsHole = "\x00"

var (
	contractsMessage = regexp.MustCompile(`^\$?[A-Za-z][\w$-]*(?:[./:][\w$-]+)+$`)
	contractsBundle  = regexp.MustCompile(`\.(?:min|bundle)\.`)
	contractsFile    = regexp.MustCompile(`(?i)\.(?:md|txt|json|ya?ml|toml|go|[cm]?[jt]sx?|html?|css|svg|png|jpe?g|pdf|csv|xml|sql|py|rs|sh|exe|zip)$`)
	contractsStem    = regexp.MustCompile(`^\$?[A-Za-z][\w$-]*[./:][^\x00]*\x00`) // a name that starts so
	contractsTail    = regexp.MustCompile(`^\x00[./:][\w$-]+$`)                   // one that ends so
	contractsVerb    = regexp.MustCompile(`^[A-Z]+ +`)
	contractsHost    = regexp.MustCompile(`^(?:https?|wss?)://([^/]*)`)
	contractsHere    = regexp.MustCompile(`^(?:localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1\])(?::.*)?$`)
)

// contractsSpot is a name put together, at its place.
type contractsSpot struct {
	contractsUse
	File      string
	Generated bool
	Text      string // with contractsHole for what is not known
	Path      []string
	Whole     bool         // all of the address is known, up to its parameters
	Foreign   bool         // at a server that is named and is not this project
	From      []arch.Place // the constants of other files it is made of
}

// contractsAll is what the two sides say.
type contractsAll struct {
	routes, calls []contractsSpot // addresses
	handled, sent []contractsSpot // messages
	named         [][]string      // paths in no known use
	words         map[string]bool // messages in no known use
	handledPartly []string        // starts and ends of messages, with contractsHole
	namedPartly   []string
	open, rest    bool // some routes are not known; one handles all the rest
	consts        map[string][]contractsDef
}

type contractsDef struct {
	contractsConst
	file  string
	facts *contractsFacts
}

func contractsOf(got []rules.Got) *contractsAll {
	a := &contractsAll{words: map[string]bool{}, consts: map[string][]contractsDef{}}
	files := make([]contractsFacts, len(got))
	for i, g := range got {
		files[i] = g.Fact.(contractsFacts)
		for _, c := range files[i].Consts {
			a.consts[c.Name] = append(a.consts[c.Name], contractsDef{c, g.Path, &files[i]})
		}
	}
	for i, g := range got {
		facts := &files[i]
		a.open = a.open || facts.Open
		for _, u := range facts.Uses {
			s := contractsSpot{contractsUse: u, File: g.Path, Generated: facts.Generated}
			s.Text, s.From = a.resolve(u.Name, g.Path, facts, 0)
			a.add(s, facts.Script)
		}
		if facts.Generated {
			continue // a list of all there is calls nothing
		}
		for _, n := range facts.Named {
			text, _ := a.resolve(n, g.Path, facts, 0)
			if contractsMessage.MatchString(text) {
				a.words[text] = true
				continue
			}
			if len(text) > 1 && strings.ContainsAny(text[len(text)-1:], "/.:") {
				text += contractsHole // "/users/" and "chat." are there for what comes after
			}
			if contractsStem.MatchString(text) {
				a.namedPartly = append(a.namedPartly, text)
			}
			if p, _, foreign := contractsAddress(text); len(p) > 0 && !foreign {
				a.named = append(a.named, contractsRoute(p))
			}
		}
	}
	return a
}

// add puts a name among those of its kind.
func (a *contractsAll) add(s contractsSpot, script bool) {
	switch s.Form {
	case contractsHandles, contractsRoutes:
		if s.Form == contractsHandles && (contractsStem.MatchString(s.Text) || contractsTail.MatchString(s.Text)) {
			a.handledPartly = append(a.handledPartly, s.Text)
		}
		if s.Form == contractsHandles && contractsMessage.MatchString(s.Text) {
			if contractsFile.MatchString(s.Text) {
				return
			}
			a.handled = append(a.handled, s)
			return
		}
		text := contractsVerb.ReplaceAllString(s.Text, "")
		if at := strings.Index(text, "/"); at > 0 && strings.HasPrefix(text, contractsHole) {
			text = text[at:]
		}
		if text == contractsHole || script && text == "*" {
			a.open = a.open || s.Opens
			a.rest = a.rest || text == "*"
			return
		}
		if !strings.HasPrefix(text, "/") || strings.Contains(text, " ") {
			return
		}
		s.Path = contractsRoute(contractsSplit(text))
		if s.Form == contractsHandles && !script && strings.HasSuffix(text, "/") {
			s.Path = append(s.Path, "**")
		}
		switch {
		case len(s.Path) == 0:
		case s.Path[0] == "**":
			a.rest = true
		default:
			a.routes = append(a.routes, s)
		}
	case contractsFetches, contractsAsks:
		s.Path, s.Whole, s.Foreign = contractsAddress(s.Text)
		if len(s.Path) > 0 || s.Foreign || s.Text == contractsHole {
			a.calls = append(a.calls, s)
		}
	case contractsSends:
		if contractsMessage.MatchString(strings.ReplaceAll(s.Text, contractsHole, "x")) && !strings.HasPrefix(s.Text, contractsHole) && !contractsFile.MatchString(s.Text) {
			s.Whole = !strings.Contains(s.Text, contractsHole)
			a.sent = append(a.sent, s)
		}
	}
}

func (a *contractsAll) both() bool { return a.addresses() || a.messages() }

func (a *contractsAll) addresses() bool {
	return len(a.routes) > 0 && slices.ContainsFunc(a.calls, func(c contractsSpot) bool { return !c.Foreign && contractsSaysSome(c.Path) })
}

func (a *contractsAll) messages() bool { return len(a.handled) > 0 && len(a.sent) > 0 }

// resolve puts a name together, and says which constants of other files it
// took.
func (a *contractsAll) resolve(n contractsName, file string, in *contractsFacts, depth int) (text string, from []arch.Place) {
	var b strings.Builder
	for _, p := range n {
		if p.Ref == "" {
			if p.Lit == "" {
				b.WriteString(contractsHole)
			}
			b.WriteString(p.Lit)
			continue
		}
		said, at := a.constant(p, file, in, depth)
		b.WriteString(said)
		from = append(from, at...)
	}
	text = b.String()
	for strings.Contains(text, contractsHole+contractsHole) {
		text = strings.ReplaceAll(text, contractsHole+contractsHole, contractsHole)
	}
	return text, from
}

// constant is what a constant says. When there are several it may be, and
// they differ, nobody knows.
func (a *contractsAll) constant(p contractsPart, file string, in *contractsFacts, depth int) (text string, from []arch.Place) {
	if depth > 5 {
		return contractsHole, nil
	}
	var defs, own []contractsDef
	for _, d := range a.consts[p.Ref] {
		switch {
		case d.facts.Script != in.Script:
		case in.Script:
			defs = append(defs, d)
			if d.file == file {
				own = append(own, d)
			}
		case p.Pkg == "" && path.Dir(d.file) == path.Dir(file), p.Pkg != "" && strings.HasSuffix("/"+p.Pkg, "/"+path.Dir(d.file)):
			defs = append(defs, d)
		}
	}
	if len(own) > 0 {
		defs = own
	}
	for i, d := range defs {
		said, at := a.resolve(d.Value, d.file, d.facts, depth+1)
		if i > 0 && said != text {
			return contractsHole, nil
		}
		if i == 0 {
			text, from = said, at
			if d.file != file {
				from = append([]arch.Place{{File: d.file, Line: d.Line}}, from...)
			}
		}
	}
	if text == "" {
		return contractsHole, nil
	}
	return text, from
}

// contractsAddress reads the address a client calls. whole: its start is
// known, and it is at the server the page came from or at one on this
// computer.
func contractsAddress(text string) (segments []string, whole, foreign bool) {
	whole = strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "//")
	if m := contractsHost.FindStringSubmatch(text); m != nil {
		text = text[len(m[0]):]
		switch {
		case contractsHere.MatchString(m[1]):
			whole = true
		case !strings.Contains(m[1], contractsHole):
			return nil, false, true
		}
	} else if !whole {
		at := strings.Index(text, "/")
		if at < 0 || !strings.HasPrefix(text, contractsHole) {
			return nil, false, false
		}
		text = text[at:]
	}
	if at := strings.IndexAny(text, "?#"); at >= 0 {
		text = text[:at]
	}
	return contractsSplit(text), whole, false
}

func contractsSplit(text string) []string {
	return slices.DeleteFunc(strings.Split(text, "/"), func(s string) bool { return s == "" })
}

// contractsRoute writes the parameters of every router in one way: "{}" for
// one segment, "**" for all that follow.
func contractsRoute(segments []string) []string {
	out := make([]string, 0, len(segments))
	for _, s := range segments {
		switch {
		case s == "{$}":
		case strings.HasPrefix(s, "*"), strings.HasSuffix(s, "...}"), strings.HasPrefix(s, "[..."), strings.HasPrefix(s, "[[..."),
			strings.HasPrefix(s, ":") && strings.ContainsAny(s[len(s)-1:], "*?"):
			return append(out, "**")
		case strings.HasPrefix(s, ":"), strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}"), strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"),
			strings.Contains(s, contractsHole):
			out = append(out, "{}")
		default:
			out = append(out, s)
		}
	}
	return out
}

// contractsMeets reports whether a call may be to a route. A prefix one of
// them has and the other not is no difference: a router is mounted somewhere,
// and a client has a base.
func contractsMeets(call, route []string) bool {
	if contractsMatch(call, route) {
		return true
	}
	for i := 1; i < len(call); i++ {
		if contractsSaysSome(call[i:]) && contractsSaysSome(route) && contractsMatch(call[i:], route) {
			return true
		}
	}
	for i := 1; i < len(route); i++ {
		if contractsSaysSome(route[i:]) && contractsSaysSome(call) && contractsMatch(call, route[i:]) {
			return true
		}
	}
	return false
}

func contractsMatch(call, route []string) bool {
	if len(route) > 0 && route[0] == "**" {
		return true
	}
	if len(call) == 0 || len(route) == 0 {
		return len(call) == len(route)
	}
	before, after, unknown := strings.Cut(call[0], contractsHole)
	switch {
	case route[0] == "{}", call[0] == route[0]:
	case !unknown, !strings.HasPrefix(route[0], before), !strings.HasSuffix(route[0], after[strings.LastIndex(after, contractsHole)+1:]):
		return false
	}
	// What is put at the end may be more than one segment.
	return unknown && len(call) == 1 && strings.HasSuffix(call[0], contractsHole) || contractsMatch(call[1:], route[1:])
}

// contractsSaysSome reports a path with something of its own in it.
func contractsSaysSome(segments []string) bool {
	return slices.ContainsFunc(segments, func(s string) bool { return strings.Trim(s, contractsHole) != "" && s != "{}" && s != "**" })
}

// contractsNamespace is the start of a message, with what sets it apart:
// workspace.open and workspace/symbol are of two protocols.
func contractsNamespace(message string) string { return message[:strings.IndexAny(message, "./:")+1] }

// own are the namespaces of the project's own messages: something in them is
// both sent and handled. To listen to another program is to have a handler,
// too.
func (a *contractsAll) own() map[string]bool {
	handled, own := map[string]bool{}, map[string]bool{}
	for _, h := range a.handled {
		handled[h.Text] = true
	}
	for _, s := range a.sent {
		if handled[s.Text] {
			own[contractsNamespace(s.Text)] = true
		}
	}
	return own
}

// contractsAny reports whether one of the names known in part may be name.
func contractsAny(partly []string, name string) bool {
	return slices.ContainsFunc(partly, func(p string) bool { return contractsGlob(p, name) })
}

// contractsShown is a name as a person reads it.
func contractsShown(text string) string { return strings.ReplaceAll(text, contractsHole, "…") }

// contractsFindings makes the hits of spots findings: those of a file at once,
// each with the files of the constants its name is made of.
func contractsFindings(sub string, spots []contractsSpot, hit func(contractsSpot) (rules.Hit, bool)) (out []arch.Finding) {
	type key struct{ file, subject string }
	had := map[key]bool{}
	hits, from := map[string][]rules.Hit{}, map[key][]arch.Place{}
	var files []string
	for _, s := range spots {
		h, ok := hit(s)
		k := key{s.File, h.Subject}
		if !ok || had[k] {
			continue // one word for a name and a file is enough
		}
		had[k] = true
		h.Line, h.Symbol = s.Line, s.Symbol
		if hits[s.File] == nil {
			files = append(files, s.File)
		}
		hits[s.File], from[k] = append(hits[s.File], h), s.From
	}
	for _, file := range files {
		for _, f := range rules.FindingsOf(sub, file, hits[file]) {
			f.Places = append(f.Places, from[key{file, f.Subject}]...)
			out = append(out, f)
		}
	}
	return out
}

// contractsCouldHold reports a file that could have the other side of a name,
// or the constant it is made of. A bundle has neither: it is made of files
// that are here, or of somebody else's.
func contractsCouldHold(_ arch.Finding, u rules.Unseen) bool {
	return !rules.IsTestFile(u.Path) && contractsMayServe(u.Language) && !contractsBundle.MatchString(path.Base(u.Path))
}

// contractsMayServe reports a language a server or a client can be in.
func contractsMayServe(language string) bool {
	return language != "" && language != "html" && language != "css"
}

// contractsLongest is the longest of the words of a path that are its own.
func contractsLongest(segments []string) (word string) {
	for _, s := range segments {
		if s != "{}" && s != "**" && !strings.Contains(s, contractsHole) && len(s) > len(word) {
			word = s
		}
	}
	return word
}

var contractsOneSided = rules.Outcome{State: rules.StateNotApplicable, Why: "there are no two sides that call each other by name"}

// contractsGlob reports whether a message put together in part may be name.
func contractsGlob(text, name string) bool {
	parts := strings.Split(text, contractsHole)
	if len(parts) == 1 {
		return text == name
	}
	rest, ok := strings.CutPrefix(name, parts[0])
	return ok && strings.HasSuffix(rest, parts[len(parts)-1])
}
