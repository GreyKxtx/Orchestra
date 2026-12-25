package checks

import (
	"fmt"
	"path"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The graph says where every import leads. What leads nowhere there is only
// likely to be missing: the graph leaves out what Git and builds do, and reads
// not all settings. So whatever could explain a miss is asked first, and what
// may explain it without proof is for a person to look at.
//
// It is a Join, and not a check of the graph alone, to know the files that are
// half edited: the graph has some of the imports of one, and what was known of
// the others is not gone.
func init() {
	rules.Register(rules.Check{
		Sub: "build.missing", Rev: 1, On: true,
		Trial: "Of 19 projects in Go, TypeScript and JavaScript 2 had findings: 8, all looked at, 8 right; of 4 it was certain, one missing_module and three missing_file. In Go, where little is kept that does not build, nothing was found. " +
			"With packages, files and a folder taken out of copies of two others it found all 139 places that need them, 28 in Go, and nothing else; 15 it left to a person, because so much was gone at once.",
		Langs:     append([]string{"go"}, rules.Scripts...),
		Generated: true, // Go that a program wrote is built like the rest
		Join:      &rules.Join{Collect: missingCollect, Done: missingDone, CouldHold: missingCouldHold},
	})
}

// missingFile is what a file says of its imports beside where they lead.
type missingFile struct {
	// guarded are the imports it can do without: it tries them.
	guarded map[string]bool
	ambient []string // the modules a script declares itself
}

func missingCollect(f *rules.File) any {
	if missingIsExample(f.Path) {
		return nil
	}
	if f.Language == "go" {
		if !missingIsBuilt(f) {
			return nil
		}
		return missingFile{}
	}
	if f.Generated {
		return nil // a bundle brings its own modules
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	fact, always := missingFile{guarded: map[string]bool{}}, map[string]bool{}
	until := uint32(0) // the end of what is tried
	f.Walk(root, func(n *sitter.Node) bool {
		at := n.StartByte()
		switch n.Type() {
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
			always[missingString(f, n.ChildByFieldName("source"))] = true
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
				if raw := missingString(f, args.NamedChild(0)); at < until {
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
	for _, dir := range strings.Split(path.Dir(file), "/") {
		switch dir {
		case "testdata", "vendor", "node_modules":
			return true
		}
		if strings.HasSuffix(file, ".go") {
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

// missingCouldHold is about the settings above a file: a module one of them
// names is not missing. What a missing file or folder is itself is looked for
// among all files, seen or not.
func missingCouldHold(f arch.Finding, u rules.Unseen) bool {
	file := f.Places[0].File
	if strings.HasSuffix(file, ".go") {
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
	goes  *missingGo
	runs  *missingScripts

	order   []string          // files with findings
	written map[string]string // their languages
	hits    map[string][]rules.Hit
	rests   map[string][]arch.Place // the settings a finding rests on, by file and kind and subject
	unclear map[string]bool         // settings one can make nothing of
}

func missingDone(p *rules.Project, got []rules.Got) rules.Outcome {
	m := &missing{p: p, facts: map[string]missingFile{}, tree: missingTreeOf(p), hits: map[string][]rules.Hit{}, rests: map[string][]arch.Place{}, written: map[string]string{}, unclear: map[string]bool{}}
	for _, g := range got {
		m.facts[g.Path] = g.Fact.(missingFile)
	}
	m.goes, m.runs = missingGoOf(m), missingScriptsOf(m)
	links := arch.Coverage{}
	for _, l := range p.Imports {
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
	for _, l := range p.Imports {
		fact, seen := m.facts[l.File]
		if !seen || l.State == ckg.ImportLinked || fact.guarded[l.Raw] {
			continue
		}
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
	m.runs.aliases()

	o := rules.Outcome{State: rules.StateDone}
	slices.Sort(m.order)
	for _, file := range m.order {
		// What is missing where little is found is more likely there.
		if language := m.written[file]; language != "" && !links.Enough(language) {
			for i, h := range m.hits[file] {
				m.hits[file][i].ByHand = h.ByHand || h.Kind == missingTarget
			}
		}
		for _, f := range rules.FindingsOf("build.missing", file, m.hits[file]) {
			f.Places = append(f.Places, m.rests[file+"\x00"+f.Kind+"\x00"+f.Subject]...)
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
	if m.goes.outside {
		partial = append(partial, "go.work names modules outside of the project")
	}
	o.Partial = strings.Join(partial, "; ")
	return o
}

// found makes a finding of a file, once for each subject.
func (m *missing) found(l ckg.ImportLink, h rules.Hit, rests ...arch.Place) {
	file := l.File
	key := file + "\x00" + h.Kind + "\x00" + h.Subject
	if _, had := m.rests[key]; had {
		return
	}
	if m.hits[file] == nil {
		m.order = append(m.order, file)
		m.written[file] = l.Language
	}
	m.hits[file] = append(m.hits[file], h)
	m.rests[key] = append([]arch.Place{}, rests...)
}
