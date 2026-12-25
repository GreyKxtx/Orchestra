package checks

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The addresses that go on the list, and those that do not: a list too long to
// read is worth nothing.

// missingAddresses are the calls nothing answers. What is not on the list and
// yet not answered is counted.
func (a *contractsAll) missingAddresses(counts map[string]int) (left []contractsSpot) {
	answers := map[string]bool{}
	for _, c := range a.calls {
		key := strings.Join(c.Path, "/")
		if _, ok := answers[key]; !ok && len(c.Path) > 0 && !c.Foreign {
			answers[key] = a.isAnswered(c)
		}
	}
	isAnswered := func(c contractsSpot) bool { return !c.Foreign && answers[strings.Join(c.Path, "/")] }
	apps := contractsAppsOf(a, isAnswered)
	for _, c := range a.calls {
		switch {
		case c.Generated:
		case !c.Foreign && !c.Whole && !contractsSaysSome(c.Path), c.Whole && len(c.Path) > 0 && !contractsSaysSome(c.Path):
			counts["addresses_unread"]++
		case len(c.Path) == 0, c.Beside && len(c.Path) == 1:
			// The top of a server, or a word that may be anything.
		case isAnswered(c), c.Whole && path.Ext(c.Path[len(c.Path)-1]) != "":
			// A route, or a file of the page.
		case apps.isElsewhere(c):
			counts["addresses_elsewhere"]++
		case !c.Foreign && a.isNamed(c):
		default:
			left = append(left, c)
		}
	}
	return left
}

// isNamed reports an address that stands in another file, in a use that is not
// read: that may be its route.
func (a *contractsAll) isNamed(c contractsSpot) bool {
	a.project.Checkpoint()
	return slices.ContainsFunc(a.named, func(n contractsNamed) bool {
		return n.file != c.File && n.path[len(n.path)-1] != "**" && contractsSaysSome(n.path) && contractsMeets(c.Path, n.path)
	})
}

// contractsApps are the parts of a project whose pages come from somebody
// else.
type contractsApps struct {
	extensions []string        // the folders of extensions of a browser
	apps       []string        // those with a package.json of their own
	ours       map[string]bool // of these, those that call a route seen here or have one
}

func contractsAppsOf(a *contractsAll, isAnswered func(contractsSpot) bool) contractsApps {
	s := contractsApps{ours: map[string]bool{}}
	for _, f := range a.project.Files {
		a.project.Checkpoint()
		switch dir := path.Dir(f.Path); path.Base(f.Path) {
		case "package.json":
			if dir != "." {
				s.apps = append(s.apps, dir)
			}
		case "manifest.json":
			if src, ok := a.project.Read(f.Path); ok && bytes.Contains(src, []byte(`"content_scripts"`)) {
				s.extensions = append(s.extensions, dir)
			}
		}
	}
	for _, c := range a.calls {
		if isAnswered(c) && contractsSaysSome(c.Path) {
			s.ours[s.app(c.File)] = true
		}
	}
	for _, r := range a.routes {
		for dir := path.Dir(r.File); dir != "."; dir = path.Dir(dir) { // it may be of a part below
			s.ours[dir] = true
		}
	}
	return s
}

// app is the nearest folder around a file with a package.json, "" when that is
// the whole project.
func (s contractsApps) app(file string) (dir string) {
	for _, d := range s.apps {
		if len(d) > len(dir) && strings.HasPrefix(file, d+"/") {
			dir = d
		}
	}
	return dir
}

// isElsewhere reports a call of a page that is not from a server of the
// project: one of an extension, of a browser that is driven, or of an
// application none of whose calls has a route here.
func (s contractsApps) isElsewhere(c contractsSpot) bool {
	if !c.Script || c.Foreign || c.Local {
		return false
	}
	if c.Whole && (c.Drives || slices.ContainsFunc(s.extensions, func(dir string) bool { return dir == "." || strings.HasPrefix(c.File, dir+"/") })) {
		return true
	}
	app := s.app(c.File)
	return app != "" && !s.ours[app]
}

// contractsMissingIn reports a file in a language that is not read that has
// the name: a message, or an address on a server.
func contractsMissingIn(s contractsSpot, f rules.FileInfo, src []byte) bool {
	if s.Form == contractsSends {
		return s.Whole && bytes.Contains(src, []byte(s.Text)) && regexp.MustCompile(`(?:^|[^\w])`+regexp.QuoteMeta(s.Text)+`(?:[^\w]|$)`).Match(src)
	}
	if s.Foreign || !contractsMayServe(f.Language) {
		return false
	}
	segments := make([]string, len(s.Path))
	for i, of := range s.Path {
		if segments[i] = of; strings.Contains(of, contractsHole) {
			segments[i] = "{}"
		}
	}
	word := contractsLongest(segments)
	if len(word) == 0 || !bytes.Contains(src, word) {
		return false
	}
	// Some write it with no slash before it.
	return regexp.MustCompile("[\"'`/^]" + strings.TrimPrefix(contractsUnusedText(segments).String(), "/")).Match(src)
}
