package rules

import (
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/ckg"
)

// Project is what the checks know of a project. Whoever makes it reads the
// graph first and lets go of it: nothing here goes back to the graph.
type Project struct {
	Root    string
	Files   []FileInfo // with those that are no code: documents, settings
	Lines   int        // of the project's own code
	Imports []ckg.ImportLink
	Funcs   []ckg.Function
	Layers  []string
	// Read reads a file by its path in the project, with the edits that are
	// not on disk yet, and never leads out of the project. Of a file larger
	// than MaxFileBytes it gives more than that many bytes, or it would pass
	// for a whole one.
	Read func(path string) ([]byte, bool)
}

// FileInfo is a file of the project before it is read. Language is "" for what
// is no code.
type FileInfo struct {
	Path, Language, Module      string
	Lines                       int
	Test, Generated, Unreadable bool
}

// own reports a file of the project's own code: what tests it, what is
// generated and markup are not.
func (f FileInfo) own() bool {
	return f.Language != "" && f.Language != "html" && f.Language != "css" && !f.Test && !f.Generated
}

// covers says why a check of these languages cannot look at the project, or
// else which part of it such a check does not see. Both are "" for a check of
// any file.
func (p *Project) covers(langs []string) (unsupported, partial string) {
	if len(langs) == 0 {
		return "", ""
	}
	own, beside := map[string]int{}, false
	total, seen := 0, 0
	for _, f := range p.Files {
		known := slices.Contains(langs, f.Language)
		if !f.own() {
			beside = beside || known
			continue
		}
		own[f.Language] += f.Lines
		total += f.Lines
		if known {
			seen += f.Lines
		}
	}
	// A fixture in a language is no part of the project, unless the project
	// is nothing but such files.
	if seen == 0 && (total > 0 || !beside) {
		return "the project has no code in " + strings.Join(langs, ", "), ""
	}
	if 10*(total-seen) <= total {
		return "", ""
	}
	var others []string
	for l := range own {
		if !slices.Contains(langs, l) {
			others = append(others, l)
		}
	}
	slices.Sort(others)
	return "", "not looked at: " + strings.Join(others, ", ")
}
