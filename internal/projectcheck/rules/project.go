package rules

import (
	"path"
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
	// Unseen are the files the check was not shown, or not whole. The run sets
	// it for Done, Holds and a Project check, for each its own.
	Unseen []Unseen
}

// without is the project for a check that did not see some files.
func (p *Project) without(unseen []Unseen) *Project {
	q := *p
	q.Unseen = unseen
	return &q
}

// Unseen is a file a check did not look at, or not at all of it.
type Unseen struct {
	Path     string
	Language string // by the file's name when the graph has none, "" for no code
	Why      string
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

// language is what the file is written in by its name, for code the graph did
// not take in: it leaves out what is too large.
func (f FileInfo) language() string {
	if f.Language != "" {
		return f.Language
	}
	if l := ckg.LanguageFromExt(path.Ext(f.Path)); l != "unknown" {
		return l
	}
	return ""
}

// covers says why a check of these languages cannot look at the project, or
// else which part of it such a check does not see. Both are "" for a check of
// any file. hidden: there is code in them, but none of it can be looked at.
func (p *Project) covers(langs []string) (unsupported, partial string, hidden bool) {
	if len(langs) == 0 {
		return "", "", false
	}
	own, beside := map[string]int{}, false
	total, seen := 0, 0
	for _, f := range p.Files {
		known := slices.Contains(langs, f.Language)
		if !f.Test && !f.Generated && slices.Contains(langs, f.language()) && (f.Unreadable || f.Language == "") {
			hidden = true
			continue
		}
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
	if seen > 0 || total == 0 && beside {
		hidden = false
	} else if !hidden {
		return "the project has no code in " + strings.Join(langs, ", "), "", false
	}
	if 10*(total-seen) <= total {
		return "", "", hidden
	}
	var others []string
	for l := range own {
		if !slices.Contains(langs, l) {
			others = append(others, l)
		}
	}
	slices.Sort(others)
	return "", "not looked at: " + strings.Join(others, ", "), hidden
}
