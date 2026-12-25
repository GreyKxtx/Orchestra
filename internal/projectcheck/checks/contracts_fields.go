package checks

import (
	"go/ast"
	"maps"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// contractsFieldsLangs are those a type is written in; JavaScript has none.
var contractsFieldsLangs = []string{"go", "typescript", "tsx"}

func init() {
	rules.Register(rules.Check{Sub: "contracts.fields", Rev: 1, Langs: contractsFieldsLangs, Generated: true,
		// Off: that is too few projects.
		Trial: "Of 16 projects in Go, TypeScript and JavaScript one has types of data on both sides, and of 2 it could not tell: a field was found and a type with several of its name was for a person to look at, and both were right: types the client keeps an old copy of.",
		Join: &rules.Join{
			Collect: contractsFieldsCollect, Done: contractsFieldsDone,
			// Another type of the name would make it one for a person.
			CouldHold: func(_ arch.Finding, u rules.Unseen) bool {
				return !rules.IsTestFile(u.Path) && slices.Contains(contractsFieldsLangs, u.Language)
			},
		}})
}

// contractsFieldsAlike is how many fields two types of one name need in common
// to be the two sides of one thing.
const contractsFieldsAlike = 3

const (
	contractsFieldsMost      = 1000 // fields of a type; one with more is open
	contractsFieldsMostPairs = 64   // types of one name on the two sides, each with each, that are compared
	contractsFieldsMostTries = 4096 // and that are looked at for one pair that is alike
	contractsFieldsMostSaid  = 16   // places of a finding
)

type contractsField struct {
	Name string
	File string
	Line int
	May  bool // it may be left out
	// Held is the type a field of Go holds by value and leaves out when it is
	// empty: when that is a struct, it is never left out after all.
	Held contractsPart
}

// contractsStruct is a type of one of the sides.
type contractsStruct struct {
	Name, File string
	Line       int
	Script     bool
	Fields     []contractsField
	Of         []contractsPart // the types it is made of besides
	Open       bool            // it has more than can be seen
	Tagged     bool
	Generated  bool
}

type contractsStructs struct {
	Types  []contractsStruct
	Writes []string // the types that write themselves in a way of their own
}

func contractsFieldsCollect(f *rules.File) any {
	if f.Test {
		return nil
	}
	var got contractsStructs
	if f.Language == "go" {
		contractsFieldsGo(f, &got)
	} else {
		contractsFieldsScript(f, &got)
	}
	for i := range got.Types {
		got.Types[i].Generated = f.Generated
	}
	if len(got.Types)+len(got.Writes) == 0 {
		return nil
	}
	return got
}

func contractsFieldsGo(f *rules.File, got *contractsStructs) {
	set, file, err := f.Go()
	if err != nil {
		return
	}
	imports := map[string]string{}
	for _, i := range file.Imports {
		of, _ := strconv.Unquote(i.Path.Value)
		called := contractsGoCalled(of)
		if i.Name != nil {
			called = i.Name.Name
		}
		imports[called] = strings.Clone(of)
	}
	line := func(n ast.Node) int { return set.Position(n.Pos()).Line }
	f.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if n.Recv != nil && len(n.Recv.List) == 1 && (n.Name.Name == "MarshalJSON" || n.Name.Name == "MarshalText") {
				if of := contractsFieldsMade(n.Recv.List[0].Type, nil); of.Ref != "" {
					got.Writes = append(got.Writes, of.Ref)
				}
			}
			return false
		case *ast.TypeSpec:
			of, ok := n.Type.(*ast.StructType)
			if !ok {
				return false
			}
			s := contractsStruct{Name: n.Name.Name, File: f.Path, Line: line(n)}
			for _, field := range of.Fields.List {
				contractsFieldsOfGo(&s, field, line(field), imports)
			}
			got.Types = append(got.Types, s)
			return false
		}
		return true
	})
}

// contractsFieldsOfGo adds what a field of a struct is written as.
func contractsFieldsOfGo(s *contractsStruct, field *ast.Field, line int, imports map[string]string) {
	var tag string
	var has bool
	if field.Tag != nil {
		text, _ := strconv.Unquote(field.Tag.Value)
		tag, has = reflect.StructTag(text).Lookup("json")
	}
	s.Tagged = s.Tagged || has
	name, options, _ := strings.Cut(tag, ",")
	if tag == "-" {
		return
	}
	add := func(name string) {
		may := slices.ContainsFunc(strings.Split(options, ","), func(o string) bool { return o == "omitempty" || o == "omitzero" })
		f := contractsField{Name: strings.Clone(name), File: s.File, Line: line, May: may}
		if may && !slices.Contains(strings.Split(options, ","), "omitzero") {
			switch of := field.Type.(type) {
			case *ast.StructType:
				f.May = false
			case *ast.ArrayType:
				f.May = of.Len == nil
			case *ast.Ident, *ast.SelectorExpr:
				f.Held = contractsFieldsMade(of, imports)
				f.May = f.Held != contractsPart{Pkg: "time", Ref: "Time"}
			}
		}
		s.Fields = append(s.Fields, f)
	}
	switch field.Type.(type) {
	case *ast.FuncType, *ast.ChanType:
		return
	}
	switch {
	case len(field.Names) == 0 && name == "":
		of := contractsFieldsMade(field.Type, imports)
		s.Of, s.Open = append(s.Of, of), s.Open || of.Ref == ""
	case len(field.Names) == 0:
		add(name)
	case name != "":
		if field.Names[0].IsExported() {
			add(name)
		}
	default:
		for _, n := range field.Names {
			if n.IsExported() {
				add(n.Name)
			}
		}
	}
}

// contractsFieldsMade names a type another is made of, nothing for one it
// cannot name.
func contractsFieldsMade(e ast.Expr, imports map[string]string) contractsPart {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	switch e := e.(type) {
	case *ast.Ident:
		return contractsPart{Ref: e.Name}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && imports[x.Name] != "" {
			return contractsPart{Pkg: imports[x.Name], Ref: e.Sel.Name}
		}
	}
	return contractsPart{}
}

var contractsFieldsMay = regexp.MustCompile(`\|\s*undefined\b|\bundefined\s*\|`)

func contractsFieldsScript(f *rules.File, got *contractsStructs) {
	root, err := f.Tree()
	if err != nil {
		return
	}
	r := &contractsScriptReader{f: f}
	f.Walk(root, func(n *sitter.Node) bool {
		s := contractsStruct{File: f.Path, Line: int(n.StartPoint().Row) + 1, Script: true, Tagged: true}
		switch n.Type() {
		case "interface_declaration":
			for _, p := range r.parts(n) {
				switch p.Type() {
				case "extends_type_clause", "extends_clause":
					for _, of := range r.parts(p) {
						contractsFieldsOfScript(&s, r, of)
					}
				}
			}
			contractsFieldsOfScript(&s, r, n.ChildByFieldName("body"))
		case "type_alias_declaration":
			value := n.ChildByFieldName("value")
			if value == nil || value.Type() != "object_type" && value.Type() != "intersection_type" {
				return true
			}
			contractsFieldsOfScript(&s, r, value)
		default:
			return true
		}
		s.Name = r.text(n.ChildByFieldName("name"))
		got.Types = append(got.Types, s)
		return true
	})
}

// contractsFieldsOfScript adds what a type is made of.
func contractsFieldsOfScript(s *contractsStruct, r *contractsScriptReader, of *sitter.Node) {
	r.f.Checkpoint()
	if of == nil {
		s.Open = true
		return
	}
	switch of.Type() {
	case "type_identifier", "identifier":
		s.Of = append(s.Of, contractsPart{Ref: r.text(of)})
	case "intersection_type":
		for _, p := range r.parts(of) {
			contractsFieldsOfScript(s, r, p)
		}
	case "object_type", "interface_body":
		for _, p := range r.parts(of) {
			switch p.Type() {
			case "property_signature":
				contractsFieldsProperty(s, r, p)
			case "method_signature":
			default:
				s.Open = true
			}
		}
	default:
		s.Open = true
	}
}

func contractsFieldsProperty(s *contractsStruct, r *contractsScriptReader, p *sitter.Node) {
	name, says := p.ChildByFieldName("name"), p.ChildByFieldName("type")
	if name == nil || name.Type() != "property_identifier" && name.Type() != "string" {
		s.Open = true
		return
	}
	end, may := p.EndByte(), false
	if says != nil {
		if in := r.parts(says); len(in) == 1 && in[0].Type() == "function_type" {
			return
		}
		end, may = says.StartByte(), contractsFieldsMay.MatchString(r.text(says))
	}
	s.Fields = append(s.Fields, contractsField{
		Name: strings.Trim(r.text(name), `"'`), File: s.File, Line: int(p.StartPoint().Row) + 1,
		May: may || strings.Contains(string(r.f.Src[name.EndByte():end]), "?"),
	})
}

// contractsFieldsKey is the name of a type as both sides would know it.
func contractsFieldsKey(name string) string {
	for _, p := range []string{"Api", "API", "api", "Wire", "wire", "Rpc", "RPC", "rpc", "Json", "JSON", "json", "I", "T"} {
		rest, ok := strings.CutPrefix(name, p)
		if ok && len(rest) > 1 && unicode.IsUpper(rune(rest[0])) && (len(p) > 1 || unicode.IsLower(rune(rest[1]))) {
			name = rest
			break
		}
	}
	return strings.ToLower(name)
}

// contractsFieldsAll knows every type by its name.
type contractsFieldsAll struct {
	stop  func()
	types map[string][]*contractsStruct
	own   map[string]bool // folder and name of the types that write themselves
}

// whole puts the fields of what a type is made of to its own.
func (a contractsFieldsAll) whole(s *contractsStruct, had map[*contractsStruct]bool) (fields []contractsField, open bool) {
	a.stop()
	had[s] = true
	fields, open = slices.Clone(s.Fields), s.Open || a.own[path.Dir(s.File)+" "+s.Name]
	names := make(map[string]bool, len(fields))
	for _, f := range fields {
		names[f.Name] = true
	}
	for i, f := range fields {
		if f.Held.Ref != "" && a.made(f.Held, s) != nil {
			fields[i].May = false
		}
	}
	for _, p := range s.Of {
		of := a.made(p, s)
		if of == nil {
			open = true
			continue
		}
		if had[of] {
			continue
		}
		more, unsure := a.whole(of, had)
		open = open || unsure
		for _, m := range more {
			if !names[m.Name] {
				names[m.Name] = true
				fields = append(fields, m)
			}
		}
	}
	if len(fields) > contractsFieldsMost {
		return fields[:contractsFieldsMost], true
	}
	return fields, open
}

// made finds the one type p can be, nil when there is none or several.
func (a contractsFieldsAll) made(p contractsPart, in *contractsStruct) *contractsStruct {
	var near, all []*contractsStruct
	for _, t := range a.types[p.Ref] {
		if t.Script != in.Script {
			continue
		}
		dir := path.Dir(t.File)
		switch {
		case in.Script && t.File == in.File, !in.Script && p.Pkg == "" && dir == path.Dir(in.File), p.Pkg != "" && strings.HasSuffix("/"+p.Pkg, "/"+dir):
			near = append(near, t)
		case in.Script:
			all = append(all, t)
		}
	}
	if len(near) == 0 {
		near = all
	}
	if len(near) != 1 {
		return nil
	}
	return near[0]
}

// contractsFieldsSide is a type with all of its fields, by their names and by
// how those are spelt.
type contractsFieldsSide struct {
	*contractsStruct
	all         []contractsField
	open        bool
	name, spelt map[string]contractsField
}

func (a contractsFieldsAll) side(s *contractsStruct) contractsFieldsSide {
	side := contractsFieldsSide{contractsStruct: s, name: map[string]contractsField{}, spelt: map[string]contractsField{}}
	side.all, side.open = a.whole(s, map[*contractsStruct]bool{})
	for _, f := range side.all {
		side.name[f.Name] = f
		if _, had := side.spelt[contractsFieldsSpelling(f.Name)]; !had {
			side.spelt[contractsFieldsSpelling(f.Name)] = f
		}
	}
	return side
}

func contractsFieldsSpelling(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(name))
}

func contractsFieldsDone(p *rules.Project, got []rules.Got) rules.Outcome {
	a := contractsFieldsAll{stop: p.Checkpoint, types: map[string][]*contractsStruct{}, own: map[string]bool{}}
	servers, clients := map[string][]*contractsStruct{}, map[string][]*contractsStruct{}
	for _, g := range got {
		p.Checkpoint()
		facts := g.Fact.(contractsStructs)
		for _, w := range facts.Writes {
			a.own[path.Dir(g.Path)+" "+w] = true
		}
		for i := range facts.Types {
			t := &facts.Types[i]
			a.types[t.Name] = append(a.types[t.Name], t)
			switch key := contractsFieldsKey(t.Name); {
			case t.Script:
				clients[key] = append(clients[key], t)
			case t.Tagged:
				servers[key] = append(servers[key], t)
			}
		}
	}
	if len(servers) == 0 || len(clients) == 0 {
		return rules.Outcome{State: rules.StateNotApplicable, Why: "there are no types of data on both sides"}
	}
	o := rules.Outcome{State: rules.StateDone}
	left := 0
	for _, key := range slices.Sorted(maps.Keys(clients)) {
		if len(servers[key]) == 0 {
			continue
		}
		found, sure := a.compare(servers[key], clients[key])
		o.Findings = append(o.Findings, found...)
		if !sure {
			left++
		}
	}
	if left == 1 {
		o.Partial = "the types of 1 name are too many to compare"
	} else if left > 1 {
		o.Partial = "the types of " + strconv.Itoa(left) + " names are too many to compare"
	}
	return o
}

type contractsFieldsPair struct{ server, client contractsFieldsSide }

// compare holds the types of one name on the two sides against each other. It
// is not sure when there are too many to tell whether any two are alike.
func (a contractsFieldsAll) compare(servers, clients []*contractsStruct) (out []arch.Finding, sure bool) {
	most := len(servers)*len(clients) > contractsFieldsMostPairs
	sides := map[*contractsStruct]contractsFieldsSide{}
	side := func(t *contractsStruct) contractsFieldsSide {
		s, ok := sides[t]
		if !ok {
			s = a.side(t)
			sides[t] = s
		}
		return s
	}
	var pairs []contractsFieldsPair
	tries := 0
	for _, c := range clients {
		for _, s := range servers {
			a.stop()
			if s.Generated && c.Generated {
				continue // one tool wrote both
			}
			if tries++; tries > contractsFieldsMostTries {
				return nil, false
			}
			p := contractsFieldsPair{side(s), side(c)}
			if contractsFieldsCommon(p.server, p.client) < contractsFieldsAlike {
				continue
			}
			if pairs = append(pairs, p); most {
				return []arch.Finding{contractsFieldsSeveral(c, slices.Concat(clients[:min(len(clients), contractsFieldsMostSaid/2)], servers[:min(len(servers), contractsFieldsMostSaid/2)]))}, true
			}
		}
	}
	switch len(pairs) {
	case 0:
		return nil, true
	case 1:
		return contractsFieldsDiffer(pairs[0].server, pairs[0].client), true
	}
	// Each needs one it agrees with.
	agrees := map[*contractsStruct]bool{}
	var types []*contractsStruct
	for _, p := range pairs {
		a.stop()
		ok := len(contractsFieldsDiffer(p.server, p.client)) == 0
		for _, t := range []*contractsStruct{p.client.contractsStruct, p.server.contractsStruct} {
			if _, had := agrees[t]; !had {
				types = append(types, t)
			}
			agrees[t] = agrees[t] || ok
		}
	}
	if !slices.ContainsFunc(types, func(t *contractsStruct) bool { return !agrees[t] }) {
		return nil, true
	}
	return []arch.Finding{contractsFieldsSeveral(pairs[0].client.contractsStruct, types[:min(len(types), contractsFieldsMostSaid)])}, true
}

// contractsFieldsSeveral is for a person: nobody else knows which of the types
// of a name is meant.
func contractsFieldsSeveral(first *contractsStruct, types []*contractsStruct) arch.Finding {
	f := rules.FindingOf("contracts.fields", first.File, 1, rules.Hit{
		Kind: "field_mismatch", Line: first.Line, Subject: contractsCut(first.Name), ByHand: true,
		Note: "there are several types of this name, and not each of them is seen to have one on the other side with the same fields",
	})
	f.Places = nil
	for _, t := range types {
		if at := (arch.Place{File: t.File, Line: t.Line}); !slices.Contains(f.Places, at) {
			f.Places = append(f.Places, at)
		}
	}
	return f
}

func contractsFieldsCommon(a, b contractsFieldsSide) (n int) {
	for name := range a.name {
		if _, ok := b.name[name]; ok {
			n++
		}
	}
	return n
}

// contractsFieldsDiffer finds the fields one side has and the other does not.
// That the struct leaves one out when it is empty is no excuse: the type has
// to say that it may be missing.
func contractsFieldsDiffer(server, client contractsFieldsSide) (out []arch.Finding) {
	say := func(of contractsFieldsSide, f contractsField, other contractsFieldsSide, note string) {
		found := rules.FindingOf("contracts.fields", f.File, 1, rules.Hit{Kind: "field_mismatch", Line: f.Line, Subject: contractsCut(of.Name + "." + f.Name), Note: note})
		for _, t := range []*contractsStruct{other.contractsStruct, of.contractsStruct} {
			if t.File != f.File || t == other.contractsStruct {
				found.Places = append(found.Places, arch.Place{File: t.File, Line: t.Line})
			}
		}
		out = append(out, found)
	}
	for _, f := range client.all {
		if s, ok := server.name[f.Name]; ok {
			if s.May && !f.May {
				say(client, f, server, "the struct leaves it out when it is empty, and the type does not say so")
			}
			continue
		}
		if s, ok := server.spelt[contractsFieldsSpelling(f.Name)]; ok {
			if _, both := client.name[s.Name]; !both {
				say(client, f, server, "the struct writes "+strconv.Quote(contractsCut(s.Name)))
			}
			continue
		}
		if !f.May && !server.open {
			say(client, f, server, "the struct writes no such field")
		}
	}
	for _, f := range server.all {
		if _, ok := client.name[f.Name]; ok || client.open {
			continue
		}
		if _, ok := client.spelt[contractsFieldsSpelling(f.Name)]; !ok {
			say(server, f, client, "the type on the other side does not have it")
		}
	}
	return out
}
