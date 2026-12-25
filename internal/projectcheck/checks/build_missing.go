package checks

import (
	"bytes"
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The graph says where every import leads. What leads nowhere there is only
// likely to be missing: bundlers, frameworks, generators and settings of every
// kind provide names, and no list of them is whole. So there are few facts:
//
//   - a script's import of a file beside it, by "./" or "../": the folder is
//     there and was read, and has the file in no ending;
//   - a Go import of a package of the module itself: its folder is there and
//     was read, and has no Go in it;
//   - an import of a file this very change took away.
//
// Of the first two none is a fact when Git leaves the file out, anything in
// the project names it, a generator runs, or not all of this could be seen.
// The rest is for a person to look at: one line for each thing that is not
// found, however many files import it, and no more than one can read.
//
// Not seen at all: names with "$", "{" or a "+" in front, which frameworks make
// up; an import a program puts together; what a package itself has or has not.
//
// It is a Join, and not a check of the graph alone, to know the files that are
// half edited: the graph has some of the imports of one, and what was known of
// the others is not gone.
func init() {
	rules.Register(rules.Check{
		Sub: "build.missing", Rev: 1, On: true,
		Trial: "On 19 projects, 12 of them Go modules, it found 3 things, all for a person to look at and all right, and no fact. " +
			"In copies of four of them with files taken out it asked about them and called few a fact; told that a change had taken them away, it called 297 imports a fact. None was wrong.",
		Langs:     append([]string{"go"}, rules.Scripts...),
		Generated: true, // Go that a program wrote is built like the rest
		Join:      &rules.Join{Collect: missingCollect, Done: missingDone, CouldHold: missingCouldHold},
	})
}

// missingMost is how many lines a person is asked to look at.
const missingMost = 20

// missingFile is what a file says of its imports beside where they lead.
type missingFile struct {
	// guarded are the imports it can do without: it tries them.
	guarded map[string]bool
	// said are those it has a word about: a mock of the name, an ignored error.
	said      map[string]bool
	ambient   []string // the modules a script declares itself
	generates bool     // it has a go:generate
}

func missingCollect(f *rules.File) any {
	if missingIsExample(f.Path) {
		return nil
	}
	if f.Language == "go" {
		generates := bytes.Contains(f.Src, []byte("\n//go:generate "))
		if !missingIsBuilt(f) {
			if generates {
				return missingFile{generates: true, said: map[string]bool{missingAll: true}}
			}
			return nil
		}
		return missingFile{generates: generates}
	}
	if f.Generated {
		return nil // a bundle brings its own modules
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	fact, always := missingFile{guarded: map[string]bool{}, said: map[string]bool{}}, map[string]bool{}
	until := uint32(0)         // the end of what is tried
	silenced := uint32(0)      // the line after a comment that silences an error, from 1
	named := map[uint32]bool{} // the strings that are the names of imports, by where they begin
	source := func(n *sitter.Node, at *sitter.Node) string {
		raw := missingString(f, n)
		if raw == "" {
			return ""
		}
		named[n.StartByte()] = true
		if silenced > 0 && at.StartPoint().Row+1 == silenced {
			fact.said[raw] = true
		}
		return raw
	}
	f.Walk(root, func(n *sitter.Node) bool {
		at := n.StartByte()
		switch n.Type() {
		case "comment":
			if text := missingText(f, n); strings.Contains(text, "@ts-ignore") || strings.Contains(text, "@ts-expect-error") {
				silenced = n.EndPoint().Row + 2
			}
		case "string":
			// jest.mock("./x", make, { virtual: true })
			if raw := missingString(f, n); strings.HasPrefix(raw, ".") && !named[at] && len(fact.said) < 1000 {
				fact.said[raw] = true
			}
		case "try_statement":
			if body := n.ChildByFieldName("body"); body != nil {
				until = max(until, body.EndByte())
			}
		case "required_parameter", "formal_parameters":
			// function (require, module, exports): a bundle, or AMD.
			if strings.HasPrefix(missingText(f, n), "(require,") {
				until = uint32(len(f.Src))
			}
		case "module", "ambient_declaration": // declare module "x"
			name := n
			if n.Type() == "module" {
				name = n.ChildByFieldName("name")
			}
			if s := missingString(f, name); s != "" {
				fact.ambient = append(fact.ambient, s)
			}
		case "import_statement", "export_statement":
			always[source(n.ChildByFieldName("source"), n)] = true
		case "call_expression":
			callee := n.ChildByFieldName("function")
			if callee == nil {
				break
			}
			if callee.Type() == "member_expression" && missingText(f, callee.ChildByFieldName("property")) == "catch" {
				until = max(until, callee.EndByte())
			}
			if callee.Type() != "import" && missingText(f, callee) != "require" {
				break
			}
			if args := n.ChildByFieldName("arguments"); args != nil {
				if raw := source(args.NamedChild(0), n); at < until {
					fact.guarded[raw] = true
				} else {
					always[raw] = true
				}
			}
		}
		return true
	})
	for raw := range always {
		delete(fact.guarded, raw)
	}
	return fact
}

// missingAll in said: no import of the file is looked at.
const missingAll = "*"

func missingText(f *rules.File, n *sitter.Node) string {
	if n == nil {
		return ""
	}
	return string(f.Src[n.StartByte():min(n.EndByte(), n.StartByte()+300)])
}

func missingString(f *rules.File, n *sitter.Node) string {
	if n == nil || n.Type() != "string" {
		return ""
	}
	return strings.Trim(missingText(f, n), "\"'")
}

// missingIsExample reports a file that lies there to be read, not to be built.
func missingIsExample(file string) bool {
	isGo := strings.HasSuffix(file, ".go")
	if base := path.Base(file); isGo && (base[0] == '_' || base[0] == '.') {
		return true
	}
	for _, dir := range strings.Split(path.Dir(file), "/") {
		switch dir {
		case "testdata", "vendor", "node_modules":
			return true
		}
		if isGo {
			if len(dir) > 1 && (dir[0] == '_' || dir[0] == '.') {
				return true
			}
			continue
		}
		switch dir {
		case "fixtures", "fixture", "__fixtures__", "template", "templates":
			return true
		}
	}
	return false
}

// missingCouldHold is about the settings: one that nobody could look at may
// name what a fact misses, and those above a file may have a module. What a
// missing file or folder is itself is looked for among all files, seen or not.
func missingCouldHold(f arch.Finding, u rules.Unseen) bool {
	if !f.ByHand {
		return missingIsSetting(u.Path) || u.Language == "go" && strings.HasSuffix(f.Places[0].File, ".go") && !missingIsExample(u.Path)
	}
	file := f.Places[0].File
	if f.Kind == missingModule && missingIsGoSetting(file) || strings.HasSuffix(file, ".go") {
		return missingIsGoSetting(u.Path) && missingIsAbove(u.Path, file)
	}
	// A package.json anywhere may be of the very module, and a .d.ts declare it.
	anywhere := strings.HasSuffix(u.Path, ".d.ts") || path.Base(u.Path) == "package.json"
	return f.Kind == missingModule && anywhere && !missingIsExample(u.Path) ||
		missingIsScriptSetting(u.Path) && missingIsAbove(u.Path, file)
}

func missingIsAbove(setting, file string) bool {
	dir := path.Dir(setting)
	return dir == "." || strings.HasPrefix(file, dir+"/")
}

const (
	missingModule = "missing_module"
	missingTarget = "missing_file"
)

// missing goes through the imports that lead nowhere.
type missing struct {
	p     *rules.Project
	facts map[string]missingFile
	tree  *missingTree
	named *missingNames
	goes  *missingGo
	runs  *missingScripts

	sure    []missingSure
	asked   map[[3]string]*missingAsked // by kind, place and subject
	outer   bool                        // the opened folder is a part of a repository
	unclear map[string]bool             // settings one can make nothing of
	parts   map[string]bool             // what was not looked at, in words
	work    int                         // how much there was to do; the tests look at it
}

// missingSure is a fact, unless the graph turns out to see little.
type missingSure struct {
	link  ckg.ImportLink
	hit   rules.Hit
	rests []arch.Place
	what  string // the path that is not there
	gone  bool   // this change took it away: however much is not found, that is why
}

// missingAsked is one thing that is not found, for a person to look at.
type missingAsked struct {
	hit   rules.Hit
	place arch.Place
	rests []arch.Place
	first arch.Place // an import of it
	files map[string]bool
}

func missingOf(p *rules.Project, got []rules.Got) *missing {
	m := &missing{p: p, facts: map[string]missingFile{}, asked: map[[3]string]*missingAsked{}, unclear: map[string]bool{}, parts: map[string]bool{}}
	generates := false
	for _, g := range got {
		m.facts[g.Path] = g.Fact.(missingFile)
		generates = generates || m.facts[g.Path].generates
	}
	step := func(n int) {
		if m.work += n; m.work%1024 < n {
			p.Checkpoint()
		}
	}
	m.tree = missingTreeOf(p)
	m.tree.step = step
	m.named = missingNamesOf(p, step)
	m.outer = missingOutside(p.Root, true, ".git")
	m.goes, m.runs = missingGoOf(m), missingScriptsOf(m)
	m.goes.generates = generates
	return m
}

func missingDone(p *rules.Project, got []rules.Got) rules.Outcome {
	return missingOf(p, got).outcome()
}

func (m *missing) outcome() rules.Outcome {
	links := arch.Coverage{}
	for _, l := range m.p.Imports {
		c := links[l.Language]
		switch l.State {
		case ckg.ImportLinked:
			c.Linked++
		case ckg.ImportUnresolved:
			c.Unresolved++
		default:
			c.External++
		}
		links[l.Language] = c
	}
	for _, l := range m.p.Imports {
		fact, seen := m.facts[l.File]
		if !seen || l.State == ckg.ImportLinked || fact.guarded[l.Raw] || fact.said[missingAll] {
			continue
		}
		m.tree.step(1)
		there := false
		if l.Language == "go" {
			there = m.goes.look(l)
		} else if slices.Contains(rules.Scripts, l.Language) {
			there = m.runs.look(l)
		}
		if there && l.State == ckg.ImportUnresolved {
			c := links[l.Language]
			c.Linked, c.Unresolved = c.Linked+1, c.Unresolved-1
			links[l.Language] = c
		}
	}

	o := rules.Outcome{State: rules.StateDone}
	hits, rests := map[string][]rules.Hit{}, map[string][]arch.Place{}
	add := func(file string, h rules.Hit, r []arch.Place) {
		if key := file + "\x00" + h.Kind + "\x00" + h.Subject; rests[key] == nil {
			hits[file] = append(hits[file], h)
			rests[key] = append([]arch.Place{}, r...)
		}
	}
	for _, s := range m.sure {
		// What is missing where little is found is more likely there.
		if !s.gone && !links.Enough(s.link.Language) {
			m.ask(s.link, s.what, "", s.hit.Note+"; but little of what is imported here is found", s.rests...)
			continue
		}
		add(s.link.File, s.hit, s.rests)
	}
	for _, a := range m.mostAsked() {
		if n := len(a.files); n > 1 {
			a.hit.Note += "; imported in " + strconv.Itoa(n) + " files"
		}
		a.hit.ByHand, a.hit.Line = true, a.place.Line
		var r []arch.Place
		if a.first != a.place {
			r = append(r, a.first)
		}
		add(a.place.File, a.hit, append(r, a.rests...))
	}
	files := make([]string, 0, len(hits))
	for file := range hits {
		files = append(files, file)
	}
	slices.Sort(files)
	for _, file := range files {
		for _, f := range rules.FindingsOf("build.missing", file, hits[file]) {
			f.Places = append(f.Places, rests[file+"\x00"+f.Kind+"\x00"+f.Subject]...)
			o.Findings = append(o.Findings, f)
		}
	}
	var partial []string
	for name := range m.unclear {
		o.Unseen = append(o.Unseen, name)
	}
	if slices.Sort(o.Unseen); len(o.Unseen) > 0 {
		partial = append(partial, "settings that could not be made out: "+strings.Join(o.Unseen[:min(len(o.Unseen), 5)], ", "))
	}
	for _, language := range append([]string{"go"}, rules.Scripts...) {
		if c := links[language]; !links.Enough(language) {
			partial = append(partial, fmt.Sprintf("%s: %d of its own %d imports are not found, which looks like something not seen", language, c.Unresolved, c.Linked+c.Unresolved))
		}
	}
	more := make([]string, 0, len(m.parts))
	for what := range m.parts {
		more = append(more, what)
	}
	slices.Sort(more)
	o.Partial = strings.Join(append(partial, more...), "; ")
	return o
}

// mostAsked are the things for a person, those first that most files import,
// and of these what one can read.
func (m *missing) mostAsked() []*missingAsked {
	all := make([]*missingAsked, 0, len(m.asked))
	for _, a := range m.asked {
		all = append(all, a)
	}
	slices.SortFunc(all, func(a, b *missingAsked) int {
		return cmp.Or(cmp.Compare(len(b.files), len(a.files)), strings.Compare(a.place.File, b.place.File),
			strings.Compare(a.hit.Kind, b.hit.Kind), strings.Compare(a.hit.Subject, b.hit.Subject))
	})
	if n := len(all) - missingMost; n > 0 {
		m.parts[fmt.Sprintf("%d more names that nothing here explains are not listed", n)] = true
		all = all[:missingMost]
	}
	return all
}

// ask puts a path that is not there before a person, once for all files that
// import it. why may be empty.
func (m *missing) ask(l ckg.ImportLink, what, why, note string, rests ...arch.Place) {
	if why != "" {
		note += ": " + why
	}
	m.wait(l, arch.Place{File: l.File, Line: l.Line}, rules.Hit{Kind: missingTarget, Subject: what, Note: note}, rests...)
}

// wait puts aside what is one matter for all files that import it. A finding of
// a file is of the first file that has it.
func (m *missing) wait(l ckg.ImportLink, at arch.Place, h rules.Hit, rests ...arch.Place) {
	key := [3]string{h.Kind, "", h.Subject}
	if h.Kind == missingModule || at.Line == 0 {
		key[1] = at.File
	}
	a := m.asked[key]
	if a == nil {
		a = &missingAsked{hit: h, place: at, rests: rests, first: arch.Place{File: l.File, Line: l.Line}, files: map[string]bool{}}
		m.asked[key] = a
	}
	a.files[l.File] = true
}

// doubt says why a path of the project that is not there may be none the less,
// "" for no reason. more is the highest folder that is not there with it.
func (m *missing) doubt(l ckg.ImportLink, what string) string {
	switch {
	case m.tree.isIgnored(what):
		return "Git leaves it out, so a program is to make it"
	case m.named.module(what) != "":
		return "it is in a submodule"
	case missingIsCalledMade(what):
		return "by its name a program makes it"
	case m.named.names(what):
		return "a setting or a script names it"
	case m.named.generates(l.File):
		return "a generator runs in this project"
	case m.named.lays != "" && l.Language != "go":
		return m.named.lays + " lays folders over each other"
	case m.facts[l.File].said[l.Raw]:
		return "the file says more of it"
	case m.outer:
		return "the settings above the opened folder are not seen"
	}
	return ""
}
