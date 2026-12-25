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
// makes findings of them. All of that errs to seeing a route: what is said to
// be missing for certain needs more, and contracts_names_shown.go asks for it.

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
	// see. A table of handlers by names is not always one of routes.
	Opens bool
	On    contractsPart // the thing a message is sent or handled on
	Emit  bool          // it is one only when On is a channel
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
	Consts            []contractsConst
	Uses              []contractsUse
	Named             []contractsName // texts that look like a name, in no known use
	// Open: something here may answer an address, and it is not shown that all
	// it answers was read. Then no address is certain to have no route.
	Open    bool
	Rebased bool            // fetch or axios is made to go elsewhere
	Below   []contractsName // the addresses a router is put below
	Uses3rd []string        // the packages of Go that are not known to serve nothing
	Mounts  []contractsPart // what a script takes for routers of another file, by the name it has there
	Routers []string        // the names other files have the routers made here by
	Listens []contractsName // where a server of the project listens
	contractsWires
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
	facts.Open = facts.Open || contractsProxies.Match(f.Src)
	facts.Rebased = facts.Rebased || facts.Script && contractsRebases.Match(f.Src)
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
	From  []contractsAt // the constants it is made of
	Loose bool          // it is not shown that those are the ones meant
	Wire  *contractsChannel
	Page  bool // a script asks: a path alone is one of the server the page is from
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
	open          bool // not every route is shown to be known
	rebased       bool
	lower         [][]string // the paths of routes, in small letters
	channels      contractsChannels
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
	a.channels = contractsChannelsOf(p, got, files)
	unsure := false
	routes, paths, partly := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, g := range got {
		p.Checkpoint()
		facts := &files[i]
		a.open = a.open || facts.Open
		a.rebased = a.rebased || facts.Rebased
		for _, n := range facts.Below {
			text, _, _ := a.resolve(n, g.Path, facts.Script)
			switch path := contractsRoute(contractsSplit(contractsBare(text))); {
			case strings.Contains(text, contractsHole):
				unsure = true
			case contractsSaysSome(path):
				a.below = append(a.below, path)
			case len(path) > 0:
				a.deep = true
			}
		}
		for _, at := range facts.Listens {
			text, _, _ := a.resolve(at, g.Path, facts.Script)
			if port := contractsPort(text); port != "" {
				a.ports[port] = true
			}
		}
		for _, u := range facts.Uses {
			p.Checkpoint()
			s := contractsSpot{contractsUse: u, File: g.Path, Generated: facts.Generated, Page: facts.Script}
			s.Text, s.From, s.Loose = a.resolve(u.Name, g.Path, facts.Script)
			if at := a.channels.of(u.On, g.Path); at != nil {
				s.Wire = at
				if u.Form == contractsHandles {
					at.heard = true
					at.open = at.open || s.Loose || strings.ContainsAny(s.Text, contractsHole+"*")
				}
			} else if u.Emit {
				continue
			}
			a.add(s, facts.Script)
		}
		if facts.Generated {
			continue // a list of all there is calls nothing
		}
		for _, n := range facts.Named {
			p.Checkpoint()
			text, _, _ := a.resolve(n, g.Path, facts.Script)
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
	a.open = a.open || unsure && (a.loose >= 0 || a.deep) || contractsUnknown(p, got, files)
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
		a.open = a.open || s.Opens || text == "*"
		return
	}
	if !strings.HasPrefix(text, "/") || strings.Contains(text, " ") {
		// Of a host, or of a group that puts the slash: nobody can tell.
		a.open = a.open || s.Opens && strings.Contains(text, "/")
		return
	}
	a.open = a.open || !contractsPlain(contractsSplit(text))
	s.Path = contractsRoute(contractsSplit(text))
	if s.Form == contractsHandles && !script && strings.HasSuffix(text, "/") {
		s.Path = append(s.Path, "**")
	}
	switch {
	case len(s.Path) == 0:
		a.loose = max(a.loose, 0)
	case s.Path[0] == "**":
		a.open = true // it answers whatever has no route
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

// isSure reports a call of a whole address that goes to a server of the
// project: the one the page came from, or one that is seen to listen there.
func (a *contractsAll) isSure(c contractsSpot) bool {
	return c.Form == contractsFetches && c.Whole && !c.Foreign && !c.Loose && !strings.Contains(c.Text, contractsHole) && !a.rebased && (c.Local && a.ports[c.Port] || !c.Local && c.Page)
}

// isInAnotherCase reports a call that would have a route if capitals were
// nothing: to some routers they are.
func (a *contractsAll) isInAnotherCase(c contractsSpot) bool {
	call := contractsLower(c.Path)
	if a.lower == nil {
		a.lower = make([][]string, len(a.routes))
		for i, r := range a.routes {
			a.lower[i] = contractsLower(r.Path)
		}
	}
	a.project.Checkpoint()
	return slices.ContainsFunc(a.lower, func(r []string) bool { return contractsMeets(call, r) })
}

func contractsLower(segments []string) []string {
	out := make([]string, len(segments))
	for i, s := range segments {
		out[i] = strings.ToLower(s)
	}
	return out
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
