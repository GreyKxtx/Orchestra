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
		Trial: "Of 16 projects in Go, TypeScript and JavaScript 3 are known to have both sides, and of 5 it could not tell: nothing was missing, 4 addresses were for a person to look at, all of other programs. With six messages renamed on a server it found all six and was certain of none: they go over a wire, and only what is sent on a channel inside one program is shown to have no other end. No address was one it could be certain of there: that server has routes with no constant name and takes the path of a request by hand. So no fact was seen in a real project yet, right or wrong. GET, POST and the other methods are not compared: a route of the address answers all of them.",
		Join:  &rules.Join{Collect: contractsCollect, Done: contractsMissingDone, CouldHold: contractsCouldHold}})
}

const (
	contractsMissingParts   = "the address is put together while the program runs"
	contractsMissingForeign = "nothing here answers it: it is another program's, or missing"
	contractsMissingUnsure  = "no such route is seen, and it is not shown that it would be"
	contractsMissingUnheard = "nothing is seen to handle it, and it is not shown that it would be"
)

// contractsMissingOthers tells which of words are in the project's code that
// is not read here: that may be what handles them.
func contractsMissingOthers(p *rules.Project, words map[string]bool) map[string]bool {
	is := map[string]*regexp.Regexp{}
	for w := range words {
		is[w] = regexp.MustCompile(`(?:^|\W)` + regexp.QuoteMeta(w) + `(?:\W|$)`)
	}
	found := map[string]bool{}
	for _, f := range p.Files {
		p.Checkpoint()
		if len(is) == 0 {
			break
		}
		if f.Test || slices.Contains(contractsLangs, f.Language) || !contractsMayServe(f.Language) && !contractsMissingPages.MatchString(f.Path) {
			continue
		}
		src, _ := p.Read(f.Path)
		for w, re := range is {
			p.Checkpoint()
			if bytes.Contains(src, []byte(w)) && re.Match(src) {
				found[w] = true
				delete(is, w)
			}
		}
	}
	return found
}

// contractsMissingPages are files with scripts in them that nobody parses.
var contractsMissingPages = regexp.MustCompile(`(?i)\.(?:vue|svelte|astro|html?|mdx|ejs|hbs|pug|tmpl|gohtml)$`)

// contractsMissingTheirs are the methods of the protocols of language servers and
// of MCP: another program answers them, whatever is here.
var contractsMissingTheirs = regexp.MustCompile(`^(?:textDocument|workspace|workspaceSymbol|window|client|telemetry|callHierarchy|typeHierarchy|completionItem|codeLens|codeAction|documentLink|inlayHint|notebookDocument|tools|prompts|resources|sampling|roots|elicitation|completion|logging|notifications)/|^\$/`)

// contractsMissingDone finds what a client calls and the server does not have.
// It is certain when all that contracts_names_shown.go asks for was shown; all
// else is for a person. What nobody knows a word of is counted, and no
// finding.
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
				if a.isSure(c) {
					not[key] = true
				}
			}
		}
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
				if s.Whole && s.Wire != nil {
					words[s.Text] = true
				}
			}
		}
	}
	others := contractsMissingOthers(p, words)
	theirs := len(answered) > 0 && len(answered) >= len(not)
	open := a.open || len(not) == 0 || contractsSettingsOpen(p)
	hosts := contractsMissingHosts(calls)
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
		case c.Foreign:
			h.Note = contractsMissingForeign + " (" + strings.Join(hosts[c.File+" "+h.Subject], ", ") + ")"
		case !c.Whole:
		case open || !theirs || !a.isSure(c) || a.isInAnotherCase(c) || isNamed(c):
			h.Note = contractsMissingUnsure
		default:
			h.ByHand, h.Note = false, "no route answers it"
		}
		return h, true
	})...)
	o.Findings = append(o.Findings, contractsFindings(p, "contracts.missing", sent, func(c contractsSpot) (rules.Hit, bool) {
		h := rules.Hit{Kind: "missing_message", Subject: contractsShown(c.Text), ByHand: true, Note: "the name is put together while the program runs"}
		switch {
		case !c.Whole:
		case c.Loose || c.Wire == nil || c.Wire.open || !c.Wire.heard || a.words[c.Text] || others[c.Text] || contractsAny(a.namedPartly, c.Text):
			h.Note = contractsMissingUnheard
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
