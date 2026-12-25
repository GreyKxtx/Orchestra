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
