package cifiles

import "strings"

// answer is what is known of a condition before the run.
type answer int

const (
	no answer = iota
	maybe
	yes
)

// value is a part of a condition: a text that is known, or the name of what is not.
type value struct {
	text  string
	known bool
	name  string
}

func (v value) answer() answer {
	switch {
	case !v.known:
		return maybe
	case v.text == "" || v.text == "false" || v.text == "0":
		return no
	}
	return yes
}

func (a answer) value() value {
	return map[answer]value{no: {known: true}, maybe: {}, yes: {text: "true", known: true}}[a]
}

func (a answer) not() answer { return yes - a }

// condition reads the "if" of GitHub and GitLab, which are close enough. What
// it does not understand is maybe.
type condition struct {
	rest string
	look func(name string) (string, bool)
	deep int
	bad  bool
}

const longCondition = 4 << 10

func ask(text string, look func(name string) (string, bool)) answer {
	if len(text) > longCondition {
		return maybe
	}
	text = strings.NewReplacer("${{", " ", "}}", " ").Replace(text)
	c := condition{rest: text, look: look}
	a := c.or().answer()
	c.space()
	if c.bad || c.rest != "" {
		return maybe
	}
	return a
}

func (c *condition) space() { c.rest = strings.TrimLeft(c.rest, " \t\r\n") }

func (c *condition) take(sign string) bool {
	c.space()
	rest, ok := strings.CutPrefix(c.rest, sign)
	if ok {
		c.rest = rest
	}
	return ok
}

func (c *condition) or() value {
	v := c.and()
	for !c.bad && c.take("||") {
		v = max(v.answer(), c.and().answer()).value()
	}
	return v
}

func (c *condition) and() value {
	v := c.compare()
	for !c.bad && c.take("&&") {
		v = min(v.answer(), c.compare().answer()).value()
	}
	return v
}

func (c *condition) compare() value {
	left := c.operand()
	for _, sign := range []string{"==", "!=", "=~", "!~"} {
		if c.bad || !c.take(sign) {
			continue
		}
		right := c.operand()
		a := maybe
		switch {
		case sign[1] == '~':
			if left.known && left.text == "" { // nothing is like no pattern
				a = no
			}
		case left.known && right.known:
			a = no
			if strings.EqualFold(left.text, right.text) {
				a = yes
			}
		}
		if sign[0] == '!' {
			a = a.not()
		}
		return a.value()
	}
	return left
}

func (c *condition) operand() value {
	if c.deep++; c.deep > 50 {
		c.bad = true
		return value{}
	}
	defer func() { c.deep-- }()
	switch {
	case c.take("!"):
		return c.operand().answer().not().value()
	case c.take("("):
		v := c.or()
		c.bad = c.bad || !c.take(")")
		return v
	case c.take("'"):
		return c.literal('\'')
	case c.take(`"`):
		v := c.literal('"')
		if strings.HasPrefix(v.text, "$") {
			return c.variable(v.text)
		}
		return v
	case c.take("/"):
		c.literal('/')
		c.name()
		return value{}
	}
	name := c.name()
	if name == "" {
		c.bad = true
		return value{}
	}
	if c.take("(") {
		return c.call(name)
	}
	return c.variable(name)
}

func (c *condition) literal(end byte) value {
	at := strings.IndexByte(c.rest, end)
	if at < 0 {
		c.bad = true
		return value{}
	}
	v := value{text: c.rest[:at], known: true}
	c.rest = c.rest[at+1:]
	return v
}

func (c *condition) name() string {
	c.space()
	n := 0
	for n < len(c.rest) && (c.rest[n] == '_' || c.rest[n] == '.' || c.rest[n] == '-' || c.rest[n] == '$' || c.rest[n] == '*' ||
		'0' <= c.rest[n] && c.rest[n] <= '9' || 'a' <= c.rest[n]|0x20 && c.rest[n]|0x20 <= 'z') {
		n++
	}
	name := c.rest[:n]
	c.rest = c.rest[n:]
	if n > 0 && strings.HasPrefix(c.rest, "[") {
		if at := strings.IndexByte(c.rest, ']'); at > 0 {
			name += "[]"
			c.rest = c.rest[at+1:]
		}
	}
	return name
}

func (c *condition) variable(name string) value {
	switch strings.ToLower(name) {
	case "true":
		return yes.value()
	case "false", "null":
		return no.value()
	}
	if name[0] >= '0' && name[0] <= '9' {
		return value{text: name, known: true}
	}
	text, known := c.look(name)
	return value{text: text, known: known, name: name}
}

func (c *condition) call(name string) value {
	var args []value
	for !c.bad && !c.take(")") {
		args = append(args, c.or())
		if !c.take(",") && !strings.HasPrefix(c.rest, ")") {
			c.bad = true
		}
	}
	switch strings.ToLower(name) {
	case "always":
		return yes.value()
	case "startswith", "contains":
		// The one thing known of the ref: it is no tag.
		if len(args) == 2 && args[0].name == "github.ref" && strings.Contains(args[1].text, "tags") {
			return no.value()
		}
	}
	return value{}
}
