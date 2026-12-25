package ckg

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A name can be declared in several files of a Go package, of which a build
// takes one: open_windows.go and open_linux.go, or files with build tags.
func TestGraph_ANameDeclaredPerBuildIsInEachFile(t *testing.T) {
	t.Skip("a known fault: nodes.fqn is unique, so the file saved last has the only row; to be fixed with a new schema")

	files := map[string]string{
		"go.mod":         "module ex.com/m\n",
		"os/a_linux.go":  "package os\n\nfunc Open() { onLinux() }\n\nfunc onLinux() {}\n",
		"os/b_tagged.go": "//go:build windows\n\npackage os\n\nfunc Open() { onWindows() }\n\nfunc onWindows() {}\n",
		"use/u.go":       "package use\n\nimport \"ex.com/m/os\"\n\nfunc U() { os.Open() }\n",
	}
	const linux, tagged = "os/a_linux.go", "os/b_tagged.go"
	for _, c := range []struct {
		name, edit, content string // an edit without content deletes the file
		want                []string
	}{
		{"as it is", "", "", []string{linux, tagged}},
		{"the first goes on without it", linux, "package os\n", []string{tagged}},
		{"the last goes on without it", tagged, "//go:build windows\n\npackage os\n", []string{linux}},
		{"the first is deleted", linux, "", []string{tagged}},
		{"the last is deleted", tagged, "", []string{linux}},
		{"one is edited", linux, files[linux] + "\nfunc more() {}\n", []string{linux, tagged}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _, orch := indexTree(t, files)
			switch {
			case c.edit == "":
			case c.content == "":
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(c.edit))); err != nil {
					t.Fatal(err)
				}
			default:
				writeTree(t, root, map[string]string{c.edit: c.content})
			}
			update(t, orch)

			spans, err := orch.SymbolSpans(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var in []string
			for _, s := range spans {
				if s.FQN == "ex.com/m/os.Open" {
					in = append(in, s.File)
				}
			}
			if !slices.Equal(in, c.want) {
				t.Errorf("Open is in %q, want %q", in, c.want)
			}
			// Each one's own calls, and who calls the name, whichever is built.
			links := callLinks(t, context.Background(), orch)
			for _, file := range c.want {
				own := map[string]string{linux: "onLinux", tagged: "onWindows"}[file]
				if call := "ex.com/m/os.Open (" + file + ") calls ex.com/m/os." + own + " (" + file + "), linked"; !slices.Contains(links, call) {
					t.Errorf("no %q in %q", call, links)
				}
			}
			if !slices.ContainsFunc(links, func(l string) bool {
				return l == "ex.com/m/use.U (use/u.go) calls ex.com/m/os.Open ("+c.want[0]+"), linked"
			}) {
				t.Errorf("U's call is not linked to the one of %s: %q", c.want[0], links)
			}
		})
	}
}
