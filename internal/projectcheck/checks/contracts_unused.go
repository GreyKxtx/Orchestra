package checks

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{Sub: "contracts.unused", Rev: 1, Langs: contractsLangs, Generated: true,
		// Off: that is too few projects.
		Trial: "Of 16 projects in Go, TypeScript and JavaScript 3 are known to have both sides, and of 5 it could not tell: nothing was found. With six messages and a route renamed on a server all 7 were found and none was wrong. An earlier version, with the documents taken away, was wrong with 1 of 9: an address a client learns from a document of the server, as with a sign-in that has its addresses discovered.",
		Join: &rules.Join{
			Collect: contractsCollect, Done: contractsUnusedDone,
			CouldHold: func(f arch.Finding, u rules.Unseen) bool {
				return contractsCouldHold(f, u) || !rules.IsTestFile(u.Path) && contractsUnusedMayCall(u.Path)
			},
		}})
}

const contractsUnusedNote = "nothing in the project calls it; somebody outside may"

// What is there for others by its name alone.
var contractsUnusedKnown = map[string]bool{"health": true, "healthz": true, "livez": true, "readyz": true, "ready": true, "live": true,
	"metrics": true, "version": true, "ping": true, "status": true, ".well-known": true, "debug": true, "webhook": true, "webhooks": true, "callback": true}

// contractsUnusedMayCall reports a file no tree is made of here and that may
// name an address all the same: a page, a script in another language, a
// document for those outside.
func contractsUnusedMayCall(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".html", ".htm", ".vue", ".svelte", ".astro", ".tmpl", ".gohtml", ".ejs", ".hbs", ".pug", ".md", ".mdx", ".yml", ".yaml", ".http", ".sh", ".ps1",
		".py", ".rb", ".java", ".kt", ".swift", ".dart", ".php", ".rs", ".cs", ".c", ".cpp", ".cc", ".h", ".hpp", ".scala", ".ex", ".exs":
		return true
	}
	return false
}

// contractsUnusedDone finds what a server has and nothing in the project
// names.
func contractsUnusedDone(p *rules.Project, got []rules.Got) rules.Outcome {
	a := contractsOf(p, got)
	if !a.both() {
		return contractsOneSided
	}
	type idle struct {
		contractsSpot
		subject, kind string
		word          []byte // the longest part of it
		text          *regexp.Regexp
	}
	var left []idle
	if a.addresses() {
		for _, r := range a.routes {
			p.Checkpoint()
			switch {
			case !contractsSaysSome(r.Path), slices.ContainsFunc(r.Path, func(s string) bool { return contractsUnusedKnown[s] }),
				slices.ContainsFunc(a.calls, func(c contractsSpot) bool { return !c.Foreign && contractsMeets(c.Path, r.Path) }),
				slices.ContainsFunc(a.named, func(n []string) bool { return contractsMeets(n, r.Path) }):
				continue
			}
			subject := "/" + strings.Join(r.Path, "/")
			left = append(left, idle{r, strings.TrimSuffix(subject, "/**") + map[bool]string{true: "/"}[strings.HasSuffix(subject, "/**")], "unused_endpoint", nil, contractsUnusedText(r.Path)})
		}
	}
	if a.messages() {
		own := a.own()
		sent := map[string]bool{}
		var partly []string
		for _, s := range a.sent {
			if s.Whole {
				sent[s.Text] = true
			} else {
				partly = append(partly, s.Text)
			}
		}
		for _, m := range a.handled {
			p.Checkpoint()
			if !own[contractsNamespace(m.Text)] || a.words[m.Text] || contractsAny(a.namedPartly, m.Text) || sent[m.Text] || contractsAny(partly, m.Text) {
				continue
			}
			left = append(left, idle{m, m.Text, "unused_message", nil, regexp.MustCompile(`(?:^|[^\w.])` + regexp.QuoteMeta(m.Text) + `(?:[^\w]|$)`)})
		}
	}
	left = slices.DeleteFunc(left, func(i idle) bool { return i.Generated })
	for i := range left {
		for _, s := range strings.FieldsFunc(left[i].subject, func(r rune) bool { return r == '/' }) {
			if len(s) > len(left[i].word) && s != "{}" {
				left[i].word = []byte(s)
			}
		}
	}
	for _, f := range p.Files {
		if len(left) == 0 {
			break
		}
		if f.Test || f.Generated || !contractsUnusedMayCall(f.Path) || slices.Contains(contractsLangs, f.Language) {
			continue
		}
		if src, ok := p.Read(f.Path); ok {
			left = slices.DeleteFunc(left, func(i idle) bool { p.Checkpoint(); return bytes.Contains(src, i.word) && i.text.Match(src) })
		}
	}
	spots := make([]contractsSpot, len(left))
	for i := range left {
		spots[i] = left[i].contractsSpot
		spots[i].Text = left[i].kind + " " + left[i].subject
	}
	return rules.Outcome{State: rules.StateDone, Findings: contractsFindings(p, "contracts.unused", spots, func(s contractsSpot) (rules.Hit, bool) {
		kind, subject, _ := strings.Cut(s.Text, " ")
		return rules.Hit{Kind: kind, Subject: contractsShown(subject), Note: contractsUnusedNote}, true
	})}
}

// contractsUnusedText finds an address in a text of any kind.
func contractsUnusedText(route []string) *regexp.Regexp {
	var b strings.Builder
	if last := route[len(route)-1]; path.Ext(last) != "" { // a page names a file from where the page is
		return regexp.MustCompile(`(?:^|[^\w.-])` + regexp.QuoteMeta(last) + `(?:[^\w-]|$)`)
	}
	for _, s := range route {
		switch s {
		case "**":
			b.WriteString(`/`)
			return regexp.MustCompile(b.String())
		case "{}":
			b.WriteString(`/[^/\s"'` + "`" + `]*`)
		default:
			b.WriteString("/" + regexp.QuoteMeta(s))
		}
	}
	return regexp.MustCompile(b.String() + `(?:[^\w-]|$)`)
}
