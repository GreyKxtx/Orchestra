package ckg

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	sitter "github.com/smacker/go-tree-sitter"
)

// ParseTree parses a file for others than the graph, as the graph reads it: by
// its name, and with what the language has and the grammar has not. Whoever has
// the tree closes it.
func ParseTree(ctx context.Context, file string, src []byte) (*sitter.Tree, error) {
	ext := grammarExt(file)
	if sitterLanguageFor(ext) == nil {
		return nil, fmt.Errorf("there is no grammar for %s", file)
	}
	return parseTree(ctx, ext, src)
}

// parseTree parses a file whose extension is one of grammarExt. What the
// language has and the grammar has not is taken out first, when there are
// errors: the tree is of the same text with some of it blank, and every node is
// where it is in src.
func parseTree(ctx context.Context, ext string, src []byte) (*sitter.Tree, error) {
	parser := sitter.NewParser()
	defer parser.Close()
	parser.SetLanguage(sitterLanguageFor(ext))
	tree, err := parser.ParseCtx(ctx, nil, src)
	if err != nil || !isScript(ext) || !tree.RootNode().HasError() {
		return tree, err
	}
	forms := newForms(ext, src)
	if len(forms) == 0 {
		return tree, nil
	}
	again, err := parser.ParseCtx(ctx, nil, blanked(src, forms))
	if err != nil {
		tree.Close()
		return nil, err
	}
	// What stands in the text of a page is text, and may be what is wrong.
	if code := notInPageText(again.RootNode(), forms); len(code) < len(forms) {
		again.Close()
		if len(code) == 0 {
			return tree, nil
		}
		if again, err = parser.ParseCtx(ctx, nil, blanked(src, code)); err != nil {
			tree.Close()
			return nil, err
		}
	}
	tree.Close()
	return again, nil
}

const (
	jsSpace  = `[\s\v\p{Zs}\x{2028}\x{2029}\x{FEFF}]`
	jsGap    = `(?:` + jsSpace + `|/\*(?:[^*]|\*+[^*/])*\*+/|//[^\n]*\n)*`
	jsString = `(?:"[^"\n]*"|'[^'\n]*')`
	jsPair   = `(?:[\w$]+|` + jsString + `)` + jsGap + `:` + jsGap + jsString + jsGap
)

var (
	// The attributes of an import or a re-export: with { type: "json" }, and
	// assert, as they were called first.
	importAttributes = regexp.MustCompile(`\b(?:from|import)` + jsGap + jsString + jsGap +
		`((?:with|assert)` + jsGap + `\{` + jsGap + `(?:` + jsPair + `(?:,` + jsGap + jsPair + `)*(?:,` + jsGap + `)?)?\})`)
	// export import k = require("x") is read as an import once export is gone.
	exportedRequire = regexp.MustCompile(`\b(export)` + jsGap + `\bimport\b` + jsGap + `(?:type` + jsSpace + jsGap + `)?[\p{L}\p{N}_$]+` + jsGap + `=` + jsGap + `require` + jsGap + `\(`)
)

// newForm is where one of the two forms begins, and what of it is blanked.
type newForm struct{ at, from, to int }

func newForms(ext string, src []byte) []newForm {
	var out []newForm
	forms := []*regexp.Regexp{importAttributes}
	if ext == ".ts" || ext == ".tsx" {
		forms = append(forms, exportedRequire)
	}
	for _, re := range forms {
		for _, m := range re.FindAllSubmatchIndex(src, -1) {
			out = append(out, newForm{m[0], m[2], m[3]})
		}
	}
	slices.SortFunc(out, func(a, b newForm) int { return a.at - b.at })
	return out
}

// blanked is src with blanks for the forms. In a string or a comment they do no
// harm: nobody reads the text from here.
func blanked(src []byte, forms []newForm) []byte {
	out := bytes.Clone(src)
	for _, f := range forms {
		for i := f.from; i < f.to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	return out
}

// notInPageText are the forms, which are in order, that are not in JSX text.
func notInPageText(root *sitter.Node, forms []newForm) []newForm {
	at := sitter.NewTreeCursor(root)
	defer at.Close()
	var out []newForm
	var walk func()
	walk = func() {
		n := at.CurrentNode()
		text := n.Type() == "jsx_text"
		if !text && at.GoToFirstChild() {
			for more := true; more && len(forms) > 0; more = at.GoToNextSibling() {
				if forms[0].at < int(at.CurrentNode().EndByte()) {
					walk()
				}
			}
			at.GoToParent()
		}
		for len(forms) > 0 && forms[0].at < int(n.EndByte()) {
			if !text || forms[0].at < int(n.StartByte()) {
				out = append(out, forms[0])
			}
			forms = forms[1:]
		}
	}
	walk()
	return append(out, forms...)
}

// unescapeJS is what the text between a string's quotes stands for. False: it
// cannot be written as UTF-8, or is no such text.
func unescapeJS(s string) (string, bool) {
	if !strings.Contains(s, `\`) {
		return s, true
	}
	var b strings.Builder
	for s != "" {
		before, rest, escape := strings.Cut(s, `\`)
		b.WriteString(before)
		if !escape {
			break
		}
		if rest == "" {
			return "", false
		}
		r, n := utf8.DecodeRuneInString(rest)
		s = rest[n:]
		digits := ""
		switch r {
		case 'n', 't', 'r', 'b', 'f', 'v', '0':
			b.WriteByte("\n\t\r\b\f\v\x00"[strings.IndexRune("ntrbfv0", r)])
			continue
		case '\n':
			continue
		case '\r':
			s = strings.TrimPrefix(s, "\n")
			continue
		case 'x', 'u':
			size := map[rune]int{'x': 2, 'u': 4}[r]
			if in, ok := strings.CutPrefix(s, "{"); ok && r == 'u' {
				if digits, s, ok = strings.Cut(in, "}"); !ok {
					return "", false
				}
			} else if len(s) < size {
				return "", false
			} else {
				digits, s = s[:size], s[size:]
			}
			v, err := strconv.ParseUint(digits, 16, 32)
			if err != nil || !utf8.ValidRune(rune(v)) {
				return "", false
			}
			r = rune(v)
		}
		b.WriteRune(r)
	}
	return b.String(), true
}
