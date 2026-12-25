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
			scopes[1] = "dir " + dir
			if len(files[i].Consts) > 0 && !slices.Contains(c.dirs, dir) {
				c.dirs = append(c.dirs, dir)
			}
		}
		for _, k := range files[i].Consts {
			scopes := scopes
			d := &contractsDef{contractsConst: k, file: g.Path, script: files[i].Script}
			if k.Local {
				scopes = scopes[:1]
			}
			for _, in := range scopes {
				c.defs[contractsScope{in, k.Name}] = append(c.defs[contractsScope{in, k.Name}], d)
			}
		}
	}
	return c
}

// elsewhere are the places that are not in a file.
func contractsElsewhere(from []contractsAt, file string) []contractsAt {
	return slices.DeleteFunc(slices.Clone(from), func(at contractsAt) bool { return at.File == file })
}

// resolve puts a name of a file together, and says which constants it took.
func (c *contractsConsts) resolve(n contractsName, file string, script bool) (text string, from []contractsAt) {
	return c.join(n, file, script, 0)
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
			s := c.constant(p, file, script, depth)
			said = s.text
			for _, a := range s.from {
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
var contractsHidden = regexp.MustCompile(`(?i)key|token|secret|passw|pwd|credential`)

// constant is what a constant says. When there are several it may be, and
// they differ, nobody knows.
func (c *contractsConsts) constant(p contractsPart, file string, script bool, depth int) (said contractsSaying) {
	if depth > contractsMostDepth || contractsHidden.MatchString(p.Ref) {
		return said
	}
	var in []string
	switch {
	case p.Here:
		in = []string{"file " + file}
	case script:
		for _, of := range contractsModule(file, p.From) {
			if s := c.say(contractsScope{"file " + of, p.Ref}, depth); s != nil {
				return *s
			}
		}
		in = []string{"script"}
	case p.Pkg == "":
		in = []string{"dir " + path.Dir(file)}
	default:
		in = c.folders(p.Pkg)
	}
	for _, scope := range in {
		s := c.say(contractsScope{scope, p.Ref}, depth)
		switch {
		case s == nil:
		case said.text != "" && s.text != said.text, s.text == "":
			return contractsSaying{}
		case said.text == "":
			said.text, said.from = s.text, s.from
		}
	}
	return said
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
	for _, d := range defs {
		if d.said == nil {
			d.said = &contractsSaying{}
			d.said.text, d.said.from = c.join(d.Value, d.file, d.script, depth+1)
			d.said.from = append([]contractsAt{{File: d.file, Line: d.Line}}, d.said.from[:min(len(d.said.from), contractsMostFrom-1)]...)
		}
		if d.said.text != defs[0].said.text {
			return s // they differ
		}
	}
	*s = *defs[0].said
	return s
}

// contractsModule are the files a module of the project may be, as a script
// names it.
func contractsModule(file, module string) (files []string) {
	if !strings.HasPrefix(module, "./") && !strings.HasPrefix(module, "../") && module != "." && module != ".." {
		return nil
	}
	at := path.Join(path.Dir(file), module)
	bare := at
	if ext := path.Ext(at); ext == ".js" || ext == ".mjs" || ext == ".cjs" || ext == ".jsx" {
		bare = strings.TrimSuffix(at, ext) // of a .ts one speaks as of what is made of it
	}
	files = append(files, at)
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts"} {
		files = append(files, bare+ext)
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".mjs"} {
		files = append(files, path.Join(at, "index"+ext))
	}
	return files
}
