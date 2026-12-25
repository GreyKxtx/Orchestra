package checks

import (
	"go/ast"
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
	rules.Register(rules.Check{Sub: "contracts.fields", Rev: 1, Langs: contractsFieldsLangs,
		// Off: that is too few projects.
		Trial: "Of 16 projects in Go, TypeScript and JavaScript one has types of data on both sides: 4 fields were found and none of them was wrong, all of one type the client keeps an old copy of.",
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

type contractsField struct {
	Name string
	File string
	Line int
	May  bool // it may be left out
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
		called := of[strings.LastIndex(of, "/")+1:]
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
		s.Fields = append(s.Fields, contractsField{Name: strings.Clone(name), File: s.File, Line: line, May: may})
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
	types map[string][]*contractsStruct
	own   map[string]bool // folder and name of the types that write themselves
}

// whole puts the fields of what a type is made of to its own.
func (a contractsFieldsAll) whole(s *contractsStruct, had map[*contractsStruct]bool) (fields []contractsField, open bool) {
	had[s] = true
	fields, open = slices.Clone(s.Fields), s.Open || a.own[path.Dir(s.File)+" "+s.Name]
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
			if !slices.ContainsFunc(fields, func(f contractsField) bool { return f.Name == m.Name }) {
				fields = append(fields, m)
			}
		}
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

// contractsFieldsSide is a type with all of its fields.
type contractsFieldsSide struct {
	*contractsStruct
	all  []contractsField
	open bool
}

func (s contractsFieldsSide) field(name string) (contractsField, bool) {
	for _, f := range s.all {
		if f.Name == name {
			return f, true
		}
	}
	return contractsField{}, false
}

// spelt finds the field that differs from name in how it is spelt alone.
func (s contractsFieldsSide) spelt(name string) (contractsField, bool) {
	for _, f := range s.all {
		if contractsFieldsSpelling(f.Name) == contractsFieldsSpelling(name) {
			return f, true
		}
	}
	return contractsField{}, false
}

func contractsFieldsSpelling(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(name))
}

func contractsFieldsDone(_ *rules.Project, got []rules.Got) rules.Outcome {
	a := contractsFieldsAll{types: map[string][]*contractsStruct{}, own: map[string]bool{}}
	var servers, clients []contractsFieldsSide
	for _, g := range got {
		facts := g.Fact.(contractsStructs)
		for _, w := range facts.Writes {
			a.own[path.Dir(g.Path)+" "+w] = true
		}
		for i := range facts.Types {
			t := &facts.Types[i]
			a.types[t.Name] = append(a.types[t.Name], t)
			switch {
			case t.Script:
				clients = append(clients, contractsFieldsSide{contractsStruct: t})
			case t.Tagged:
				servers = append(servers, contractsFieldsSide{contractsStruct: t})
			}
		}
	}
	if len(servers) == 0 || len(clients) == 0 {
		return rules.Outcome{State: rules.StateNotApplicable, Why: "there are no types of data on both sides"}
	}
	byKey := map[string][]contractsFieldsSide{}
	for _, s := range servers {
		s.all, s.open = a.whole(s.contractsStruct, map[*contractsStruct]bool{})
		key := contractsFieldsKey(s.Name)
		byKey[key] = append(byKey[key], s)
	}
	type pair struct{ server, client contractsFieldsSide }
	pairs := map[string][]pair{}
	var keys []string
	for _, c := range clients {
		key := contractsFieldsKey(c.Name)
		if len(byKey[key]) == 0 {
			continue
		}
		c.all, c.open = a.whole(c.contractsStruct, map[*contractsStruct]bool{})
		for _, s := range byKey[key] {
			if contractsFieldsCommon(s, c) < contractsFieldsAlike {
				continue
			}
			if pairs[key] == nil {
				keys = append(keys, key)
			}
			pairs[key] = append(pairs[key], pair{s, c})
		}
	}
	slices.Sort(keys)
	o := rules.Outcome{State: rules.StateDone}
	for _, key := range keys {
		if of := pairs[key]; len(of) == 1 {
			o.Findings = append(o.Findings, contractsFieldsDiffer(of[0].server, of[0].client)...)
			continue
		}
		// Each needs one it agrees with.
		agrees := map[*contractsStruct]bool{}
		for _, p := range pairs[key] {
			ok := len(contractsFieldsDiffer(p.server, p.client)) == 0
			agrees[p.server.contractsStruct] = agrees[p.server.contractsStruct] || ok
			agrees[p.client.contractsStruct] = agrees[p.client.contractsStruct] || ok
		}
		first := pairs[key][0]
		var places []arch.Place
		alone := false
		for _, p := range pairs[key] {
			for _, t := range []*contractsStruct{p.client.contractsStruct, p.server.contractsStruct} {
				alone = alone || !agrees[t]
				if at := (arch.Place{File: t.File, Line: t.Line}); !slices.Contains(places, at) {
					places = append(places, at)
				}
			}
		}
		if alone {
			f := rules.FindingOf("contracts.fields", first.client.File, 1, rules.Hit{
				Kind: "field_mismatch", Line: first.client.Line, Subject: first.client.Name, ByHand: true,
				Note: "there are several types of this name, and not each of them has one on the other side with the same fields",
			})
			f.Places = places
			o.Findings = append(o.Findings, f)
		}
	}
	return o
}

func contractsFieldsCommon(a, b contractsFieldsSide) (n int) {
	for _, f := range a.all {
		if _, ok := b.field(f.Name); ok {
			n++
		}
	}
	return n
}

// contractsFieldsDiffer finds the fields one side has and the other does not.
// One that may be left out says nothing, unless the other side has it spelt in
// another way.
func contractsFieldsDiffer(server, client contractsFieldsSide) (out []arch.Finding) {
	say := func(of contractsFieldsSide, f contractsField, other contractsFieldsSide, note string) {
		found := rules.FindingOf("contracts.fields", f.File, 1, rules.Hit{Kind: "field_mismatch", Line: f.Line, Subject: of.Name + "." + f.Name, Note: note})
		for _, t := range []*contractsStruct{other.contractsStruct, of.contractsStruct} {
			if t.File != f.File || t == other.contractsStruct {
				found.Places = append(found.Places, arch.Place{File: t.File, Line: t.Line})
			}
		}
		out = append(out, found)
	}
	for _, f := range client.all {
		if _, ok := server.field(f.Name); ok {
			continue
		}
		if s, ok := server.spelt(f.Name); ok {
			if _, both := client.field(s.Name); !both {
				say(client, f, server, "the struct writes "+strconv.Quote(s.Name))
			}
			continue
		}
		if !f.May && !server.open {
			say(client, f, server, "the struct writes no such field")
		}
	}
	for _, f := range server.all {
		if _, ok := client.field(f.Name); ok || f.May || client.open {
			continue
		}
		if _, ok := client.spelt(f.Name); !ok {
			say(server, f, client, "the type on the other side does not have it")
		}
	}
	return out
}
