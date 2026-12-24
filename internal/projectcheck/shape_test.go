package projectcheck

import (
	"fmt"
	"testing"
)

// goProject is a module with the given directories, each with a package of
// its own, and the files given over them.
func goProject(dirs []string, files map[string]string) map[string]string {
	out := map[string]string{"go.mod": "module example.com/x\n"}
	for _, d := range dirs {
		out[d+"/f.go"] = "package p\n"
	}
	for name, body := range files {
		out[name] = body
	}
	return out
}

func TestShape(t *testing.T) {
	const program = "package main\n\nfunc main() {}\n"
	many := func(n int) (out []string) {
		for i := range n {
			out = append(out, fmt.Sprintf("p%02d", i))
		}
		return out
	}
	importing := func(pkg string) string { return "package p\n\nimport _ \"example.com/x/" + pkg + "\"\n" }
	ring := map[string]string{"p00/f.go": importing("p01"), "p01/f.go": importing("p00")}

	for _, c := range []struct {
		name  string
		files map[string]string
		want  Shape
	}{
		{"a library", goProject(many(2), nil), Shape{Kind: ShapeLibrary, Layered: true, Modules: 1}},
		{"one program", goProject(many(2), map[string]string{"cmd/main.go": program}), Shape{Kind: ShapeMonolith, Layered: true, Programs: 1, Modules: 1}},
		{"one program and five folders", goProject(many(5), map[string]string{"cmd/main.go": program}), Shape{Kind: ShapeModular, Layered: true, Programs: 1, Modules: 1}},
		{"two programs", goProject(many(1), map[string]string{"one/main.go": program, "two/main.go": program}), Shape{Kind: ShapeSeveral, Layered: true, Programs: 2, Modules: 1}},
		// Programs nobody runs as the project: of its tests, its examples and
		// its generators that the build leaves out.
		{"a library with its helpers", goProject(many(2), map[string]string{
			"tests/tool/main.go": program, "examples/hello/main.go": program,
			"gen/gen.go": "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
		}), Shape{Kind: ShapeLibrary, Layered: true, Modules: 1}},
		{"a second module", goProject(many(2), map[string]string{"sub/go.mod": "module example.com/sub\n", "sub/s.go": "package sub\n"}), Shape{Kind: ShapeLibrary, Layered: true, Modules: 2}},
		// Two of 21 folders are under a tenth, two of 20 are a tenth.
		{"a circle in less than a tenth", goProject(many(21), ring), Shape{Kind: ShapeLibrary, Layered: true, Modules: 1}},
		{"a circle in a tenth", goProject(many(20), ring), Shape{Kind: ShapeLibrary, Modules: 1}},
		// Folders whose imports are not read can hold no circle, and do not
		// thin the ones found.
		{"a circle beside unread folders", goProject(many(20), map[string]string{
			"p00/f.go": importing("p01"), "p01/f.go": importing("p00"), "scripts/a.rb": "def a\nend\n",
		}), Shape{Kind: ShapeLibrary, Modules: 1}},
	} {
		got := newProject(t, c.files).run().Shape
		if got == nil || *got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Circles that could not be looked for are not absent.
func TestShape_BlindGraphIsNotLayered(t *testing.T) {
	r := newProject(t, goProject([]string{"a"}, map[string]string{"w.ts": `import b from "@/b"`})).run()
	if r.Shape == nil || r.Shape.Layered {
		t.Fatalf("%+v", r.Shape)
	}
}
