// Package excludes says what exclude_dirs leaves out of a project: for the code
// graph, which applies it, and for the settings, which ask what a new entry
// could take out of sight. It is a leaf: standard library only.
package excludes

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// always are the directories no scan enters, whatever the settings say.
var always = []string{".git", "vendor", "node_modules", "dist", "build", ".orchestra"}

// List is what is left out. An entry that is a name matches a directory or a
// file of that name anywhere, a path that place under the root; both may be
// globs.
type List []string

// New is exclude_dirs together with what is always left out.
func New(dirs []string) List {
	l := slices.Clone(List(always))
	for _, e := range dirs {
		e = strings.Trim(filepath.ToSlash(strings.TrimSpace(e)), "/")
		if e != "" && !strings.HasPrefix(e, "!") {
			l = append(l, e)
		}
	}
	return l
}

// Match reports whether an entry names the path itself. That a directory above
// it is left out is not asked.
func (l List) Match(rel string) bool {
	base := path.Base(rel)
	return slices.ContainsFunc(l, func(e string) bool {
		subject := base
		if strings.Contains(e, "/") {
			subject = rel
		}
		ok, _ := path.Match(e, subject)
		return ok || e == subject
	})
}

// Hides reports whether the path is left out, by itself or with a directory
// above it.
func (l List) Hides(rel string) bool {
	for i, c := range rel {
		if c == '/' && l.Match(rel[:i]) {
			return true
		}
	}
	return l.Match(rel)
}

// MayHide reports whether l can leave out something of a folder that was does
// not: the folder, one above it, or anything inside, be it there today or not.
// It goes by the entries alone, and where they do not settle it the answer is
// yes.
func (l List) MayHide(folder string, was List) bool {
	if folder != "." && was.Hides(folder) {
		return false
	}
	return slices.ContainsFunc(l, func(e string) bool {
		return !slices.Contains(was, e) && !was.covers(e) && reaches(e, folder)
	})
}

// covers reports whether all that an entry can match is left out already: l
// hides a directory that every such path is in, or the name they all have.
func (l List) covers(entry string) bool {
	parts := strings.Split(entry, "/")
	plain := true // so far the entry is one place, not a pattern
	for i, part := range parts {
		if strings.Contains(part, "[") {
			return false // a class may match a slash: what follows is no part of its own
		}
		if strings.ContainsAny(part, `*?\`) {
			plain = false
			continue
		}
		if plain && len(parts) > 1 && l.Match(strings.Join(parts[:i+1], "/")) || l.names(part) {
			return true
		}
	}
	return false
}

// names reports whether a name is left out wherever it is.
func (l List) names(name string) bool {
	return slices.ContainsFunc(l, func(e string) bool {
		ok, _ := path.Match(e, name)
		return !strings.Contains(e, "/") && (ok || e == name)
	})
}

// reaches reports whether an entry can match the folder, one above it, or
// something inside.
func reaches(entry, folder string) bool {
	if !strings.Contains(entry, "/") || folder == "." {
		return true // a name is of any depth
	}
	parts, at := strings.Split(entry, "/"), strings.Split(folder, "/")
	for i := range min(len(parts), len(at)) {
		if strings.Contains(parts[i], "[") {
			return true // a class may match a slash, and then the parts are others
		}
		if ok, err := path.Match(parts[i], at[i]); !ok && err == nil {
			return false
		}
	}
	return true
}
