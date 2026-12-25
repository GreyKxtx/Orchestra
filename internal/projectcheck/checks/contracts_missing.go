package checks

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{Sub: "contracts.missing", Rev: 1, Langs: contractsLangs, Generated: true,
		// Off: that is too few projects.
		Trial: "Of 16 projects in Go, TypeScript and JavaScript 2 are known to have both sides, and of 5 it could not tell: nothing was missing, 4 addresses were for a person to look at, all of other programs. With six messages renamed on a server it found all six; of 3 it was certain, and right. No address was one it could be certain of there: that server has routes with no constant name and takes the path of a request by hand. GET, POST and the other methods are not compared: a route of the address answers all of them.",
		Join:  &rules.Join{Collect: contractsCollect, Done: contractsMissingDone, CouldHold: contractsCouldHold}})
}

const (
	contractsMissingParts     = "the address is put together while the program runs"
	contractsMissingForeign   = "nothing here answers it: it is another program's, or missing"
	contractsMissingUnsure    = "no such route is seen, and not all of the server is"
	contractsMissingElsewhere = "no such route is seen; the project is not seen to listen at that port"
)

// contractsMissingBefore are the settings of what stands before a server and
// may send an address elsewhere.
var contractsMissingBefore = regexp.MustCompile(`(?i)(?:^|/)(?:vercel\.json|netlify\.toml|firebase\.json|staticwebapp\.config\.json|_redirects|_routes\.json|caddyfile|nginx[^/]*\.conf|[^/]*\.nginx|httpd\.conf|\.htaccess|traefik[^/]*\.ya?ml|haproxy\.cfg|[^/]*ingress[^/]*\.ya?ml|serverless\.ya?ml|wrangler\.(?:toml|jsonc?)|template\.ya?ml|(?:openapi|swagger)[^/]*\.(?:ya?ml|json))$`)

var contractsMissingProxy = regexp.MustCompile(`"proxy"\s*:`)

// contractsMissingServes is how a server looks in the languages that are not
// read here.
var contractsMissingServes = regexp.MustCompile(`(?i)@\w+\.(?:route|get|post|put|patch|delete|websocket)\(|@(?:Get|Post|Put|Patch|Delete|Request)Mapping|@Path\(|\bflask\b|\bfastapi\b|\bdjango\b|urlpatterns|\bstarlette\b|\baiohttp\b|\btornado\b|\bsinatra\b|\brails\b|\bRoute::|MapGet|MapPost|MapControllers|\bktor\b|\bactix|\baxum\b|\brocket\b|\bwarp::|http\.?server|\bplug\b|\bphoenix\b|\bvapor\b|\blaravel\b|\bsymfony\b`)

// contractsMissingAside tells whether routes may come in by what is no code
// that is read here.
func contractsMissingAside(p *rules.Project) bool {
	return slices.ContainsFunc(p.Files, func(f rules.FileInfo) bool {
		p.Checkpoint()
		switch {
		case f.Test:
			return false
		case contractsMissingBefore.MatchString(f.Path):
			return true
		case path.Base(f.Path) == "package.json":
			src, _ := p.Read(f.Path)
			return contractsMissingProxy.Match(src)
		}
		return false
	})
}

// contractsMissingOthers tells which of words are in the project's code of a
// language that is not read here: that may be what answers. "" is in any. serves:
// some of it is a server, and may have a route for anything.
func contractsMissingOthers(p *rules.Project, words map[string]bool) (found map[string]bool, serves bool) {
	is := map[string]*regexp.Regexp{}
	for w := range words {
		is[w] = regexp.MustCompile(`(?:^|\W)` + regexp.QuoteMeta(w) + `(?:\W|$)`)
	}
	found = map[string]bool{}
	for _, f := range p.Files {
		p.Checkpoint()
		if f.Test || !contractsMayServe(f.Language) || slices.Contains(contractsLangs, f.Language) {
			continue
		}
		found[""] = true
		src, _ := p.Read(f.Path)
		serves = serves || contractsMissingServes.Match(src)
		for w, re := range is {
			p.Checkpoint()
			if bytes.Contains(src, []byte(w)) && re.Match(src) {
				found[w] = true
				delete(is, w)
			}
		}
	}
	return found, serves
}

// contractsMissingTheirs are the methods of the protocols of language servers and
// of MCP: another program answers them, whatever is here.
var contractsMissingTheirs = regexp.MustCompile(`^(?:textDocument|workspace|workspaceSymbol|window|client|telemetry|callHierarchy|typeHierarchy|completionItem|codeLens|codeAction|documentLink|inlayHint|notebookDocument|tools|prompts|resources|sampling|roots|elicitation|completion|logging|notifications)/|^\$/`)

// contractsMissingDone finds what a client calls and the server does not have.
// It is certain for a whole name at a server of the project, when every way a
// route comes in there was read and the client is known to call it; the rest
// is for a person. What nobody knows a word of is counted, and no finding.
func contractsMissingDone(p *rules.Project, got []rules.Got) rules.Outcome {
	a := contractsOf(p, got)
	if !a.both() {
		return contractsOneSided
	}
	o := rules.Outcome{State: rules.StateDone, Counts: map[string]int{}}
	calls := make([]contractsSpot, 0, len(a.calls))
	words, answered, not := map[string]bool{}, map[string]bool{}, map[string]bool{}
	if a.addresses() {
		answers := map[string]bool{}
		for _, c := range a.calls {
			switch {
			case !c.Foreign && !c.Whole && !contractsSaysSome(c.Path), c.Whole && len(c.Path) > 0 && !contractsSaysSome(c.Path):
				if !c.Generated {
					o.Counts["addresses_unread"]++
				}
				continue
			case len(c.Path) == 0, c.Beside && len(c.Path) == 1:
				continue // the top of a server, or a word that may be anything
			}
			key := strings.Join(c.Path, "/")
			if _, ok := answers[key]; !ok {
				answers[key] = a.isAnswered(c)
			}
			switch {
			case !c.Foreign && answers[key]:
				answered[key] = true
			case c.Whole && path.Ext(c.Path[len(c.Path)-1]) != "":
				// A file of the page, and no route.
			default:
				calls = append(calls, c)
				words[contractsLongest(c.Path)] = true
				if c.Whole && c.Form == contractsFetches && (!c.Local || a.ports[c.Port]) {
					not[key] = true
				}
			}
		}
		delete(words, "")
	}
	own := a.own()
	sent := make([]contractsSpot, 0, len(a.sent))
	if a.messages() {
		for _, s := range a.sent {
			switch {
			case s.Generated, a.isHandled(s):
			case !own[contractsNamespace(s.Text)] && contractsMissingTheirs.MatchString(s.Text):
				o.Counts["messages_of_others"]++
			default:
				sent = append(sent, s)
				if s.Whole {
					words[s.Text] = true
				}
			}
		}
	}
	others, serves := contractsMissingOthers(p, words)
	theirs := len(answered) > 0 && len(answered) >= len(not)
	open := a.open || serves || contractsMissingAside(p)
	named := map[string]bool{}
	isNamed := func(c contractsSpot) bool {
		key := strings.Join(c.Path, "/")
		if _, ok := named[key]; !ok {
			p.Checkpoint()
			named[key] = slices.ContainsFunc(a.named, func(n []string) bool { return contractsMeets(c.Path, n) })
		}
		return named[key]
	}
	o.Findings = append(o.Findings, contractsFindings(p, "contracts.missing", calls, func(c contractsSpot) (rules.Hit, bool) {
		h := rules.Hit{Kind: "missing_endpoint", Subject: contractsShownPath(c.Path), ByHand: true, Note: contractsMissingParts}
		switch {
		case c.Generated:
			return h, false
		case c.Foreign, c.Form == contractsAsks && c.Whole:
			h.Note = contractsMissingForeign
		case !c.Whole:
		case c.Local && !a.ports[c.Port]:
			h.Note = contractsMissingElsewhere
		case open || !theirs || others[contractsLongest(c.Path)] || isNamed(c):
			h.Note = contractsMissingUnsure
		default:
			certain := !a.rest
			h.ByHand, h.Fact, h.Note = false, &certain, "no route answers it"
		}
		return h, true
	})...)
	o.Findings = append(o.Findings, contractsFindings(p, "contracts.missing", sent, func(c contractsSpot) (rules.Hit, bool) {
		h := rules.Hit{Kind: "missing_message", Subject: contractsShown(c.Text), ByHand: true, Note: "the name is put together while the program runs"}
		switch {
		case !c.Whole:
		case !own[contractsNamespace(c.Text)]:
			h.Note = contractsMissingForeign
		case a.openMessages || a.words[c.Text] || others[c.Text] || contractsAny(a.handledPartly, c.Text) || contractsAny(a.namedPartly, c.Text):
			h.Note = "no handler of it is seen, and it is named elsewhere or not all is seen"
		default:
			h.ByHand, h.Note = false, "nothing handles it"
		}
		return h, true
	})...)
	var unread []string
	for _, of := range []struct{ count, one, more string }{
		{"addresses_unread", "1 address is known only while the program runs", "%d addresses are known only while the program runs"},
		{"messages_of_others", "1 message is of the language server protocol or MCP", "%d messages are of the language server protocol or MCP"},
	} {
		switch n := o.Counts[of.count]; n {
		case 0:
		case 1:
			unread = append(unread, of.one)
		default:
			unread = append(unread, fmt.Sprintf(of.more, n))
		}
	}
	o.Partial = strings.Join(unread, "; ")
	return o
}
