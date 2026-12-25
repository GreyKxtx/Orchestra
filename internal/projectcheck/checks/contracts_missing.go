package checks

import (
	"path"
	"regexp"
	"slices"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{Sub: "contracts.missing", Rev: 1, Langs: contractsLangs, Generated: true,
		// Off: that is too few projects.
		Trial: "Of 21 projects in Go, TypeScript and JavaScript 2 are known to have both sides, and of 5 it could not tell: nothing was missing, 40 names were for a person to look at. With eight messages and a route renamed on a server, what it was certain of was right.",
		Join:  &rules.Join{Collect: contractsCollect, Done: contractsMissingDone, CouldHold: contractsCouldHold}})
}

const (
	contractsMissingParts   = "the address is put together while the program runs"
	contractsMissingForeign = "nothing here answers it: it is another program's, or missing"
	contractsMissingUnsure  = "no such route is seen, and not all of the server is"
)

// contractsMissingOthers tells whether a word is in the project's code of a
// language that is not read here: it may be what answers.
func contractsMissingOthers(p *rules.Project) func(word string) bool {
	var files []string
	for _, f := range p.Files {
		if !f.Test && contractsMayServe(f.Language) && !slices.Contains(contractsLangs, f.Language) {
			files = append(files, f.Path)
		}
	}
	return func(word string) bool {
		if word == "" {
			return len(files) > 0
		}
		is := regexp.MustCompile(`(?:^|\W)` + regexp.QuoteMeta(word) + `(?:\W|$)`)
		return slices.ContainsFunc(files, func(file string) bool {
			src, ok := p.Read(file)
			return ok && is.Match(src)
		})
	}
}

// contractsMissingDone finds what a client calls and the server does not have.
// It is certain for a whole name at a server that is seen whole and that the
// client is known to call; the rest is for a person.
func contractsMissingDone(p *rules.Project, got []rules.Got) rules.Outcome {
	a := contractsOf(got)
	if !a.both() {
		return contractsOneSided
	}
	o := rules.Outcome{State: rules.StateDone}
	others := contractsMissingOthers(p)
	if a.addresses() {
		answered, not := map[string]bool{}, map[string]bool{}
		calls := make([]contractsSpot, 0, len(a.calls))
		for _, c := range a.calls {
			switch {
			case !c.Foreign && slices.ContainsFunc(a.routes, func(r contractsSpot) bool { return contractsMeets(c.Path, r.Path) }):
				answered[c.Text] = true
			case c.Whole && path.Ext(c.Path[len(c.Path)-1]) != "":
				// A file of the page, and no route.
			default:
				calls = append(calls, c)
				if c.Whole && c.Form == contractsFetches {
					not[c.Text] = true
				}
			}
		}
		theirs := len(answered) > 0 && len(answered) >= len(not)
		o.Findings = append(o.Findings, contractsFindings("contracts.missing", calls, func(c contractsSpot) (rules.Hit, bool) {
			h := rules.Hit{Kind: "missing_endpoint", Subject: contractsShown(c.Text), ByHand: true, Note: contractsMissingParts}
			switch {
			case c.Foreign, c.Form == contractsAsks && c.Whole:
				h.Note = contractsMissingForeign
			case !c.Whole:
			case a.open || !theirs || others(contractsLongest(c.Path)) || slices.ContainsFunc(a.named, func(n []string) bool { return contractsMatch(c.Path, n) }):
				h.Note = contractsMissingUnsure
			default:
				certain := !a.rest
				h.ByHand, h.Fact, h.Note = false, &certain, "no route answers it"
			}
			return h, !c.Generated
		})...)
	}
	if a.messages() {
		// To listen to another program is to have a handler, too: a namespace is
		// this project's when something in it is both sent and handled.
		handled, own := map[string]bool{}, map[string]bool{}
		for _, h := range a.handled {
			handled[h.Text] = true
		}
		for _, s := range a.sent {
			if handled[s.Text] {
				own[contractsNamespace(s.Text)] = true
			}
		}
		o.Findings = append(o.Findings, contractsFindings("contracts.missing", a.sent, func(c contractsSpot) (rules.Hit, bool) {
			h := rules.Hit{Kind: "missing_message", Subject: contractsShown(c.Text), ByHand: true, Note: "the name is put together while the program runs"}
			switch {
			case c.Generated, slices.ContainsFunc(a.handled, func(s contractsSpot) bool { return contractsGlob(c.Text, s.Text) }):
				return h, false
			case !c.Whole:
			case !own[contractsNamespace(c.Text)]:
				h.Note = contractsMissingForeign
			case a.words[c.Text] || others(c.Text):
				h.Note = "no handler of it is seen, and it is named elsewhere or not all is seen"
			default:
				h.ByHand, h.Note = false, "nothing handles it"
			}
			return h, true
		})...)
	}
	return o
}
