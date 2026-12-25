// Package apidiff compares what a project promised to those who call it with
// what it promises now: the methods, routes and fields its source files name.
//
// It reads text only and knows no types. A name is reported as removed only
// when nothing says that it may still be there under another roof: in a type
// that is now embedded, extended or referred to, in a group of routes, in a
// file that could not be read. What is not found that way stays silent.
package apidiff

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// The kinds of a Name.
const (
	Method     = "method"     // of a table, a switch over a method, or a constant "Method…"
	Route      = "route"      // "GET /a/{}", or "/a" for every verb
	JSON       = "json"       // "Type.field" of a Go struct, by its tag, also of those nobody outside reads
	TypeScript = "typescript" // "Type" and "Type.field", exported, if only to another file of the program; no methods of classes
	OpenAPI    = "openapi"    // "GET /a/{}", "GET /a/{} ?q", "Schema" and "Schema.field"
	Proto      = "proto"      // "Message.field", "Service.Call", "Enum.VALUE"
	Schema     = "schema"     // "file.field" of a JSON Schema, and "Type.field" of the types in it
)

// Name is one thing others may call or read.
type Name struct {
	Kind, Name, File string
	Line             int
}

// Gap is a file that was not read, or not whole.
type Gap struct {
	File, Why string
	family    string          // "" when what was not understood is kept by its name
	words     map[string]bool // that stand in it; nil when nobody knows
}

// Surface is what files promise. Use Merge to join those of several files.
type Surface struct {
	Names []Name
	// Versions are the numbers of the contract: a constant with "Version" in
	// its name by "folder Name", the version of a description, the package of a
	// proto file that ends in "v1".
	Versions map[string]string
	Unread   []Gap

	links  map[string][]string // a type or a field → the types its fields come from
	types  map[string]bool     // that are declared
	quiet  map[string]bool     // names that are there but are not promised by a tag or an export
	hidden map[string]bool     // names of types that are not exported
	loose  map[string]bool     // texts of Go code that are no method or route yet
	worked int
	// numbers are the Versions by where they hold: a file, or the folder of a
	// contract with a "/" at its end.
	numbers map[string]map[string]string
}

const (
	mostBytes = 4 << 20
	mostWords = 32 << 20  // of a file that is only looked through for words
	mostWork  = 2_000_000 // for one file
	mostNames = 100_000   // of one file
	longName  = 500
	mostDeep  = 200

	whyNotGiven = "it could not be read"
	whyLarge    = "it is larger than 4 MiB"
	whyEmpty    = "it is empty"
	whyBroken   = "it cannot be parsed"
	whyInPart   = "a part of it cannot be parsed"
	whyTooMuch  = "there is too much in it, not all is read"
	whyDeep     = "it is nested too deep, or its names are too long"
)

// Of reads one file; path is from the root of the project, with "/". A src of
// nil stands for a file that could not be read. Tests and the code of others
// that lies in the project promise nothing.
func Of(path string, src []byte) Surface {
	b := builder{file: path, left: mostWork}
	b.s.Versions = map[string]string{}
	b.s.links, b.s.types, b.s.quiet = map[string][]string{}, map[string]bool{}, map[string]bool{}
	b.s.numbers = map[string]map[string]string{}
	b.s.hidden, b.s.loose = map[string]bool{}, map[string]bool{}
	read := b.reader()
	if read == nil || leftOut(path) {
		return b.s
	}
	switch {
	case src == nil:
		b.gap(whyNotGiven, nil)
	case len(src) > mostBytes:
		b.gap(whyLarge, src)
	case len(src) == 0 && b.family != data && b.family != plainJS:
		b.gap(whyEmpty, src)
	default:
		b.spend(1 + len(src)/16)
		if why := read(src); why != "" {
			b.gap(why, src)
		} else if b.left <= 0 {
			b.gap(cmp.Or(b.why, whyTooMuch), src)
		} else if b.why != "" {
			b.gap(b.why, src)
		}
	}
	b.s.Names = sorted(b.s.Names)
	b.s.Names = slices.CompactFunc(b.s.Names, func(a, c Name) bool { return a.Kind == c.Kind && a.Name == c.Name })
	return b.s
}

// The families of files: a gap in one tells nothing of the others.
const (
	golang  = "go"
	script  = "ts"
	plainJS = "js"
	proto   = "proto"
	data    = "data"
)

// families are where the names of a kind may stand.
var families = map[string][]string{
	Method: {golang}, Route: {golang, script, plainJS}, JSON: {golang}, TypeScript: {script}, Proto: {proto}, OpenAPI: {data}, Schema: {data},
}

type builder struct {
	file   string
	family string
	s      Surface
	left   int
	why    string // the first thing that was not followed to its end
}

func (b *builder) reader() func([]byte) string {
	switch strings.ToLower(path.Ext(b.file)) {
	case ".go":
		b.family = golang
		return b.golang
	case ".ts", ".tsx", ".mts", ".cts":
		b.family = script
		return b.script
	case ".js", ".jsx", ".mjs", ".cjs":
		b.family = plainJS
		return b.script
	case ".proto":
		b.family = proto
		return b.proto
	case ".json", ".yaml", ".yml":
		b.family = data
		return b.data
	}
	return nil
}

var (
	otherDir = regexp.MustCompile(`(?i)(?:^|/)(?:tests?|testdata|__tests__|__mocks__|__fixtures__|fixtures|vendor|node_modules|third_party)/`)
	testFile = regexp.MustCompile(`(?i)(?:_test\.go|[.-](?:test|spec)\.[cm]?[jt]sx?)$`)
	contract = regexp.MustCompile(`(?i)^(?:protocol|contracts?|api|proto|schemas?|wire|rpc|openapi|swagger)$`)
	noNumber = regexp.MustCompile(`(?i)^(?:min|max|old|legacy)|(?:^|_)(?:min|max)_`)
	aWord    = regexp.MustCompile(`[\w$-]+`)
)

func setOf(words string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

func leftOut(file string) bool { return otherDir.MatchString(file) || testFile.MatchString(file) }

func (b *builder) spend(n int) bool {
	b.s.worked += n
	b.left -= n
	return b.left > 0
}

func (b *builder) gap(why string, src []byte) {
	g := Gap{File: b.file, Why: why, family: b.family}
	if src != nil && len(src) <= mostWords {
		g.words = map[string]bool{}
		for _, at := range aWord.FindAllIndex(src, -1) {
			if at[1]-at[0] <= longName {
				g.words[string(src[at[0]:at[1]])] = true
			}
		}
		b.s.worked += 1 + len(src)/16
	}
	b.s.Unread = append(b.s.Unread, g)
}

func key(kind, name string) string { return kind + " " + name }

// fits is false for names nobody writes; the file then counts as not read whole.
func (b *builder) fits(name string) bool {
	if len(name) > longName {
		b.why = cmp.Or(b.why, whyDeep)
		return false
	}
	return b.spend(1 + len(name)/16)
}

// add keeps a name; false when it is no use to look inside it.
func (b *builder) add(kind, name string, line int) bool {
	if !b.fits(name) {
		return false
	}
	if len(b.s.Names) >= mostNames {
		b.left = 0
		return false
	}
	b.s.Names = append(b.s.Names, Name{kind, name, b.file, line})
	return true
}

func (b *builder) link(kind, from, to string) {
	if to != "" && from != to && b.fits(from) && b.fits(to) {
		b.s.links[key(kind, from)] = append(b.s.links[key(kind, from)], to)
	}
}

// number keeps a constant of a contract that counts its versions.
func (b *builder) number(name, value string) {
	if !strings.Contains(strings.ToLower(name), "version") || noNumber.MatchString(name) || value == "" || len(name) > longName {
		return
	}
	dirs := strings.Split(path.Dir(b.file), "/")
	for i, dir := range slices.Backward(dirs) {
		if contract.MatchString(dir) {
			b.version(strings.Join(dirs[:i+1], "/")+"/", dir+" "+name, value)
			return
		}
	}
}

func (b *builder) version(where, key, value string) {
	value = value[:min(len(value), 100)]
	raise(b.s.Versions, key, value)
	b.s.at(where, key, value)
}

func (s *Surface) at(where, key, value string) {
	if s.numbers[where] == nil {
		s.numbers[where] = map[string]string{}
	}
	raise(s.numbers[where], key, value)
}

// raise keeps the greater of two numbers with one name.
func raise(all map[string]string, key, value string) {
	had, ok := all[key]
	if up, down := compare(had, value) < 0, compare(value, had) < 0; !ok || up && !down || up == down && had < value {
		all[key] = value
	}
}

func sorted(names []Name) []Name {
	slices.SortFunc(names, func(a, b Name) int {
		return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Name, b.Name), strings.Compare(a.File, b.File), a.Line-b.Line)
	})
	return names
}

// Merge joins the surfaces of files, in any order.
func Merge(all []Surface) Surface {
	out := Surface{Versions: map[string]string{}, links: map[string][]string{}, types: map[string]bool{},
		quiet: map[string]bool{}, hidden: map[string]bool{}, loose: map[string]bool{}, numbers: map[string]map[string]string{}}
	for _, s := range all {
		out.Names = append(out.Names, s.Names...)
		out.Unread = append(out.Unread, s.Unread...)
		out.worked += s.worked
		for k, v := range s.Versions {
			raise(out.Versions, k, v)
		}
		for where, all := range s.numbers {
			for k, v := range all {
				out.at(where, k, v)
			}
		}
		for k, v := range s.links {
			out.links[k] = append(out.links[k], v...)
		}
		maps.Copy(out.types, s.types)
		maps.Copy(out.quiet, s.quiet)
		maps.Copy(out.hidden, s.hidden)
		maps.Copy(out.loose, s.loose)
	}
	for k, v := range out.links {
		slices.Sort(v)
		out.links[k] = slices.Compact(v)
	}
	out.Names = slices.Compact(sorted(out.Names))
	slices.SortFunc(out.Unread, byFile)
	return out
}

func byFile(a, b Gap) int {
	return cmp.Or(strings.Compare(a.File, b.File), strings.Compare(a.Why, b.Why))
}

var (
	aParameter = regexp.MustCompile(`\{[^{}/]*\}|<[^<>/]*>|(/)[:*][^/]*`)
	aVerb      = regexp.MustCompile(`^(GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS|TRACE|CONNECT)[ \t]+(/.*)$`)
)

// plainPath is a path whose parameters have no names.
func plainPath(p string) string { return aParameter.ReplaceAllString(p, "$1{}") }

func (b *builder) addRoute(verb, path string, line int) {
	b.add(Route, strings.TrimSpace(verb+" "+plainPath(path)), line)
}
