package projectcheck

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
)

// whyUnplaced names the imports of a boundary's from side that nobody can say
// the target of: any of them may lead into the other side. outputs are the
// folders under the boundary that hold code which was not read.
func whyUnplaced(root string, b arch.Boundary, links []ckg.ImportLink, outputs []string) (out []string) {
	const most = 3
	sides := []string{b.From, b.To}
	had := map[string]bool{}
	for _, l := range links {
		if l.State == ckg.ImportLinked || l.State == ckg.ImportExternal || isTestFile(l.File) ||
			sideOf(unitOf(l.File, l.Language), sides) != 0 || leadsElsewhere(root, sides, l, outputs) {
			continue
		}
		at := fmt.Sprintf("%q at %s:%d", l.Raw, l.File, l.Line)
		if had[at] {
			continue
		}
		if had[at] = true; len(had) <= most {
			if l.State == ckg.ImportUnknown {
				out = append(out, "an import statement could not be read: "+at)
			} else {
				out = append(out, "nobody can say where an import leads: "+at)
			}
		}
	}
	if n := len(had) - most; n > 0 {
		out = append(out, fmt.Sprintf("%d more such imports", n))
	}
	return out
}

// leadsElsewhere reports a relative import whose path alone shows that it does
// not lead into the other side, be there a file or not.
func leadsElsewhere(root string, sides []string, l ckg.ImportLink, outputs []string) bool {
	raw, _, _ := strings.Cut(l.Raw, "?")
	var target, through string
	switch {
	case l.Language == "go" || !strings.HasPrefix(raw, "."):
		return false
	case l.Language == "python":
		module := strings.TrimLeft(raw, ".")
		up := strings.Repeat("../", len(raw)-len(module)-1)
		target = path.Join(path.Dir(l.File), up, strings.ReplaceAll(module, ".", "/"))
		// The name may be a module of the package, or something in it.
		if l.Name != "" && l.Name != "*" {
			through, target = target, path.Join(target, l.Name)
		}
	case raw == "." || raw == ".." || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../"):
		target = path.Join(path.Dir(l.File), raw)
	default:
		return false
	}
	// The way may leave the project and come back by the name of its folder.
	target, ok := inProject(root, target)
	if !ok {
		return true
	}
	// Some disks tell no letter case apart.
	low := []string{strings.ToLower(sides[0]), strings.ToLower(sides[1])}
	into := func(p string) bool {
		p = strings.ToLower(p)
		stem := strings.TrimSuffix(p, path.Ext(p))
		return sideOf(p, low) == 1 || strings.HasPrefix(low[1], p+".") || strings.HasPrefix(low[1], stem+".")
	}
	if into(target) || target == "." || under(low[1], strings.ToLower(target)) || through != "" && into(through) {
		return false
	}
	// Code that others use is no mere output, and nobody read it.
	if slices.ContainsFunc(outputs, func(o string) bool { return under(strings.ToLower(target), strings.ToLower(o)) }) {
		return false
	}
	return !throughLink(root, target)
}

func inProject(root, rel string) (string, bool) {
	if rel != ".." && !strings.HasPrefix(rel, "../") {
		return rel, true
	}
	back, err := filepath.Rel(root, filepath.Join(root, filepath.FromSlash(rel)))
	back = filepath.ToSlash(back)
	return back, err == nil && back != ".." && !strings.HasPrefix(back, "../")
}

// throughLink reports a link on the way: the path does not show where it leads.
func throughLink(root, rel string) bool {
	for p := rel; p != "."; p = path.Dir(p) {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p)))
		if err == nil && info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return true
		}
	}
	return false
}
