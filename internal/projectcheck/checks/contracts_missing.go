package checks

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{Sub: "contracts.missing", Rev: 1, Langs: contractsLangs, Generated: true,
		// Off: that is too few projects.
		Trial: "Of 16 projects in Go, TypeScript and JavaScript 3 are known to have both sides, and of 5 it could not tell: in the one that was tried with this version 1 address was for a person to look at, and it was of another program; the other 15 were not tried again. Then a reviewer chose six messages and one address and renamed them on the server of one project: all six messages were on the list, one line each. The address was not: a page calls it, and pages are not read. A stand-in for the server that handles a name hides that it is missing, unless it lies among the tests or in a folder testing. Nothing of this is ever certain, since what answers a call may be outside all that is read. GET, POST and the other methods are not compared: a route of the address answers all of them. What is sent with emit, as with socket.io, is not compared: an event that stays inside a program looks the same.",
		Join:  &rules.Join{Collect: contractsCollect, Done: contractsMissingDone, CouldHold: contractsCouldHold}})
}

const (
	contractsMissingParts     = "the address is put together while the program runs"
	contractsMissingNoRoute   = "no route is seen that answers it"
	contractsMissingOurs      = "no route is seen that answers it, and another address of %s has one"
	contractsMissingCase      = "a route differs from it in capitals alone"
	contractsMissingNoHandler = "nothing is seen that handles it"
	contractsMissingNameParts = "the name is put together while the program runs"
	contractsMissingStart     = "no handler has the whole name, but one is seen for what %s"

	contractsMostPlaces = 8 // of a message that is sent
)

// contractsMissingPages are files with scripts in them that nobody parses.
var contractsMissingPages = regexp.MustCompile(`(?i)\.(?:vue|svelte|astro|html?|mdx|ejs|hbs|pug|tmpl|gohtml)$`)

// contractsMissingTheirs are the methods of the protocols of language servers and
// of MCP: another program answers them, whatever is here.
var contractsMissingTheirs = regexp.MustCompile(`^(?:textDocument|workspace|workspaceSymbol|window|client|telemetry|callHierarchy|typeHierarchy|completionItem|codeLens|codeAction|documentLink|inlayHint|notebookDocument|tools|prompts|resources|sampling|roots|elicitation|completion|logging|notifications)/|^\$/`)

// contractsMissingDone finds what a client calls and nothing is seen to
// answer. All of it is for a person: what answers may be outside the project,
// before the server or in a way nobody reads, and no reading shows that it is
// not. What is left out is counted by the reason.
func contractsMissingDone(p *rules.Project, got []rules.Got) rules.Outcome {
	a := contractsOf(p, got)
	if !a.both() {
		return contractsOneSided
	}
	told := contractsTold{counts: map[string]int{}, folders: map[string]int{}}
	told.add("addresses_read", len(a.calls))
	told.add("messages_read", len(a.sent)+a.sentUnread+a.sentWords)
	left := slices.Concat(a.missingAddresses(&told), a.missingMessages(&told))
	ofForm := func(form contractsForm) int {
		n := 0
		for _, s := range left {
			if s.Form == form {
				n++
			}
		}
		return n
	}
	calls, sends := ofForm(contractsCalls), ofForm(contractsSends)
	left = contractsNotIn(p, left, func(f rules.FileInfo) bool {
		return contractsMayServe(f.Language) || contractsMissingPages.MatchString(f.Path)
	}, contractsMissingIn)
	told.add("addresses_listed", ofForm(contractsCalls))
	told.add("messages_listed", ofForm(contractsSends))
	told.add("addresses_unparsed", calls-told.counts["addresses_listed"])
	told.add("messages_unparsed", sends-told.counts["messages_listed"])

	var addresses, messages []contractsSpot
	for _, s := range left {
		if s.Form == contractsSends {
			messages = append(messages, s)
			continue
		}
		if s.Whole {
			if r := a.inAnotherCase(s); r != nil {
				s.From, s.Near = append(slices.Clone(s.From), contractsAt{File: r.File, Line: r.Line}), true
			}
		}
		addresses = append(addresses, s)
	}
	findings := contractsFindings(p, "contracts.missing", addresses, func(s contractsSpot) (rules.Hit, bool) {
		h := rules.Hit{Kind: "missing_endpoint", Subject: contractsShownPath(s.Path), ByHand: true, Note: contractsMissingNoRoute}
		switch {
		case s.Foreign:
			h.Note = fmt.Sprintf(contractsMissingOurs, contractsShown(s.Host))
		case !s.Whole:
			h.Note = contractsMissingParts
		case s.Near:
			h.Note = contractsMissingCase
		}
		return h, true
	})
	return rules.Outcome{State: rules.StateDone, Findings: append(findings, a.messageFindings(messages)...), Counts: told.counts, Note: told.note()}
}

// missingMessages are the messages nothing handles.
func (a *contractsAll) missingMessages(told *contractsTold) (left []contractsSpot) {
	if len(a.handled) == 0 {
		told.add("messages_no_handler", len(a.sent)+a.sentUnread+a.sentWords)
		return nil
	}
	told.add("messages_unread", a.sentUnread)
	told.add("messages_words", a.sentWords)
	own := a.own()
	for _, s := range a.sent {
		switch {
		case s.Generated:
			told.add("messages_generated", 1)
		case a.isHandled(s):
			told.add("messages_answered", 1)
		case !own[contractsNamespace(s.Text)] && contractsMissingTheirs.MatchString(s.Text):
			told.add("messages_of_others", 1)
		default:
			left = append(left, s)
		}
	}
	return left
}

// messageFindings makes one finding of a message, with the places that send
// it. Its id holds none of them: what a person accepted stays
// accepted when a sender goes.
func (a *contractsAll) messageFindings(sent []contractsSpot) (out []arch.Finding) {
	type message struct {
		contractsSpot
		at, from []arch.Place
	}
	bySubject := map[string]int{}
	var all []message
	for _, s := range sent {
		subject := contractsShown(s.Text)
		i, had := bySubject[subject]
		if !had {
			i = len(all)
			bySubject[subject] = i
			all = append(all, message{contractsSpot: s})
		}
		all[i].at = append(all[i].at, arch.Place{File: s.File, Line: s.Line})
		all[i].from = append(all[i].from, s.From...)
	}
	for _, m := range all {
		a.project.Checkpoint()
		note := contractsMissingNoHandler
		if start := a.handledPart(m.Text); start != "" {
			note = fmt.Sprintf(contractsMissingStart, start)
		} else if !m.Whole {
			note = contractsMissingNameParts
		}
		at := contractsPlaces(m.at)
		if n := len(at); n > contractsMostPlaces {
			at = at[:contractsMostPlaces]
			note += fmt.Sprintf(" (%d of its %d places are shown)", contractsMostPlaces, n)
		}
		f := rules.FindingOf("contracts.missing", "", 1, rules.Hit{Kind: "missing_message", Subject: contractsShown(m.Text), ByHand: true, Note: note})
		from := contractsPlaces(m.from)
		f.Places = append(at, from[:min(len(from), contractsMostFrom)]...)
		out = append(out, f)
	}
	return out
}

// contractsPlaces are places in their order, each once.
func contractsPlaces(places []arch.Place) []arch.Place {
	slices.SortFunc(places, func(a, b arch.Place) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	return slices.Compact(places)
}

// handledPart says of what start or end a handler is seen that a message has,
// "" for none.
func (a *contractsAll) handledPart(text string) string {
	for _, part := range a.handledPartly {
		before, after, _ := strings.Cut(part, contractsHole)
		if strings.Contains(after, contractsHole) || !strings.HasPrefix(text, before) || !strings.HasSuffix(text, after) {
			continue
		}
		switch {
		case after == "":
			return "starts with " + contractsShown(before)
		case before == "":
			return "ends with " + contractsShown(after)
		}
		return "starts with " + contractsShown(before) + " and ends with " + contractsShown(after)
	}
	return ""
}
