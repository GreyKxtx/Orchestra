package projectdoc_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/projectdoc"
)

// The store says which file the model reads; memory is what reads it.
func TestRead_FollowsTheNamesMemoryReads(t *testing.T) {
	root := t.TempDir()
	for _, name := range memory.FallbackNames {
		if err := os.WriteFile(filepath.Join(root, name), []byte("text of "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range memory.FallbackNames {
		st, err := projectdoc.Open(root).Read()
		if err != nil {
			t.Fatal(err)
		}
		if _, read := memory.FindProjectInstructions(root); st.File != read || st.File != name {
			t.Errorf("the store says %q, memory reads %q", st.File, read)
		}
		if !slices.Equal(st.Shadowed, memory.FallbackNames[i+1:]) {
			t.Errorf("beside %s: %v", name, st.Shadowed)
		}
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// The two choose by the same rule, whatever the files have.
func TestRead_ChoosesTheFileMemoryReads(t *testing.T) {
	texts := []string{"", "## About\n\n## Stack\n", "# Title\n\n## About\n", "text", projectdoc.Marker + "\n# Title\n\n## About\n"}
	const cases = 5 * 5 * 5 * 5
	for i := range cases {
		root, n, have := t.TempDir(), i, []string{}
		for _, name := range memory.FallbackNames {
			text := texts[n%5]
			n /= 5
			have = append(have, text)
			if text == "" {
				continue
			}
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		st, err := projectdoc.Open(root).Read()
		if err != nil {
			t.Fatal(err)
		}
		if _, read := memory.FindProjectInstructions(root); st.File != read {
			t.Errorf("%q: the store says %q, memory reads %q", have, st.File, read)
		}
	}
}

// Texts a person does not write on purpose and an editor or an import makes.
func TestRead_OddTextsAreJudgedAsMemoryDoes(t *testing.T) {
	const bom = "\ufeff"
	texts := map[string]string{
		"an indented line":        "    # indented",
		"a tab":                   "\n\n\t# indented\n",
		"a small indent":          "  # Title\n",
		"a mark after a line":     "\n" + bom + "# Title",
		"two marks":               bom + bom + "# Title",
		"two marks and no text":   bom + bom,
		"a mark in a line":        "# Title\n" + bom + "\n",
		"a space and a mark":      " " + bom + "## About\n",
		"imports a title":         "@import title.md",
		"imports bare topics":     "# Mine\n@import bare.md",
		"imports an adopted one":  "@import adopted.md",
		"imports text":            "@import text.md",
		"imports nothing there":   "@import missing.md",
		"imports a title in ours": projectdoc.Marker + "\n## About\n\n@import title.md\n",
	}
	for name, text := range texts {
		for _, fallback := range []string{"", "# Claude", "RULES", "@import title.md", "    # indented"} {
			for _, file := range []string{"ORCHESTRA.md", "AGENTS.md"} {
				root := t.TempDir()
				for n, s := range map[string]string{file: text, "CLAUDE.md": fallback,
					"title.md": "# Only a title", "bare.md": "## About\n\n## Stack\n", "adopted.md": projectdoc.Marker + "\n## About\n", "text.md": "Text."} {
					if err := os.WriteFile(filepath.Join(root, n), []byte(s), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				st, err := projectdoc.Open(root).Read()
				if err != nil {
					t.Fatal(err)
				}
				if _, read := memory.FindProjectInstructions(root); st.File != read {
					t.Errorf("%s in %s beside %q: the store says %q, memory reads %q", name, file, fallback, st.File, read)
				}
			}
		}
	}
}

// An indented line is code, and a file that imports only headings says no more
// than they do.
func TestRead_IndentAndImport(t *testing.T) {
	for text, want := range map[string]string{"    # indented": "ORCHESTRA.md", "@import docs.md": "CLAUDE.md"} {
		root := t.TempDir()
		for n, s := range map[string]string{"ORCHESTRA.md": text, "docs.md": "# Only a title", "CLAUDE.md": "RULES"} {
			if err := os.WriteFile(filepath.Join(root, n), []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if st, err := projectdoc.Open(root).Read(); err != nil || st.File != want {
			t.Errorf("%q: %q, %v", text, st.File, err)
		}
		if _, read := memory.FindProjectInstructions(root); read != want {
			t.Errorf("%q: memory reads %q", text, read)
		}
	}
}
