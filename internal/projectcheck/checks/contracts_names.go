package checks

import (
	"regexp"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The names the two sides of a contract call each other by: addresses of HTTP
// and names of messages. What a file says is collected here for the condition
// and the checks alike, and put together once every file was seen: a name is
// often a constant of another file. contracts_names_resolve.go puts names
// together, contracts_names_match.go compares them, contracts_names_said.go
// makes findings of them.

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
	// OpensMessages is the same of messages.
	OpensMessages bool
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
	// Open: routes come in here in a way that is not read — a table, a mount,
	// a proxy, a decorator, a framework nobody knows. Then no address is
	// certain to have no route. OpenMessages is the same of messages.
	Open, OpenMessages bool
	Rest               bool            // something answers whatever has no route
	Below              []contractsName // the addresses a router is put below
	Hands              []string        // the Go packages a router is handed to
	Listens            []contractsName // where a server of the project listens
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
	if !facts.Open && !facts.OpenMessages && !facts.Rest && len(facts.Consts)+len(facts.Uses)+len(facts.Named)+len(facts.Below)+len(facts.Hands)+len(facts.Listens) == 0 {
		return nil
	}
	return facts
}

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
	From []contractsAt // the constants it is made of
}

// contractsAll is what the two sides say.
type contractsAll struct {
	contractsConsts
	project *rules.Project

	routes, calls []contractsSpot // addresses
	handled, sent []contractsSpot // messages
	handles       map[string]bool // the texts of handled
	named         [][]string      // paths in no known use
	words         map[string]bool // messages in no known use
	handledPartly []string        // starts and ends of messages, with contractsHole
	namedPartly   []string
	open, rest    bool            // some routes are not known; one handles all the rest
	openMessages  bool            // some handlers of messages are not known
	ports         map[string]bool // where the project listens
	below         [][]string      // the addresses a router is put below
	loose         int             // the most parameters a route is, that is nothing else: 0 for the top of a router, -1 when there is none
	deep          bool            // a router is put below a parameter
}

func contractsOf(p *rules.Project, got []rules.Got) *contractsAll {
	a := &contractsAll{project: p, handles: map[string]bool{}, words: map[string]bool{}, ports: map[string]bool{}, loose: -1}
	files := make([]contractsFacts, len(got))
	for i, g := range got {
		files[i] = g.Fact.(contractsFacts)
	}
	a.contractsConsts = contractsConstsOf(p, got, files)
	hands, unsure := map[string]bool{}, false
	routes, paths, partly := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, g := range got {
		p.Checkpoint()
		facts := &files[i]
		a.open = a.open || facts.Open
		for _, pkg := range facts.Hands {
			hands[pkg] = true
		}
		for _, n := range facts.Below {
			text, _ := a.resolve(n, g.Path, facts.Script)
			switch path := contractsRoute(contractsSplit(contractsBare(text))); {
			case strings.Contains(text, contractsHole):
				unsure = true
			case contractsSaysSome(path):
				a.below = append(a.below, path)
			case len(path) > 0:
				a.deep = true
			}
		}
		a.openMessages, a.rest = a.openMessages || facts.OpenMessages, a.rest || facts.Rest
		for _, at := range facts.Listens {
			text, _ := a.resolve(at, g.Path, facts.Script)
			if port := contractsPort(text); port != "" {
				a.ports[port] = true
			}
		}
		for _, u := range facts.Uses {
			p.Checkpoint()
			s := contractsSpot{contractsUse: u, File: g.Path, Generated: facts.Generated}
			s.Text, s.From = a.resolve(u.Name, g.Path, facts.Script)
			a.add(s, facts.Script)
		}
		if facts.Generated {
			continue // a list of all there is calls nothing
		}
		for _, n := range facts.Named {
			p.Checkpoint()
			text, _ := a.resolve(n, g.Path, facts.Script)
			if contractsMessage.MatchString(text) {
				a.words[text] = true
				continue
			}
			below := len(text) > 1 && strings.ContainsAny(text[len(text)-1:], "/.:")
			if below {
				text += contractsHole // "/users/" and "chat." are there for what comes after
			}
			if contractsStem.MatchString(text) && !partly[text] {
				partly[text] = true
				a.namedPartly = append(a.namedPartly, text)
			}
			if t := contractsAddress(text); len(t.Path) > 0 && !t.Foreign {
				path := contractsRoute(t.Path)
				if below && path[len(path)-1] == "{}" {
					path[len(path)-1] = "**"
				}
				if key := strings.Join(path, "/"); !paths[key] {
					paths[key] = true
					a.named = append(a.named, path)
				}
			}
		}
	}
	// The top of a router that is put nobody knows where.
	a.open = a.open || unsure && (a.loose >= 0 || a.deep) || contractsHandsOut(p, hands)
	// The same route twice is one to look through.
	kept := a.routes[:0]
	for _, r := range a.routes {
		if key := r.File + " " + strings.Join(r.Path, "/"); !routes[key] {
			routes[key] = true
			kept = append(kept, r)
		}
	}
	a.routes = kept
	return a
}

// add puts a name among those of its kind.
func (a *contractsAll) add(s contractsSpot, script bool) {
	switch s.Form {
	case contractsHandles, contractsRoutes:
		a.addHandler(s, script)
	case contractsFetches, contractsAsks:
		s.contractsTarget = contractsAddress(s.Text)
		if len(s.Path) == 0 && contractsRelative.MatchString(s.Text) && !strings.Contains(s.Text, ":") {
			s.Path, s.Beside = contractsSplit(contractsBare(s.Text)), true
		}
		if len(s.Path) > 0 || strings.HasPrefix(s.Text, contractsHole) {
			a.calls = append(a.calls, s)
		}
	case contractsSends:
		if contractsMessage.MatchString(strings.ReplaceAll(s.Text, contractsHole, "x")) && !strings.HasPrefix(s.Text, contractsHole) && !contractsFile.MatchString(s.Text) {
			s.Whole = !strings.Contains(s.Text, contractsHole)
			a.sent = append(a.sent, s)
		}
	}
}

func (a *contractsAll) addHandler(s contractsSpot, script bool) {
	if s.Form == contractsHandles {
		if contractsStem.MatchString(s.Text) || contractsTail.MatchString(s.Text) {
			a.handledPartly = append(a.handledPartly, s.Text)
		}
		if contractsMessage.MatchString(s.Text) && !(s.Opens && contractsLikeHost(s.Text)) {
			if !contractsFile.MatchString(s.Text) {
				a.handled = append(a.handled, s)
				a.handles[s.Text] = true
			}
			return
		}
	}
	text := contractsVerb.ReplaceAllString(s.Text, "")
	if at := strings.Index(text, "/"); at > 0 && strings.HasPrefix(text, contractsHole) {
		text = text[at:]
	}
	if text == contractsHole || script && text == "*" {
		a.openMessages = a.openMessages || s.OpensMessages
		a.open = a.open || s.Opens
		a.rest = a.rest || text == "*"
		return
	}
	if !strings.HasPrefix(text, "/") || strings.Contains(text, " ") {
		// Of a host, or of a group that puts the slash: nobody can tell.
		a.open = a.open || s.Opens && strings.Contains(text, "/")
		return
	}
	if strings.Contains(text, contractsHole) && (s.Opens || s.Form == contractsRoutes) {
		a.open = true // a part of it may be any number of routes
	}
	s.Path = contractsRoute(contractsSplit(text))
	if s.Form == contractsHandles && !script && strings.HasSuffix(text, "/") {
		s.Path = append(s.Path, "**")
	}
	switch {
	case len(s.Path) == 0:
		a.loose = max(a.loose, 0)
	case s.Path[0] == "**":
		a.rest = true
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
