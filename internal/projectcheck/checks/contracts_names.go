package checks

import (
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The names the two sides of a contract call each other by: addresses of HTTP
// and names of messages. What a file says is collected here for the condition
// and the checks alike, and put together once every file was seen: a name is
// often a constant of another file. contracts_names_resolve.go puts names
// together, contracts_names_match.go compares them, contracts_names_said.go
// makes findings of them. All of that errs to seeing an answer.

// contractsLangs are the languages both sides are read in.
var contractsLangs = append([]string{"go"}, rules.Scripts...)

func init() { rules.RegisterCondition("sides", contractsCondition()) }

// contractsCondition holds for a project with a name on each side, of one
// kind.
func contractsCondition() rules.Condition {
	return rules.Condition{Langs: contractsLangs, Collect: contractsCollect, Holds: func(p *rules.Project, got []rules.Got) bool {
		return contractsOf(p, got).both()
	}}
}

// contractsPart is a piece of a name: words, a constant, or neither for what
// only the running program knows.
type contractsPart struct {
	Lit, Ref string
	Pkg      string // the package of a constant of Go, by its import path
	From     string // the module a script imports it from
	Here     bool   // it is made in this file, and nothing else there has its name
}

type contractsName []contractsPart

type contractsForm int

const (
	contractsHandles contractsForm = iota // an address or a message, as the name says
	contractsHears                        // a message: a word is compared with it
	contractsRoutes                       // an address: get("/x", handler)
	contractsCalls                        // an address
	contractsSends                        // a message
)

// contractsUse is a name in use on one of the sides.
type contractsUse struct {
	Form   contractsForm
	Name   contractsName
	Line   int
	Symbol string
	Web    bool // a router of addresses has it: a name with a host is one, too
}

// contractsStart is a comparison with the start of a message. The start stays
// among the names in no known use, too: something with it may be sent.
func contractsStart(name contractsName, line int) contractsUse {
	return contractsUse{Form: contractsHears, Name: append(name, contractsPart{}), Line: line}
}

type contractsConst struct {
	Name  string
	Value contractsName
	Line  int
	Local bool // of a function: no other file has it
}

// contractsFacts is what one file says.
type contractsFacts struct {
	Script, Generated bool
	Serves            bool // a name in it may be a route: it is of Go, or has a route or a router
	Consts            []contractsConst
	Uses              []contractsUse
	Named             []contractsName // texts that look like a name, in no known use
	Handed            []contractsName // constants handed on: one that is an address is a name, too
	Below             []contractsName // the addresses a router is put below
	Under             []contractsName // those below which all is answered
	Drives            bool            // it drives a browser
}

func contractsCollect(f *rules.File) any {
	if f.Test || contractsStandIn.MatchString(f.Path) {
		return nil
	}
	facts := contractsFacts{Script: f.Language != "go", Generated: f.Generated}
	if facts.Script {
		contractsReadScript(f, &facts)
	} else {
		facts.Serves = true
		contractsReadGo(f, &facts)
	}
	return facts
}

// contractsStandIn is a file of what stands in for a side in the tests.
var contractsStandIn = regexp.MustCompile(`(?i)(?:^|/)testing/`)

const contractsHole = "\x00"

var (
	contractsMessage  = regexp.MustCompile(`^\$?[A-Za-z][\w$-]*(?:[./:][\w$-]+)+$`)
	contractsFile     = regexp.MustCompile(`(?i)\.(?:md|txt|json|ya?ml|toml|go|[cm]?[jt]sx?|html?|css|svg|png|jpe?g|pdf|csv|xml|sql|py|rs|sh|exe|zip)$`)
	contractsStem     = regexp.MustCompile(`^\$?[A-Za-z][\w$-]*[./:][^\x00]*\x00`) // a name that starts so
	contractsTail     = regexp.MustCompile(`^\x00[./:][\w$-]+$`)                   // one that ends so
	contractsVerb     = regexp.MustCompile(`^[A-Z]+ +`)
	contractsRelative = regexp.MustCompile(`^[\w-]+(?:/|$)`)
)

// contractsSpot is a name put together, at its place.
type contractsSpot struct {
	contractsUse
	File      string
	Generated bool
	Text      string // with contractsHole for what is not known
	contractsTarget
	From   []contractsAt // the constants it is made of, of other files
	Script bool
	Drives bool
	Near   bool // a route differs from it in capitals alone
}

// contractsNamed is an address in no known use, and the file that may serve it
// there, "" when there are several.
type contractsNamed struct {
	path   []string
	file   string
	serves bool
}

// contractsAll is what the two sides say.
type contractsAll struct {
	contractsConsts
	project *rules.Project

	routes, calls []contractsSpot  // addresses
	handled, sent []contractsSpot  // messages
	handles       map[string]bool  // the texts of handled
	named         []contractsNamed // addresses in no known use
	words         map[string]bool  // messages in no known use
	sentUnread    int              // messages with a name nobody knows
	sentWords     int              // and with one that is no name of a message
	handledPartly []string         // starts and ends of messages, with contractsHole
	namedPartly   []string
	lower         [][]string // the paths of routes, in small letters
	below         [][]string // the addresses a router is put below
	under         [][]string // those below which all is answered
	loose         int        // the most parameters a route is, that is nothing else: 0 for the top of a router, -1 when there is none
	deep          bool       // a router is put below a parameter
}

func contractsOf(p *rules.Project, got []rules.Got) *contractsAll {
	a := &contractsAll{project: p, handles: map[string]bool{}, words: map[string]bool{}, loose: -1}
	files := make([]contractsFacts, len(got))
	for i, g := range got {
		files[i] = g.Fact.(contractsFacts)
	}
	a.contractsConsts = contractsConstsOf(p, got, files)
	// The constants a use that was read is made of.
	read := map[contractsAt]bool{}
	resolve := func(n contractsName, i int) (string, []contractsAt) {
		p.Checkpoint()
		text, from := a.resolve(n, got[i].Path, files[i].Script)
		for _, at := range from {
			read[at] = true
		}
		return text, from
	}
	for i, g := range got {
		facts := &files[i]
		for _, n := range facts.Below {
			text, _ := resolve(n, i)
			switch path := contractsRoute(contractsSplit(contractsBare(text))); {
			case strings.Contains(text, contractsHole):
			case contractsSaysSome(path):
				a.below = append(a.below, path)
			case len(path) > 0:
				a.deep = true
			}
		}
		for _, n := range facts.Under {
			text, _ := resolve(n, i)
			if path := contractsRoute(contractsSplit(contractsBare(text))); contractsSaysSome(path) && !strings.Contains(text, contractsHole) {
				a.under = append(a.under, append(path, "**"))
			}
		}
		for _, u := range facts.Uses {
			s := contractsSpot{contractsUse: u, File: g.Path, Generated: facts.Generated, Script: facts.Script, Drives: facts.Drives}
			s.Text, s.From = resolve(u.Name, i)
			s.From = contractsElsewhere(s.From, g.Path)
			a.add(s, facts.Script)
		}
	}
	names := contractsNames{a: a, at: map[string]int{}, partly: map[string]bool{}}
	for i, g := range got {
		facts := &files[i]
		if facts.Generated {
			continue // a list of all there is calls nothing
		}
		for _, n := range facts.Named {
			p.Checkpoint()
			text, _ := a.resolve(n, g.Path, facts.Script)
			names.add(text, g.Path, facts.Serves)
		}
		for _, n := range facts.Handed {
			p.Checkpoint()
			text, _ := a.resolve(n, g.Path, facts.Script)
			names.address(text, g.Path, facts.Serves)
		}
		// A constant that is in nothing that was read is in something that was
		// not.
		for _, c := range facts.Consts {
			if p.Checkpoint(); !read[contractsAt{File: g.Path, Line: c.Line}] {
				text, _ := a.resolve(c.Value, g.Path, facts.Script)
				names.address(text, g.Path, facts.Serves)
			}
		}
	}
	// The same route twice is one to look through.
	routes, kept := map[string]bool{}, a.routes[:0]
	for _, r := range a.routes {
		if key := r.File + " " + strings.Join(r.Path, "/"); !routes[key] {
			routes[key] = true
			kept = append(kept, r)
		}
	}
	a.routes = kept
	return a
}

// contractsNames takes in the texts that look like a name, each once.
type contractsNames struct {
	a      *contractsAll
	at     map[string]int // the addresses in a.named
	partly map[string]bool
}

func (n *contractsNames) add(text, file string, serves bool) {
	if contractsMessage.MatchString(text) {
		n.a.words[text] = true
		return
	}
	stem := text
	if n.isStart(text) {
		stem += contractsHole // "chat." is there for what comes after
	}
	if contractsStem.MatchString(stem) && !n.partly[stem] {
		n.partly[stem] = true
		n.a.namedPartly = append(n.a.namedPartly, stem)
	}
	n.address(text, file, serves)
}

func (n *contractsNames) isStart(text string) bool {
	return len(text) > 1 && strings.ContainsAny(text[len(text)-1:], "/.:")
}

func (n *contractsNames) address(text, file string, serves bool) {
	below := n.isStart(text)
	if below {
		text += contractsHole
	}
	t := contractsAddress(text)
	if len(t.Path) == 0 || t.Foreign {
		return
	}
	path := contractsRoute(t.Path)
	if below && path[len(path)-1] == "{}" {
		path[len(path)-1] = "**"
	}
	key := strings.Join(path, "/")
	at, had := n.at[key]
	if !had {
		at = len(n.a.named)
		n.at[key] = at
		n.a.named = append(n.a.named, contractsNamed{path: path})
	}
	switch one := &n.a.named[at]; {
	case !serves:
	case !one.serves:
		one.file, one.serves = file, true
	case one.file != file:
		one.file = ""
	}
}

// add puts a name among those of its kind.
func (a *contractsAll) add(s contractsSpot, script bool) {
	switch s.Form {
	case contractsHandles, contractsHears, contractsRoutes:
		a.addHandler(s, script)
	case contractsCalls:
		s.contractsTarget = contractsAddress(s.Text)
		if len(s.Path) == 0 && contractsRelative.MatchString(s.Text) && !strings.Contains(s.Text, ":") {
			s.Path, s.Beside = contractsSplit(contractsBare(s.Text)), true
		}
		a.calls = append(a.calls, s)
	case contractsSends:
		s.Whole = !strings.Contains(s.Text, contractsHole)
		switch {
		case contractsMessage.MatchString(strings.ReplaceAll(s.Text, contractsHole, "x")) && !strings.HasPrefix(s.Text, contractsHole) && !contractsFile.MatchString(s.Text):
			a.sent = append(a.sent, s)
		case !s.Whole:
			a.sentUnread++
		default:
			a.sentWords++
		}
	}
}

func (a *contractsAll) addHandler(s contractsSpot, script bool) {
	if s.Form == contractsHandles || s.Form == contractsHears {
		if contractsStem.MatchString(s.Text) || contractsTail.MatchString(s.Text) {
			a.handledPartly = append(a.handledPartly, s.Text)
		}
		if contractsMessage.MatchString(s.Text) && !(s.Web && contractsLikeHost(s.Text)) {
			if !contractsFile.MatchString(s.Text) {
				a.handled = append(a.handled, s)
				a.handles[s.Text] = true
			}
			return
		}
	}
	if s.Form == contractsHears {
		return // a command, or what a person typed
	}
	text := contractsVerb.ReplaceAllString(s.Text, "")
	if at := strings.Index(text, "/"); at > 0 && (s.Web || strings.HasPrefix(text, contractsHole)) {
		text = text[at:]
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
		a.loose = max(a.loose, 0)
	case s.Path[0] == "**": // it answers whatever has no route, as the page of an application
	default:
		if !contractsSaysSome(s.Path) {
			a.loose = max(a.loose, len(s.Path))
		}
		a.routes = append(a.routes, s)
	}
}

func (a *contractsAll) both() bool { return a.addresses() || a.messages() }

func (a *contractsAll) addresses() bool {
	if len(a.routes) == 0 {
		return false
	}
	for _, c := range a.calls {
		if !c.Foreign && !c.Beside && contractsSaysSome(c.Path) {
			return true
		}
	}
	return false
}

func (a *contractsAll) messages() bool { return len(a.handled) > 0 && len(a.sent) > 0 }

// own are the namespaces of the project's own messages: something in them is
// both sent and handled. To listen to another program is to have a handler,
// too.
func (a *contractsAll) own() map[string]bool {
	own := map[string]bool{}
	for _, s := range a.sent {
		if a.handles[s.Text] {
			own[contractsNamespace(s.Text)] = true
		}
	}
	return own
}

// isHandled reports whether something handles a message, or one it may be.
func (a *contractsAll) isHandled(s contractsSpot) bool {
	if s.Whole {
		return a.handles[s.Text]
	}
	a.project.Checkpoint()
	for name := range a.handles {
		if contractsGlob(s.Text, name) {
			return true
		}
	}
	return false
}

// inAnotherCase is the route a call would have if capitals were nothing: to
// some routers they are.
func (a *contractsAll) inAnotherCase(c contractsSpot) *contractsSpot {
	call := contractsLower(c.Path)
	if a.lower == nil {
		a.lower = make([][]string, len(a.routes))
		for i, r := range a.routes {
			a.lower[i] = contractsLower(r.Path)
		}
	}
	a.project.Checkpoint()
	if i := slices.IndexFunc(a.lower, func(r []string) bool { return contractsMeets(call, r) }); i >= 0 {
		return &a.routes[i]
	}
	return nil
}

func contractsLower(segments []string) []string {
	out := make([]string, len(segments))
	for i, s := range segments {
		out[i] = strings.ToLower(s)
	}
	return out
}

// isUnder reports a call below an address where all is answered.
func (a *contractsAll) isUnder(c contractsSpot) bool {
	return slices.ContainsFunc(a.under, func(at []string) bool { return contractsMatch(c.Path, at) })
}

// isAnswered reports whether there is a route for a call.
func (a *contractsAll) isAnswered(c contractsSpot) bool {
	a.project.Checkpoint()
	for i := range a.routes {
		if contractsMeets(c.Path, a.routes[i].Path) {
			return true
		}
	}
	// The top of a router, and what is a parameter alone, are below an address
	// that is written elsewhere.
	for k := 0; k < len(c.Path) && a.loose >= 0 && (a.deep || k <= a.loose); k++ {
		for _, at := range a.below {
			if contractsMeets(c.Path[:len(c.Path)-k], at) {
				return true
			}
		}
	}
	return false
}
