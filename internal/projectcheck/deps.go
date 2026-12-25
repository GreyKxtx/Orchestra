package projectcheck

import (
	"path"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
)

// DepsOf turns resolved imports into dependencies of units. An import that is
// meant for a place where nothing is yet counts as one that leads there.
func DepsOf(links []ckg.ImportLink) []arch.Dep {
	var out []arch.Dep
	for _, l := range links {
		if d, ok := depOf(l); ok {
			out = append(out, d)
		}
	}
	return out
}

// depOf names the states that make a dependency. Any other, one still to be
// invented too, makes none: a link may be refused for what is said here.
func depOf(l ckg.ImportLink) (arch.Dep, bool) {
	switch l.State {
	case ckg.ImportLinked, ckg.ImportUnresolved:
	default:
		return arch.Dep{}, false
	}
	if l.Target == "" {
		return arch.Dep{}, false
	}
	from := l.File
	if l.Language == "go" {
		from = path.Dir(l.File)
	}
	return arch.Dep{
		From: from, To: l.Target, At: arch.Place{File: l.File, Line: l.Line},
		TypeOnly: l.TypeOnly, Lazy: l.Lazy, Test: isTestFile(l.File),
	}, true
}
