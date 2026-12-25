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

// missingAddresses are the calls nothing answers.
func (a *contractsAll) missingAddresses(told *contractsTold) (left []contractsSpot) {
	if len(a.routes) == 0 {
		told.add("addresses_no_route", len(a.calls))
		return nil
	}
	answers := map[string]bool{}
	hasRoute := func(c contractsSpot) bool {
		key := strings.Join(c.Path, "/")
		is, ok := answers[key]
		if !ok && len(c.Path) > 0 {
			is = a.isAnswered(c)
			answers[key] = is
		}
		return is
	}
	ours := a.ourHosts()
	isOther := func(c contractsSpot) bool { return c.Foreign && !ours[c.Host] }
	apps := contractsAppsOf(a, func(c contractsSpot) bool { return !isOther(c) && hasRoute(c) })
	for _, c := range a.calls {
		if c.Generated {
			told.add("addresses_generated", 1)
			continue
		}
		if isOther(c) {
			told.add("addresses_hosts", 1)
			told.hosts = append(told.hosts, contractsShown(c.Host))
			continue
		}
		dir, driven := apps.elsewhere(c)
		switch {
		case len(c.Path) == 0 && (c.Whole || c.Foreign || !strings.Contains(c.Text, contractsHole)):
			told.add("addresses_top", 1)
		case !contractsSaysSome(c.Path):
			told.add("addresses_unread", 1)
		case hasRoute(c):
			told.add("addresses_answered", 1)
		case c.Beside && len(c.Path) == 1: // a word that may be anything
			told.add("addresses_top", 1)
		case a.isUnder(c):
			told.add("addresses_below", 1)
		case c.Whole && path.Ext(c.Path[len(c.Path)-1]) != "": // of the page
			told.add("addresses_files", 1)
		case driven:
			told.add("addresses_driven", 1)
		case dir != "":
			told.add("addresses_elsewhere", 1)
			told.folders[dir]++
		case a.isNamed(c):
			told.add("addresses_named", 1)
		default:
			left = append(left, c)
		}
	}
	return left
}

// ourHosts are the servers with a name that something is asked of that has a
// route here: they are the project's own by all that is seen.
func (a *contractsAll) ourHosts() map[string]bool {
	ours := map[string]bool{}
	for _, c := range a.calls {
		if !c.Foreign || c.Generated || ours[c.Host] || !contractsSaysSome(c.Path) {
			continue
		}
		a.project.Checkpoint()
		if slices.ContainsFunc(a.routes, func(r contractsSpot) bool { return contractsSaysSome(r.Path) && contractsMeets(c.Path, r.Path) }) {
			ours[c.Host] = true
		}
	}
	return ours
}

// isNamed reports an address that stands in another file that may serve, in a
// use that is not read: that may be its route. A page names an address for
// itself.
func (a *contractsAll) isNamed(c contractsSpot) bool {
	a.project.Checkpoint()
	return slices.ContainsFunc(a.named, func(n contractsNamed) bool {
		return n.serves && n.file != c.File && n.path[len(n.path)-1] != "**" && contractsSaysSome(n.path) && contractsMeets(c.Path, n.path)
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

// elsewhere reports a call of a page that may not be from a server of the
// project: driven is one of an extension or of a browser that is driven, and
// dir the application of one when none of its calls has a route here.
func (s contractsApps) elsewhere(c contractsSpot) (dir string, driven bool) {
	if !c.Script || c.Foreign || c.Local {
		return "", false
	}
	if c.Whole && (c.Drives || slices.ContainsFunc(s.extensions, func(dir string) bool { return dir == "." || strings.HasPrefix(c.File, dir+"/") })) {
		return "", true
	}
	if app := s.app(c.File); !s.ours[app] {
		return app, false
	}
	return "", false
}

// contractsMissingIn reports a file in a language that is not read that has
// the name: a message, or an address on a server.
func contractsMissingIn(s contractsSpot, f rules.FileInfo, src []byte) bool {
	if s.Form == contractsSends {
		return s.Whole && bytes.Contains(src, []byte(s.Text)) && regexp.MustCompile(`(?:^|[^\w])`+regexp.QuoteMeta(s.Text)+`(?:[^\w]|$)`).Match(src)
	}
	if !contractsMayServe(f.Language) { // a page names an address for itself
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
