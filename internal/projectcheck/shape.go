package projectcheck

import (
	"path"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
)

// Kinds of architecture.
const (
	ShapeLibrary  = "library"
	ShapeMonolith = "monolith"
	ShapeModular  = "modular_monolith"
	ShapeSeveral  = "several_programs"
)

// Shape is what kind of project it is.
type Shape struct {
	Kind     string `json:"kind"`
	Layered  bool   `json:"layered"`  // circles hold less than a tenth of the folders
	Programs int    `json:"programs"` // that somebody runs
	Modules  int    `json:"modules"`  // Go modules
}

const (
	// modularFolders is how many folders with code of their own make one
	// program a modular one.
	modularFolders = 5
	// layeredShare: a project is layered while circles hold less than one
	// folder in this many.
	layeredShare = 10
)

// shapeOf says the kind of a project with Go packages, and nil of any other:
// only there are its programs known.
func shapeOf(packages []goPackage, sources []source, findings []arch.Finding, blind bool) *Shape {
	if len(packages) == 0 {
		return nil
	}
	s := &Shape{}
	modules := map[string]bool{}
	for _, p := range packages {
		if p.module != "" {
			modules[p.module] = true
		}
		if p.command && !isExample(p.dir) {
			s.Programs++
		}
	}
	s.Modules = len(modules)

	// read are those of the folders where a circle could have been found.
	folders, read, files := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, f := range sources {
		files[f.Path] = true
		if !f.test && !f.generated && !f.ignored && f.Language != "html" && f.Language != "css" {
			folders[path.Dir(f.Path)] = true
			if ckg.LinksImports(f.Language) {
				read[path.Dir(f.Path)] = true
			}
		}
	}
	// A unit of a circle is a Go package's folder, or a file of another
	// language. A circle is one whether or not it was accepted.
	circled := map[string]bool{}
	for _, f := range findings {
		if f.Kind != arch.KindCycle {
			continue
		}
		for _, unit := range f.Units {
			if files[unit] {
				unit = path.Dir(unit)
			}
			circled[unit] = true
		}
	}
	s.Layered = !blind && len(circled)*layeredShare < len(read)

	switch {
	case s.Programs == 0:
		s.Kind = ShapeLibrary
	case s.Programs > 1:
		s.Kind = ShapeSeveral
	case len(folders) >= modularFolders:
		s.Kind = ShapeModular
	default:
		s.Kind = ShapeMonolith
	}
	return s
}

// isExample reports a program that is there to show how the library is used.
func isExample(dir string) bool {
	for _, part := range strings.Split(dir, "/") {
		if part == "examples" || part == "example" {
			return true
		}
	}
	return false
}
