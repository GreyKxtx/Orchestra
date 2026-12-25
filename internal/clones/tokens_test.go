package clones

import (
	"testing"

	sitter "github.com/smacker/go-tree-sitter"
)

// Two words of a language that count as one would make one text of two.
func TestWords_AreToldApart(t *testing.T) {
	texts := map[string]map[uint32]string{} // by family
	for language, of := range languages {
		g := grammarOf(language)
		if g == nil {
			t.Errorf("no grammar for %s", language)
			continue
		}
		if texts[of[1]] == nil {
			texts[of[1]] = map[uint32]string{}
		}
		for s := range sitter.Symbol(g.lang.SymbolCount()) {
			name, k := g.lang.SymbolName(s), g.kinds[s]
			if k.what == nothing || k.what == list || k.word == wordName || k.word == wordValue {
				continue
			}
			if before, ok := texts[of[1]][k.word]; ok && before != name {
				t.Errorf("%s: %q and %q are one word", language, before, name)
			}
			texts[of[1]][k.word] = name
		}
	}
}
