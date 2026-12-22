package resolver

import (
	"strings"
	"testing"
)

// A search with a typo edits the file exactly as the search without the typo
// does. The fuzzy passes matched whole lines, line break included, whatever
// the search said: a block sent without its final line break took the one
// that ends the block's last line, and the next line was glued on ("}.next {").
// double-anchor also took the blank line after a block for the one its search
// had before it, and found a block with blank lines around it ambiguous.
func TestFuzzyPasses_EditAsTheExactMatchDoes(t *testing.T) {
	const block = ".card {\n  color: red;\n  margin: 0 auto;\n  padding: 12px;\n}"
	passes := []struct {
		pass          string
		typo, correct string
	}{
		{
			pass:    "block-anchor",
			typo:    ".card {\n  colour: red;\n  margin: 0 auto;\n  padding: 12px;\n}",
			correct: block,
		},
		{
			pass:    "fuzzy-block",
			typo:    ".card {\n  color: red;\n  margin: 0 autos;",
			correct: ".card {\n  color: red;\n  margin: 0 auto;",
		},
		{
			pass:    "double-anchor",
			typo:    "\n.card {\n  color: red;\n  margin: 0 autos;\n  padding: 12px;\n}",
			correct: "\n" + block,
		},
	}
	files := []struct{ name, text string }{
		{"in the middle", "one\ntwo\n\n" + block + "\n.next {\n  color: blue;\n}\n"},
		{"a blank line after it", "one\ntwo\n\n" + block + "\n\n.next {\n  color: blue;\n}\n"},
		{"no blank line before it", "one\ntwo\n" + block + "\n\n.next {\n  color: blue;\n}\n"},
		{"at the end of the file", "one\n\n" + block + "\n"},
		{"at the end of a file with no final line break", "one\n\n" + block},
	}
	endings := []struct{ name, search, replace string }{
		{"neither ends with a line break", "", ""},
		{"both end with a line break", "\n", "\n"},
		{"only the search does", "\n", ""},
		{"only the replacement does", "", "\n"},
	}
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	for _, p := range passes {
		for _, f := range files {
			for _, e := range endings {
				t.Run(p.pass+"/"+f.name+"/"+e.name, func(t *testing.T) {
					replace := ".card {\n  color: green;\n}" + e.replace
					if strings.HasPrefix(p.correct, "\n") {
						replace = "\n" + replace
					}
					for _, text := range []string{f.text, crlf(f.text)} {
						want, err := ApplySearchReplace([]byte(text), p.correct+e.search, replace)
						if err != nil {
							t.Fatalf("the search without the typo: %v", err)
						}
						got, err := ApplySearchReplace([]byte(text), p.typo+e.search, replace)
						if err != nil {
							t.Fatalf("the search with the typo: %v", err)
						}
						if string(got) != string(want) {
							t.Errorf("file %q\n got %q\nwant %q", text, got, want)
						}
						if _, _, _, pass := forgivingFind(text, p.typo+e.search); pass != p.pass {
							t.Errorf("matched by %q, want %q", pass, p.pass)
						}
					}
				})
			}
		}
	}
}
