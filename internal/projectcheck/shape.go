package projectcheck

import (
	"path"
	"slices"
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
	Layered  bool   `json:"layered"`  // five folders or more, circles in less than a tenth
	Programs int    `json:"programs"` // that somebody runs
	Modules  int    `json:"modules"`  // Go modules
}

const (
	// modularFolders is how many folders with code of their own, its imports
	// read, make one program a modular one, and are enough to speak of layers.
	modularFolders = 5
	// layeredShare: a project is layered while circles hold less than one
	// folder in this many.
	layeredShare = 10
)

// shapeOf says the kind of a project by its Go packages, and nil when there are
// none to judge by or nothing of them was read: only they tell its programs.
func shapeOf(packages []goPackage, sources []source, findings []arch.Finding, blind bool) *Shape {
	if !slices.ContainsFunc(packages, func(p goPackage) bool { return p.read }) {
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

	// read are the folders with code of their own whose imports are read: only
	// there could a circle have been found, so they, not every folder with
	// code, are what layers and modules are counted among.
	read, files := map[string]bool{}, map[string]bool{}
	for _, f := range sources {
		files[f.Path] = true
		if f.own() && !f.ignored && ckg.LinksImports(f.Language) {
			read[path.Dir(f.Path)] = true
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
			if read[unit] {
				circled[unit] = true
			}
		}
	}
	enough := len(read) >= modularFolders
	s.Layered = !blind && enough && len(circled)*layeredShare < len(read)

	switch {
	case s.Programs == 0:
		s.Kind = ShapeLibrary
	case s.Programs > 1:
		s.Kind = ShapeSeveral
	case enough:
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
