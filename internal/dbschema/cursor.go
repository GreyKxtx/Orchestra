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

func withoutComments(toks []token) []token {
	if !slices.ContainsFunc(toks, func(t token) bool { return t.kind == comment }) {
		return toks
	}
	out := make([]token, 0, len(toks))
	for _, t := range toks {
		if t.kind != comment {
			out = append(out, t)
		}
	}
	return out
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
