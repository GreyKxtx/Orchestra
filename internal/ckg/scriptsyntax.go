package ckg

import (
	"bytes"
	"context"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	sitter "github.com/smacker/go-tree-sitter"
)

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
	plain := withoutNewForms(ext, src)
	if plain == nil {
		return tree, nil
	}
	again, err := parser.ParseCtx(ctx, nil, plain)
	if err != nil {
		tree.Close()
		return nil, err
	}
	tree.Close()
	return again, nil
}

const (
	jsGap    = `(?:\s|/\*(?:[^*]|\*+[^*/])*\*+/|//[^\n]*\n)*`
	jsString = `(?:"[^"\n]*"|'[^'\n]*')`
	jsPair   = `(?:[\w$]+|` + jsString + `)` + jsGap + `:` + jsGap + jsString + jsGap
)

var (
	// The attributes of an import or a re-export: with { type: "json" }, and
	// assert, as they were called first.
	importAttributes = regexp.MustCompile(`\b(?:from|import)` + jsGap + jsString + jsGap +
		`((?:with|assert)` + jsGap + `\{` + jsGap + `(?:` + jsPair + `(?:,` + jsGap + jsPair + `)*(?:,` + jsGap + `)?)?\})`)
	// export import k = require("x") is read as an import once export is gone.
	exportedRequire = regexp.MustCompile(`\b(export)` + jsGap + `\bimport\b` + jsGap + `(?:type\s` + jsGap + `)?[\p{L}\p{N}_$]+` + jsGap + `=` + jsGap + `require` + jsGap + `\(`)
)

// withoutNewForms blanks the two forms, or returns nil when there are none.
// In a string or a comment blanks do no harm: nobody reads the text from here.
func withoutNewForms(ext string, src []byte) []byte {
	var out []byte
	blank := func(re *regexp.Regexp) {
		for _, m := range re.FindAllSubmatchIndex(src, -1) {
			if out == nil {
				out = bytes.Clone(src)
			}
			for i := m[2]; i < m[3]; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
		}
	}
	blank(importAttributes)
	if ext == ".ts" || ext == ".tsx" {
		blank(exportedRequire)
	}
	return out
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
