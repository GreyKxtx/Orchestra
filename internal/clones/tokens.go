package clones

import (
	"context"
	"hash/fnv"
	"slices"
	"strings"
	"sync"
	"time"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/ckg"
)

// The words of a file as they are compared. A name is only a name and a value
// only a value; any other word is a number made of it. The highest bit is set
// for the words of letters. The prints of the repeats are made of these: a
// change here gives every repeat another one.
const (
	wordBreak  uint32 = iota // where text was left out: never equal to anything
	wordName                 // of a variable, a function, a type
	wordValue                // a number, a string, true, nil
	wordKey                  // what a colon or an arrow gives a value to
	firstOther = 16
	letters    = uint32(1) << 31
)

var (
	wordComma = wordOf(",")
	wordColon = wordOf(":")
	wordArrow = wordOf("=>")
	// wordOut ends a block of Python, which has no mark for it.
	wordOut = wordOf("end of block")
)

func wordOf(text string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text))
	w := h.Sum32()&^letters | firstOther
	if c := text[0]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' {
		w |= letters
	}
	return w
}

// grammar is what the kinds of nodes of a language mean here.
type grammar struct {
	lang   *sitter.Language
	family uint64
	kinds  []kind // by symbol
}

type kind struct {
	what  what
	word  uint32 // of a leaf
	named bool   // a bracket is not
	block bool   // it has no mark at its end
}

type what uint8

const (
	node    what = iota
	nothing      // no part of the text: a comment, a line end, a semicolon
	list         // imports and the like: left out, and nothing goes across it
	export       // the same, when it is from another file
	name         // one name, whatever is inside
	text         // one value, but for the code inside
	code         // the code inside a text
)

// languages are the grammars by the graph's name of the language: the
// extension that has the grammar, and the family. Languages of one family
// share their words, and a text may be copied from one to the other.
var languages = map[string][2]string{
	"go": {".go", "go"}, "python": {".py", "python"}, "java": {".java", "java"}, "rust": {".rs", "rust"},
	"typescript": {".ts", "script"}, "tsx": {".tsx", "script"}, "javascript": {".js", "script"}, "jsx": {".jsx", "script"},
	"c": {".c", "c"}, "cpp": {".cpp", "c"}, "csharp": {".cs", "csharp"}, "kotlin": {".kt", "kotlin"},
	"scala": {".scala", "scala"}, "ruby": {".rb", "ruby"}, "php": {".php", "php"}, "elixir": {".ex", "elixir"},
	"swift": {".swift", "swift"},
}

var grammars sync.Map // language → *grammar

func grammarOf(language string) *grammar {
	if g, ok := grammars.Load(language); ok {
		return g.(*grammar)
	}
	of, ok := languages[language]
	if !ok {
		return nil
	}
	lang := ckg.SitterLanguageFor(of[0])
	if lang == nil {
		return nil
	}
	g := &grammar{lang: lang, family: uint64(wordOf(of[1]))}
	for s := range sitter.Symbol(lang.SymbolCount()) {
		named := lang.SymbolType(s) == sitter.SymbolTypeRegular
		k := kindOf(lang.SymbolName(s), named)
		k.named = named
		k.block = language == "python" && lang.SymbolName(s) == "block"
		g.kinds = append(g.kinds, k)
	}
	grammars.Store(language, g)
	return g
}

var (
	lists = []string{
		"import_declaration", "package_clause", "package_declaration", // go, java, scala, swift
		"import_statement", "import_from_statement", "future_import_statement",
		"use_declaration", "extern_crate_declaration", "preproc_include", "using_directive",
		"import_list", "import_header", "package_header", "package_clause", "namespace_use_declaration",
	}
	values = []string{"true", "false", "nil", "null", "none", "undefined", "iota", "null_literal"}
	names  = []string{"name", "constant", "alias", "variable_name", "simple_identifier", "predefined_type",
		"primitive_type", "instance_variable", "class_variable", "global_variable"}
	insides = []string{"interpolation", "template_substitution", "interpolated_expression", "interpolated_identifier"}
)

func kindOf(typ string, named bool) kind {
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(typ, p) })
	}
	switch {
	case strings.TrimSpace(typ) == "" || typ == ";" || named && has("comment"):
		return kind{what: nothing}
	case slices.Contains(values, strings.ToLower(typ)):
		return kind{what: text, word: wordValue}
	case !named:
		return kind{word: wordOf(typ)}
	case slices.Contains(lists, typ):
		return kind{what: list}
	case typ == "export_statement":
		return kind{what: export, word: wordName}
	case slices.Contains(insides, typ):
		return kind{what: code, word: wordName}
	case slices.Contains(names, typ):
		return kind{what: name, word: wordName}
	case has("string", "char_literal", "character_literal", "rune", "regex", "heredoc", "sigil"):
		return kind{what: text, word: wordValue}
	case strings.HasSuffix(typ, "identifier") || strings.HasSuffix(typ, "_type"):
		return kind{word: wordName}
	case has("literal", "number", "integer", "float", "atom", "symbol", "boolean", "text", "quoted"):
		return kind{word: wordValue}
	}
	return kind{word: wordOf(typ)}
}

func (g *grammar) kind(s sitter.Symbol) kind {
	if int(s) < len(g.kinds) {
		return g.kinds[s]
	}
	return kind{what: node} // what the grammar could not read
}

// row is a line with words on it.
type row struct{ line, first int32 }

// item is a piece of the syntax tree on lines of its own: a statement, a
// function, an entry of a list. Items that follow each other under one parent
// can be taken out together.
type item struct{ start, end, parent int32 }

const mostParsing = 10 * time.Second

// read takes the words of a file, and the reason when it cannot.
func (f *Facts) read(g *grammar, src []byte) (unread string) {
	parser := sitter.NewParser()
	defer parser.Close()
	parser.SetLanguage(g.lang)
	ctx, cancel := context.WithTimeout(context.Background(), mostParsing)
	defer cancel()
	tree, err := parser.ParseCtx(ctx, nil, src)
	if err != nil || tree == nil {
		if ctx.Err() != nil {
			return "it takes too long to parse"
		}
		return "it could not be parsed"
	}
	defer tree.Close()
	w := walker{g: g, f: f}
	w.walk(tree.RootNode())
	w.finish()
	return ""
}

type walker struct {
	g    *grammar
	f    *Facts
	open []frame
	next int32 // the number of the next node
}

type frame struct {
	start, id int32
	named     bool
	block     bool
	inText    bool // inside a text, where only code counts
}

// walk goes through the tree without recursion: how deep it is, is up to
// whoever wrote the file.
func (w *walker) walk(root *sitter.Node) {
	c := sitter.NewTreeCursor(root)
	defer c.Close()
	for {
		if w.enter(c.CurrentNode()) && c.GoToFirstChild() {
			continue
		}
		w.leave()
		for !c.GoToNextSibling() {
			if !c.GoToParent() {
				return
			}
			w.leave()
		}
	}
}

// enter takes a node in and says whether to look inside.
func (w *walker) enter(n *sitter.Node) bool {
	k := w.g.kind(n.Symbol())
	fr := frame{start: int32(len(w.f.words)), id: w.next, named: k.named, block: k.block}
	w.next++
	if len(w.open) > 0 {
		fr.inText = w.open[len(w.open)-1].inText
	}
	line := int32(n.StartPoint().Row) + 1
	inside := false
	switch {
	case k.what == nothing:
	case fr.inText:
		if inside = true; k.what == code {
			fr.inText = false
		}
	case k.what == list, k.what == export && n.ChildByFieldName("source") != nil:
		w.add(wordBreak, line)
	case k.what == name:
		w.add(wordName, line)
	case k.what == text:
		w.add(wordValue, line)
		fr.inText, inside = true, true
	case n.ChildCount() > 0:
		inside = true
	case n.EndByte() > n.StartByte() && !n.IsError(): // a word that is missing has no length
		w.add(k.word, line)
	}
	w.open = append(w.open, fr)
	return inside
}

func (w *walker) add(word uint32, line int32) {
	f := w.f
	if last := len(f.words) - 1; last >= 0 && (word == wordColon || word == wordArrow) && (f.words[last] == wordName || f.words[last] == wordValue) {
		f.words[last] = wordKey
	}
	if word != wordBreak && (len(f.rows) == 0 || f.rows[len(f.rows)-1].line != line) {
		f.rows = append(f.rows, row{line: line, first: int32(len(f.words))})
	}
	f.words = append(f.words, word)
}

func (w *walker) leave() {
	fr := w.open[len(w.open)-1]
	w.open = w.open[:len(w.open)-1]
	f := w.f
	if fr.block && len(f.words) > int(fr.start) {
		f.words = append(f.words, wordOut) // on the line of the last one
	}
	end := int32(len(f.words))
	if !fr.named || fr.start == end || len(w.open) == 0 || !f.startsRow(fr.start) {
		return
	}
	it := item{start: fr.start, end: end, parent: w.open[len(w.open)-1].id}
	// Of nodes with the same words the outer one is the statement.
	if last := len(f.items) - 1; last >= 0 && f.items[last].start == it.start && f.items[last].end == it.end {
		f.items[last] = it
		return
	}
	f.items = append(f.items, it)
}

func (f *Facts) startsRow(word int32) bool {
	i := f.rowOf(word)
	return i >= 0 && f.rows[i].first == word
}

// rowOf is the index of the row a word is on.
func (f *Facts) rowOf(word int32) int {
	i, found := slices.BinarySearchFunc(f.rows, word, func(r row, word int32) int { return int(r.first) - int(word) })
	if !found {
		i--
	}
	return i
}

// finish keeps the items that end with their line, the comma after them
// included, in the order they start, the outer before the inner.
func (w *walker) finish() {
	f, total := w.f, int32(len(w.f.words))
	ends := func(at int32) bool {
		for at < total && f.words[at] == wordOut {
			at++
		}
		return at == total || f.words[at] == wordBreak || f.startsRow(at)
	}
	kept := f.items[:0]
	for _, it := range f.items {
		if !ends(it.end) {
			if f.words[it.end] != wordComma || !ends(it.end+1) {
				continue
			}
			it.end++
		}
		kept = append(kept, it)
	}
	slices.SortStableFunc(kept, func(a, b item) int {
		if a.start != b.start {
			return int(a.start) - int(b.start)
		}
		return int(b.end) - int(a.end)
	})
	f.items = slices.Clip(kept)
	f.words, f.rows = slices.Clip(f.words), slices.Clip(f.rows)
}
