package checks

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{Sub: "contracts.missing", Rev: 1, Langs: contractsLangs, Generated: true,
		// Off: that is too few projects.
		Trial: "Of 16 projects in Go, TypeScript and JavaScript 3 are known to have both sides, and of 5 it could not tell: 2 addresses were for a person to look at, both of other programs. Then a reviewer chose six messages and one address and renamed them on the server of one project: all six messages were on the list, 12 lines by the files that send them. The address was not: a page calls it, and pages are not read. A stand-in for the server that handles a name hides that it is missing, unless it lies among the tests or in a folder testing. Nothing of this is ever certain, since what answers a call may be outside all that is read. GET, POST and the other methods are not compared: a route of the address answers all of them.",
		Join:  &rules.Join{Collect: contractsCollect, Done: contractsMissingDone, CouldHold: contractsCouldHold}})
}

const (
	contractsMissingParts     = "the address is put together while the program runs"
	contractsMissingForeign   = "nothing here answers it: it is another program's, or missing"
	contractsMissingNoRoute   = "no route is seen that answers it"
	contractsMissingCase      = "a route differs from it in capitals alone"
	contractsMissingNoHandler = "nothing is seen that handles it"
	contractsMissingNameParts = "the name is put together while the program runs"
)

// contractsMissingPages are files with scripts in them that nobody parses.
var contractsMissingPages = regexp.MustCompile(`(?i)\.(?:vue|svelte|astro|html?|mdx|ejs|hbs|pug|tmpl|gohtml)$`)

// contractsMissingTheirs are the methods of the protocols of language servers and
// of MCP: another program answers them, whatever is here.
var contractsMissingTheirs = regexp.MustCompile(`^(?:textDocument|workspace|workspaceSymbol|window|client|telemetry|callHierarchy|typeHierarchy|completionItem|codeLens|codeAction|documentLink|inlayHint|notebookDocument|tools|prompts|resources|sampling|roots|elicitation|completion|logging|notifications)/|^\$/`)

// contractsMissingDone finds what a client calls and nothing is seen to
// answer. All of it is for a person: what answers may be outside the project,
// before the server or in a way nobody reads, and no reading shows that it is
// not.
func contractsMissingDone(p *rules.Project, got []rules.Got) rules.Outcome {
	a := contractsOf(p, got)
	if !a.both() {
		return contractsOneSided
	}
	o := rules.Outcome{State: rules.StateDone, Counts: map[string]int{}}
	var left []contractsSpot
	if a.addresses() {
		left = a.missingAddresses(o.Counts)
	}
	if a.messages() {
		own := a.own()
		for _, s := range a.sent {
			switch {
			case s.Generated, a.isHandled(s):
			case !own[contractsNamespace(s.Text)] && contractsMissingTheirs.MatchString(s.Text):
				o.Counts["messages_of_others"]++
			default:
				left = append(left, s)
			}
		}
	}
	left = contractsNotIn(p, left, func(f rules.FileInfo) bool {
		return contractsMayServe(f.Language) || contractsMissingPages.MatchString(f.Path)
	}, contractsMissingIn)
	hosts := contractsMissingHosts(left)
	for i, s := range left {
		if s.Form == contractsCalls && s.Whole && !s.Foreign {
			if r := a.inAnotherCase(s); r != nil {
				left[i].From, left[i].Near = append(slices.Clone(s.From), contractsAt{File: r.File, Line: r.Line}), true
			}
		}
	}
	fact := false
	o.Findings = contractsFindings(p, "contracts.missing", left, func(s contractsSpot) (rules.Hit, bool) {
		if s.Form == contractsSends {
			note := contractsMissingNoHandler
			if !s.Whole {
				note = contractsMissingNameParts
			}
			return rules.Hit{Kind: "missing_message", Subject: contractsShown(s.Text), ByHand: true, Fact: &fact, Note: note}, true
		}
		h := rules.Hit{Kind: "missing_endpoint", Subject: contractsShownPath(s.Path), ByHand: true, Fact: &fact, Note: contractsMissingNoRoute}
		switch {
		case s.Foreign:
			h.Note = contractsMissingForeign + " (" + strings.Join(hosts[s.File+" "+h.Subject], ", ") + ")"
		case !s.Whole:
			h.Note = contractsMissingParts
		case s.Near:
			h.Note = contractsMissingCase
		}
		return h, true
	})
	var unread []string
	for _, of := range []struct{ count, one, more string }{
		{"addresses_unread", "1 address is known only while the program runs", "%d addresses are known only while the program runs"},
		{"addresses_elsewhere", "1 address is asked of another program's server", "%d addresses are asked of another program's server"},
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
	o.Note = strings.Join(unread, "; ")
	return o
}

// contractsMissingHosts are the servers a file asks for a path: a person has
// to know which program is meant.
func contractsMissingHosts(calls []contractsSpot) map[string][]string {
	hosts := map[string][]string{}
	for _, c := range calls {
		at, host := c.File+" "+contractsShownPath(c.Path), contractsShown(c.Host)
		if c.Foreign && !slices.Contains(hosts[at], host) && len(hosts[at]) < contractsMostFrom {
			hosts[at] = append(hosts[at], host)
		}
	}
	return hosts
}
