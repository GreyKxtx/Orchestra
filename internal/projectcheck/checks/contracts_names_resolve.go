package checks

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

const (
	contractsMostText  = 400 // bytes of a name; what is longer goes on unknown
	contractsMostFrom  = 8   // constants a name is said to be made of
	contractsMostDepth = 200 // constants made of constants
)

// contractsAt is the place of a constant.
type contractsAt = arch.Place

// contractsScope is where a constant is known by its name: a file or all of
// them for a script, a folder for Go.
type contractsScope struct{ in, name string }

type contractsDef struct {
	contractsConst
	file   string
	script bool
	said   *contractsSaying
}

// contractsSaying is what a constant says. While it is being put together it
// says nothing: a constant made of itself has no end.
type contractsSaying struct {
	text string
	from []contractsAt
}

// contractsConsts knows every constant. Each is put together once, however
// many names it is in: constants made of constants grow by powers otherwise.
type contractsConsts struct {
	defs  map[contractsScope][]*contractsDef
	known map[contractsScope]*contractsSaying
	dirs  []string            // the folders with constants of Go
	of    map[string][]string // of these, by import path
	stop  func()
}

func contractsConstsOf(p *rules.Project, got []rules.Got, files []contractsFacts) contractsConsts {
	c := contractsConsts{defs: map[contractsScope][]*contractsDef{}, known: map[contractsScope]*contractsSaying{}, of: map[string][]string{}, stop: p.Checkpoint}
	for i, g := range got {
		p.Checkpoint()
		scopes := []string{"file " + g.Path, "script"}
		if !files[i].Script {
			dir := path.Dir(g.Path)
			scopes = []string{"dir " + dir}
			if len(files[i].Consts) > 0 && !slices.Contains(c.dirs, dir) {
				c.dirs = append(c.dirs, dir)
			}
		}
		for _, k := range files[i].Consts {
			d := &contractsDef{contractsConst: k, file: g.Path, script: files[i].Script}
			for _, in := range scopes {
				c.defs[contractsScope{in, k.Name}] = append(c.defs[contractsScope{in, k.Name}], d)
			}
		}
	}
	return c
}

// resolve puts a name of a file together, and says which constants of other
// files it took.
func (c *contractsConsts) resolve(n contractsName, file string, script bool) (text string, from []contractsAt) {
	text, from = c.join(n, file, script, 0)
	return text, slices.DeleteFunc(slices.Clone(from), func(at contractsAt) bool { return at.File == file })
}

func (c *contractsConsts) join(n contractsName, file string, script bool, depth int) (text string, from []contractsAt) {
	if len(n) == 1 && n[0].Ref == "" && n[0].Lit != "" && len(n[0].Lit) <= contractsMostText {
		return n[0].Lit, nil
	}
	c.stop()
	var b strings.Builder
	for _, p := range n {
		said := p.Lit
		if p.Ref != "" {
			var at []contractsAt
			said, at = c.constant(p, file, script, depth)
			for _, a := range at {
				if len(from) < contractsMostFrom && !slices.Contains(from, a) {
					from = append(from, a)
				}
			}
		}
		if said == "" {
			said = contractsHole
		}
		if b.Len()+len(said) > contractsMostText {
			b.WriteString(said[:contractsMostText-b.Len()])
			b.WriteString(contractsHole)
			break
		}
		b.WriteString(said)
	}
	text = b.String()
	for strings.Contains(text, contractsHole+contractsHole) {
		text = strings.ReplaceAll(text, contractsHole+contractsHole, contractsHole)
	}
	return text, from
}

// contractsHidden are the names of constants whose words are nobody's to see.
var contractsHidden = regexp.MustCompile(`(?i)(?:key|token|secret|passw(?:or)?d|pwd|credentials?)$`)

// constant is what a constant says. When there are several it may be, and
// they differ, nobody knows.
func (c *contractsConsts) constant(p contractsPart, file string, script bool, depth int) (text string, from []contractsAt) {
	if depth > contractsMostDepth || contractsHidden.MatchString(p.Ref) {
		return contractsHole, nil
	}
	var in []string
	switch {
	case script:
		in = []string{"file " + file}
		if len(c.defs[contractsScope{in[0], p.Ref}]) == 0 {
			in[0] = "script"
		}
	case p.Pkg == "":
		in = []string{"dir " + path.Dir(file)}
	default:
		in = c.folders(p.Pkg)
	}
	for _, scope := range in {
		s := c.say(contractsScope{scope, p.Ref}, depth)
		switch {
		case s == nil:
		case text != "" && s.text != text, s.text == "":
			return contractsHole, nil
		case text == "":
			text, from = s.text, s.from
		}
	}
	return text, from
}

// folders are those a package of Go may lie in.
func (c *contractsConsts) folders(pkg string) []string {
	in, ok := c.of[pkg]
	if !ok {
		for _, dir := range c.dirs {
			if strings.HasSuffix("/"+pkg, "/"+dir) {
				in = append(in, "dir "+dir)
			}
		}
		c.of[pkg] = in
	}
	return in
}

// say is what the constants of a name in a scope say, nil when there is none.
func (c *contractsConsts) say(at contractsScope, depth int) *contractsSaying {
	if s := c.known[at]; s != nil {
		return s
	}
	defs := c.defs[at]
	if len(defs) == 0 {
		return nil
	}
	s := &contractsSaying{}
	c.known[at] = s
	text, from := "", []contractsAt(nil)
	for i, d := range defs {
		if d.said == nil {
			d.said = &contractsSaying{}
			d.said.text, d.said.from = c.join(d.Value, d.file, d.script, depth+1)
			d.said.from = append([]contractsAt{{File: d.file, Line: d.Line}}, d.said.from[:min(len(d.said.from), contractsMostFrom-1)]...)
		}
		if i > 0 && d.said.text != text {
			return s // they differ
		}
		if i == 0 {
			text, from = d.said.text, d.said.from
		}
	}
	s.text, s.from = text, from
	return s
}
