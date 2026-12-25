package ckg

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/protocol"
)

// ValidateSyntax parses content with tree-sitter and rejects files that contain
// ERROR or MISSING nodes. Returns nil when the extension has no CKG grammar
// (gate skipped) or when content is syntactically OK.
func ValidateSyntax(relPath string, content []byte) error {
	return ValidateEdit(relPath, nil, content)
}

// ValidateEdit is ValidateSyntax for a file that was there: only an error it
// did not have before refuses it. An error is told from another by its token
// and the text of its line. Where its line was edited, one of the same token that
// is gone from the same place is taken for the same: between the same two lines
// that the edit left alone.
func ValidateEdit(relPath string, before, content []byte) error {
	ext := grammarExt(relPath)
	lines := map[string]int{}
	problems := syntaxProblems(ext, content, lines)
	if len(problems) == 0 {
		return nil
	}
	had, gone := map[syntaxKey]int{}, map[syntaxPlace]int{}
	was, is := unchangedAbove(before, content)
	beforeProblems := syntaxProblems(ext, before, lines)
	for _, p := range beforeProblems {
		had[p.key]++
	}
	problems = slices.DeleteFunc(problems, func(p syntaxProblem) bool {
		if had[p.key] == 0 {
			return false
		}
		had[p.key]--
		return true
	})
	for _, p := range beforeProblems { // what is left in had is gone
		if had[p.key] > 0 {
			had[p.key]--
			gone[syntaxPlace{p.key.token, was[p.line-1]}]++
		}
	}
	at := slices.IndexFunc(problems, func(p syntaxProblem) bool {
		place := syntaxPlace{p.key.token, is[p.line-1]}
		gone[place]--
		return gone[place] < 0
	})
	if at < 0 {
		return nil
	}
	problem, line := problems[at], problems[at].line
	rel := filepath.ToSlash(strings.TrimSpace(relPath))
	msg := fmt.Sprintf("syntax error at line %d — fix your patch before staging", line)
	return protocol.NewError(protocol.SyntaxError, msg, map[string]any{
		"path": rel,
		"line": line,
		"node": problem.node,
	})
}

type syntaxProblem struct {
	node string
	line int
	key  syntaxKey
}

// syntaxKey is the same for the same problem in another version of the file.
type syntaxKey struct {
	token string
	text  int // the number of its line's text
}

// syntaxPlace is a token below a line that both versions have.
type syntaxPlace struct {
	token string
	above int
}

// unchangedAbove gives each line of the two versions the number of the nearest
// line, itself or above it, whose text each of them has exactly once. 0: none.
func unchangedAbove(before, after []byte) (was, is []int) {
	type seen struct{ before, after, id int }
	texts := map[string]*seen{}
	split := func(src []byte, count func(*seen)) []*seen {
		var out []*seen
		for _, line := range bytes.Split(src, []byte("\n")) {
			text := string(bytes.TrimSpace(line))
			if texts[text] == nil {
				texts[text] = &seen{id: len(texts) + 1}
			}
			count(texts[text])
			out = append(out, texts[text])
		}
		return out
	}
	b, a := split(before, func(s *seen) { s.before++ }), split(after, func(s *seen) { s.after++ })
	above := func(lines []*seen) []int {
		out, last := make([]int, len(lines)), 0
		for i, l := range lines {
			if l.before == 1 && l.after == 1 {
				last = l.id
			}
			out[i] = last
		}
		return out
	}
	return above(b), above(a)
}

// syntaxProblems lists what tree-sitter could not parse: each missing token,
// and of what it made an error of each token it could not place, so that a
// broken file still shows what else breaks in it.
//
// A missing token is NOT a node of type "MISSING" — tree-sitter flags it on
// the node while Type() reports the token that should have been there ("}"
// for an unclosed brace). Matching on the type name meant the entire
// missing-token half of this check never fired, so the gate passed every file
// whose only fault was something left out. IsMissing is the flag that asks
// the question properly.
//
// HasError short-circuits whole subtrees that parsed cleanly, which matters
// on large files: without it every node is visited even when nothing is wrong.
//
// ids gives the text of a line its number, for two versions to compare.
func syntaxProblems(ext string, content []byte, ids map[string]int) []syntaxProblem {
	if sitterLanguageFor(ext) == nil || len(content) == 0 {
		return nil
	}
	tree, err := parseTree(context.Background(), ext, content)
	if err != nil || tree == nil {
		return nil
	}
	defer tree.Close()
	if !tree.RootNode().HasError() {
		return nil
	}
	lines := bytes.Split(content, []byte("\n"))
	of := map[int]int{} // a line → its number
	var out []syntaxProblem
	note := func(n *sitter.Node) {
		row := int(n.StartPoint().Row)
		id, known := of[row]
		if !known {
			text := ""
			if row < len(lines) {
				text = string(bytes.TrimSpace(lines[row]))
			}
			if id, known = ids[text]; !known {
				id = len(ids)
				ids[text] = id
			}
			of[row] = id
		}
		token := n.Type()
		if n.IsMissing() {
			token = "missing " + token
		}
		out = append(out, syntaxProblem{node: n.Type(), line: row + 1, key: syntaxKey{token, id}})
	}
	cur := sitter.NewTreeCursor(tree.RootNode())
	defer cur.Close()
	var walk func(inError bool)
	walk = func(inError bool) {
		n := cur.CurrentNode()
		broken := n.Type() == "ERROR"
		had := len(out)
		if !broken && !n.HasError() && !n.IsMissing() {
			if inError && n.ChildCount() == 0 {
				note(n)
			}
			return
		}
		if cur.GoToFirstChild() {
			for more := true; more; more = cur.GoToNextSibling() {
				walk(broken)
			}
			cur.GoToParent()
		}
		if n.IsMissing() || broken && len(out) == had {
			note(n)
		}
	}
	walk(false)
	return out
}
