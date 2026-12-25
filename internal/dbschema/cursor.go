package dbschema

import (
	"slices"
	"strings"
)

func isName(t token) bool { return t.kind == word || t.kind == quoted }

// textOf is the SQL of the tokens, with one space where there was any.
func textOf(toks []token) string {
	var b strings.Builder
	for i, t := range toks {
		if i > 0 && toks[i-1].end < t.start {
			b.WriteByte(' ')
		}
		b.WriteString(t.text)
	}
	return b.String()
}

// code is the tokens the server reads: without comments, and with what MySQL
// runs out of them in its place.
func code(dialect string, toks []token) []token {
	if !slices.ContainsFunc(toks, func(t token) bool { return t.kind == comment }) {
		return toks
	}
	out := make([]token, 0, len(toks))
	for _, t := range toks {
		switch {
		case t.kind != comment:
			out = append(out, t)
		case executable(t) && !unreached(t) && (dialect == MySQL || dialect == ""):
			before := strings.IndexByte(t.text, '!') + 1
			for before < len(t.text) && isDigit(rune(t.text[before])) {
				before++
			}
			for _, in := range inside(dialect, t, before, len("*/")) {
				if in.kind != comment {
					out = append(out, in)
				}
			}
		}
	}
	return out
}

// unreached reports whether a comment is for the version 999999, which no server
// has: mariadb-dump begins with one that only its client reads.
func unreached(t token) bool {
	return strings.HasPrefix(t.text, "/*!999999") || strings.HasPrefix(t.text, "/*M!999999")
}

// inside is the tokens of a text, with their places in the SQL around it. A
// text that is not closed has none.
func inside(dialect string, t token, before, after int) []token {
	if len(t.text) < before+after {
		return nil
	}
	toks, _ := lexFor(dialect, t.text[before:len(t.text)-after])
	for i := range toks {
		toks[i].start += t.start + before
		toks[i].end += t.start + before
	}
	return toks
}

// closed reports whether every bracket among the tokens has its other half.
func closed(toks []token) bool {
	depth := 0
	for _, t := range toks {
		if t.kind == punct {
			switch t.text {
			case "(":
				depth++
			case ")":
				depth--
			}
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

// splitCommas parts a list at the commas that stand in no brackets of their own.
func splitCommas(toks []token) [][]token {
	var out [][]token
	depth, start := 0, 0
	for i, t := range toks {
		if t.kind != punct {
			continue
		}
		switch t.text {
		case "(", "[":
			depth++
		case ")", "]":
			depth--
		case ",":
			if depth == 0 {
				out = append(out, toks[start:i])
				start = i + 1
			}
		}
	}
	if start < len(toks) {
		out = append(out, toks[start:])
	}
	return out
}

// cursor goes through the tokens of a statement; comments are taken out before.
type cursor struct {
	toks []token
	i    int
}

func (c *cursor) done() bool { return c.i >= len(c.toks) }

// ahead is the token n further on; past the end it is one that is nothing.
func (c *cursor) ahead(n int) token {
	if c.i+n >= len(c.toks) {
		return token{kind: punct}
	}
	return c.toks[c.i+n]
}

func (c *cursor) peek() token { return c.ahead(0) }

func (c *cursor) next() token {
	t := c.peek()
	if !c.done() {
		c.i++
	}
	return t
}

// at reports whether the token n further on is this sign or keyword.
func (c *cursor) at(n int, s string) bool {
	t := c.ahead(n)
	return t.kind == punct && t.text == s || t.is(s)
}

// see reports whether these keywords come next.
func (c *cursor) see(keywords ...string) bool {
	for n, k := range keywords {
		if !c.ahead(n).is(k) {
			return false
		}
	}
	return true
}

// take passes the keywords if they come next, all or none.
func (c *cursor) take(keywords ...string) bool {
	if !c.see(keywords...) {
		return false
	}
	c.i += len(keywords)
	return true
}

func (c *cursor) sign(s string) bool {
	if t := c.peek(); t.kind != punct || t.text != s || c.done() {
		return false
	}
	c.i++
	return true
}

// group passes ( … ) and gives what is in it; one that is not closed goes to
// the end.
func (c *cursor) group() (in []token, ok bool) {
	if !c.sign("(") {
		return nil, false
	}
	start, depth := c.i, 1
	for !c.done() {
		t := c.next()
		if t.kind != punct {
			continue
		}
		switch t.text {
		case "(":
			depth++
		case ")":
			if depth--; depth == 0 {
				return c.toks[start : c.i-1], true
			}
		}
	}
	return c.toks[start:], true
}

// pass passes one token, or ( … ) whole.
func (c *cursor) pass() {
	if _, ok := c.group(); !ok {
		c.next()
	}
}

func (c *cursor) rest() []token {
	rest := c.toks[c.i:]
	c.i = len(c.toks)
	return rest
}
