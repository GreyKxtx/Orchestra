package projectcheck

import (
	"context"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/ckg"
)

func TestMeasure_OnlyOwnUnreadCodeCapsArch(t *testing.T) {
	for _, c := range []struct {
		name, file, body, score string
	}{
		{"a fixture", "testdata/x.rs", "fn x() {}\n", "10.0"},
		{"a generated file", "a/x.pb.rs", "fn x() {}\n", "10.0"},
		{"the project's own file", "a/x.rs", "fn x() {}\n", "8.0"},
	} {
		r := newProject(t, map[string]string{"go.mod": "module example.com/x\n", "a/a.go": "package a\n", c.file: c.body}).run()
		if got := category(t, r.Categories, CategoryArch); shown(got.Score) != c.score || got.Partial != (c.score == "8.0") {
			t.Errorf("%s: score %s, %+v", c.name, shown(got.Score), got)
		}
	}
}

// measured marks a project of which the graph has more files than can be read:
// those listed and not written stand for them.
func measured(t *testing.T, files map[string]string, listed ...string) *Report {
	t.Helper()
	p := newProject(t, files)
	var list []ckg.ProjectFile
	for _, f := range listed {
		list = append(list, ckg.ProjectFile{Path: f, Language: "go", Module: "example.com/x"})
	}
	sources, err := readSources(context.Background(), p.root, list)
	if err != nil {
		t.Fatal(err)
	}
	r := &Report{}
	r.measure(sources, 0)
	return r
}

// What could not be read is not taken for empty.
func TestMeasure_UnreadableFiles(t *testing.T) {
	files := map[string]string{
		"a/a.go": "// Package a does a.\npackage a\n", "c/c.go": "// Package c does c.\npackage c\n",
		"cmd/main.go": "// Command cmd runs.\npackage main\n",
	}
	// A package of which nothing was read is in no share and is no program; a
	// file of a package partly read may have held its description.
	r := measured(t, files, "a/a.go", "b/b.go", "c/c.go", "c/more.go", "cmd/main.go")
	docs := category(t, r.Categories, CategoryDocs)
	if shown(docs.Score) != "8.0" || !docs.Partial || docs.Counts["packages"] != 3 || docs.Counts["without_docs"] != 0 {
		t.Errorf("docs: %s, %+v", shown(docs.Score), docs)
	}
	// Whether there is a test is told by the names.
	if tests := category(t, r.Categories, CategoryTests); tests.Counts["packages"] != 4 {
		t.Errorf("tests: %+v", tests)
	}
	if r.Shape == nil || r.Shape.Programs != 1 {
		t.Errorf("shape: %+v", r.Shape)
	}

	r = measured(t, nil, "a/a.go", "cmd/main.go")
	if d := category(t, r.Categories, CategoryDocs); d.State != StateUnchecked || d.Score != nil {
		t.Errorf("nothing read, docs: %s, %+v", shown(d.Score), d)
	}
	if r.Shape != nil {
		t.Errorf("nothing read, shape: %+v", r.Shape)
	}
}

// The marks of Go packages speak for the project when Go is half of its own
// code or more.
func TestMeasure_GoIsTheSmallerPart(t *testing.T) {
	const helper = "// Package h helps.\npackage h\n\nfunc H() {}\n" // 4 lines
	ts := func(lines int) string { return strings.Repeat("export {}\n", lines) }
	for _, c := range []struct {
		name   string
		files  map[string]string
		marked bool
	}{
		{"a helper of a TypeScript project", map[string]string{"h/h.go": helper, "src/a.ts": ts(40)}, false},
		{"a Go project with a smaller TypeScript part", map[string]string{"h/h.go": helper, "src/a.ts": ts(2)}, true},
		{"half and half", map[string]string{"h/h.go": helper, "src/a.ts": ts(4)}, true},
		{"just under half", map[string]string{"h/h.go": helper, "src/a.ts": ts(5)}, false},
		// Tests, what is generated and markup are nobody's share.
		{"beside much that does not count", map[string]string{
			"h/h.go": helper, "src/a.test.ts": ts(40), "src/a.gen.ts": ts(40), "web/a.css": strings.Repeat("a{}\n", 40),
		}, true},
	} {
		c.files["go.mod"] = "module example.com/x\n"
		r := newProject(t, c.files).run()
		for _, name := range []string{CategoryTests, CategoryDocs} {
			if got := category(t, r.Categories, name); (got.Score != nil) != c.marked {
				t.Errorf("%s: %s: %s, %+v", c.name, name, shown(got.Score), got)
			}
		}
		if (r.Shape != nil) != c.marked {
			t.Errorf("%s: shape %+v", c.name, r.Shape)
		}
	}
}
