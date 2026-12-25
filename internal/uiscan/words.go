package uiscan

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"gopkg.in/yaml.v3"
)

// dictionary is the words of one language.
type dictionary struct {
	file, lang string
	group      string // the same in all languages
	family     string // of the groups that every language should have; "" when there is one only
	part       string // the name of the group in it
	why        string // why it is not known, or not whole
	line       int
	words      map[string]int // the key → its line
	size       int            // of all keys
	// What an object in a script has under its keys.
	texts, others int
	maybe         bool // it only looks like a dictionary
}

// Dictionaries finds keys that one language of a dictionary has and another
// has not, and files a language has not at all. Dictionaries are .json, .yml,
// .yaml, .js and .ts files that are named after a language and lie in a folder
// like "locales" or "i18n", and objects in scripts whose keys are languages. As
// many short words are the code of a language too, such an object counts only
// when it is in a place or given to a library for translations. Elsewhere one
// with texts under mostly the same keys is a suspicion, unless its keys may all
// be countries; in a place one whose keys may all be sizes, tags or words of
// English is. The name "messages" alone, which the parts of a chat have too,
// makes a place of data and of modules with nothing but the object. A language of one country ("en-GB") takes what
// it has not from its language, when that is there. When ctx ends, what is left
// is a Spot of the kind Unread.
func Dictionaries(ctx context.Context, files map[string][]byte) []Spot {
	var spots []Spot
	groups := map[string][]dictionary{}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if ctx.Err() != nil {
			return inOrder(append(spots, unread(file, 0, whyOver)))
		}
		for _, d := range read(ctx, file, files[file]) {
			if d.why != "" {
				spots = append(spots, unread(d.file, d.line, d.why))
			}
			groups[d.group] = append(groups[d.group], d)
		}
	}
	families := map[string][]dictionary{}
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		found, _ := compare(groups[group])
		spots = append(spots, found...)
		if family := groups[group][0].family; family != "" {
			families[family] = append(families[family], groups[group]...)
		}
	}
	for _, family := range slices.Sorted(maps.Keys(families)) {
		spots = append(spots, lost(families[family])...)
	}
	return inOrder(spots)
}

// HasWords reports that a project has a dictionary, which is what Markup asks.
// What only looks like one does not count.
// Once ctx has ended the answer says nothing.
func HasWords(ctx context.Context, files map[string][]byte) bool {
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if ctx.Err() != nil {
			return false
		}
		if _, _, ok := langOf(file); ok && !(isJS(file) && onlyMessages(file)) || slices.ContainsFunc(read(ctx, file, files[file]), func(d dictionary) bool { return d.lang != "" && !d.maybe }) {
			return true
		}
	}
	return false
}

// enFirst sorts languages: most write a text in English before the others.
func enFirst(a, b string) int {
	if (a == "en") != (b == "en") {
		if a == "en" {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// languages are those that should have all, in order: neither one that was not
// read as a whole nor a country's that has its language beside it.
func languages(all []dictionary) []string {
	part := map[string]bool{}
	for _, d := range all {
		part[d.lang] = part[d.lang] || d.why != ""
	}
	var out []string
	for _, lang := range slices.SortedFunc(maps.Keys(part), enFirst) {
		base, _, country := strings.Cut(lang, "-")
		if _, ok := part[base]; !part[lang] && !(country && ok) {
			out = append(out, lang)
		}
	}
	return out
}

// absent are the languages that are not in some of them, both in order. No
// more are looked for than are shown.
func absent(langs, in []string) (out []string) {
	for _, lang := range langs {
		if len(in) > 0 && in[0] == lang {
			in = in[1:]
		} else if out = append(out, lang); len(out) > mostShown {
			break
		}
	}
	return out
}

// compare finds the keys that are not in all languages. The number is of what
// was looked at.
func compare(all []dictionary) ([]Spot, int) {
	type place struct {
		d  *dictionary // the first that has it
		in []string
	}
	langs := languages(all)
	of := map[string][]*dictionary{}
	for i := range all {
		of[all[i].lang] = append(of[all[i].lang], &all[i])
	}
	places := map[string]*place{}
	work := len(all)
	for _, lang := range langs {
		for _, d := range of[lang] {
			for key := range d.words {
				work++
				p := places[key]
				if p == nil {
					p = &place{d: d}
					places[key] = p
				}
				if n := len(p.in); n == 0 || p.in[n-1] != lang {
					p.in = append(p.in, lang)
				}
			}
		}
	}
	var spots []Spot
	for _, key := range slices.Sorted(maps.Keys(places)) {
		p := places[key]
		missing := absent(langs, p.in)
		work += len(p.in) + len(missing)
		if len(missing) > 0 {
			kind := MissingKey
			if p.d.maybe {
				kind = MaybeMissingKey
			}
			spots = append(spots, Spot{Kind: kind, File: p.d.file, Subject: short(key), Line: p.d.words[key],
				Facts: map[string]string{"in": some(p.in), "missing": some(missing)}})
		}
	}
	return spots, work
}

// lost finds the files that a language has not, when it has others beside them.
func lost(all []dictionary) (spots []Spot) {
	langs := languages(all)
	for len(all) > 0 { // they come group by group
		n := 1
		for n < len(all) && all[n].group == all[0].group {
			n++
		}
		var in []string
		var first *dictionary
		for i := range n {
			d := &all[i]
			if d.why != "" || len(d.words) == 0 {
				in, first = nil, nil // what it is, is not known
				break
			}
			in = append(in, d.lang)
			if first == nil || enFirst(d.lang, first.lang) < 0 {
				first = d
			}
		}
		slices.SortFunc(in, enFirst)
		in = slices.Compact(in)
		known := slices.DeleteFunc(slices.Clone(in), func(lang string) bool { return !slices.Contains(langs, lang) })
		if missing := absent(langs, known); first != nil && len(missing) > 0 {
			spots = append(spots, Spot{Kind: MissingKey, File: first.file, Subject: short(first.part),
				Facts: map[string]string{"in": some(in), "missing": some(missing), "what": "file"}})
		}
		all = all[n:]
	}
	return spots
}

const mostShown = 20 // languages

func some(langs []string) string {
	if len(langs) > mostShown {
		langs = append(slices.Clone(langs[:mostShown]), "…")
	}
	return strings.Join(langs, ", ")
}

const codes = " aa ab ae af ak am an ar as av ay az ba be bg bh bi bm bn bo br bs ca ce ch co cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj fo fr fy ga gd gl gn gu gv ha he hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks ku kv kw ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny oc oj om or os pa pi pl ps pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss st su sv sw ta te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh yi yo za zh zu fil "

var (
	aCode     = regexp.MustCompile(`^([a-z]{2,3})(?:[-_]([A-Za-z]{4}|[A-Z]{2}|[a-z]{2}|[0-9]{3}))?$`)
	wordsDir  = regexp.MustCompile(`(?i)^_?(?:locales?|i18n|l10n|intl|nls|lang|langs|languages?|translations?|messages|strings)$`)
	scriptDir = regexp.MustCompile(`(?i)^_?(?:locales?|i18n|l10n|intl|nls|translations?)$`)
	messages  = regexp.MustCompile(`(?i)(?:^|[._-])messages(?:[._-]|$)`)
	wordsName = regexp.MustCompile(`(?i)^(?:messages|strings|translations?|locale|lang|i18n)[._-](.+)$`)
	inScript  = regexp.MustCompile(`["']?\b([a-z]{2}(?:[-_][A-Za-z]{2})?)["']?\s*:\s*\{`)
	knownName = regexp.MustCompile(`(?i)(?:^|[._-])(?:i18n|l10n|locales?|translations?)(?:[._-]|$)`)
	library   = regexp.MustCompile(`(?:from|import|require\()\s*["'](?:@?[\w.-]+/)?(?:i18n[\w-]*|[\w-]*-i18n(?:ext)?|i18next[\w-]*|[\w-]*-i18next|react-intl|next-intl|polyglot|node-polyglot|rosetta|typesafe-i18n)["'/]`)
	forWords  = regexp.MustCompile(`(?i)^(?:resources|messages|translations?|locales?|dictionar(?:y|ies)|phrases)$`)
	aForm     = regexp.MustCompile(`^(.+)_(?:zero|one|two|few|many|other|plural)$`)
	forms     = map[string]bool{"zero": true, "one": true, "two": true, "few": true, "many": true, "other": true}
)

// otherWords are codes of languages that stand for something else as often:
// sizes, tags, and words of English.
var otherWords = setOf("sm lg hr br li tr th tt ml mr mt ms my id no is as to so it or os an am be he hi se st")

// alsoCountries are codes of languages that are the code of a country, or used
// as one, too: a table by country has the look of a dictionary.
var alsoCountries = setOf("ae af am ar as az ba be bg bh bi bm bn bo br bs ca ch co cr cu cv cy de dz ee es et eu fi fj fo fr ga gd gl gn gu hr ht hu id ie io is it kg ki km kn kr kw ky la lb li lt lu lv mg mh mk ml mn mr ms mt my na ne ng nl no nr om pa pl ps pt ro ru rw sa sc sd se sg si sk sl sm sn so sr ss st sv tg th tk tl tn to tr tt tw ug uk uz ve vi za")

// aboutLanguages are what a table of the languages has, which is no dictionary.
var aboutLanguages = setOf("dir direction rtl ltr font fontfamily flag icon emoji name nativename native label title code iso iso2 iso3 locale lang language country region currency dateformat timeformat datelocale")

func setOf(words string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

// language is the code of a language as it is compared, "" for other words.
func language(s string) string {
	m := aCode.FindStringSubmatch(s)
	if m == nil || !strings.Contains(codes, " "+m[1]+" ") {
		return ""
	}
	if m[2] == "" {
		return m[1]
	}
	return m[1] + "-" + m[2]
}

func isJS(file string) bool {
	switch path.Ext(file) {
	case ".js", ".ts", ".mjs", ".jsx", ".tsx":
		return !strings.HasSuffix(file, ".d.ts")
	}
	return false
}

// onlyMessages reports that nothing but the name "messages" says that a file is
// for translations. The parts of a chat are called so too.
func onlyMessages(file string) bool {
	dirs := strings.Split(path.Dir(file), "/")
	name := strings.TrimSuffix(path.Base(file), path.Ext(file))
	return !knownName.MatchString(name) && !slices.ContainsFunc(dirs, scriptDir.MatchString) &&
		(messages.MatchString(name) || slices.ContainsFunc(dirs, messagesDir))
}

func messagesDir(dir string) bool { return strings.EqualFold(strings.TrimPrefix(dir, "_"), "messages") }

// isPart is a file with a part of the page in it.
func isPart(file string) bool { return path.Ext(file) == ".tsx" || path.Ext(file) == ".jsx" }

// langOf tells the language from the path, and the path without it.
func langOf(file string) (lang, group string, ok bool) {
	ext := path.Ext(file)
	marker := wordsDir
	switch {
	case isJS(file):
		marker = scriptDir
	case ext != ".json" && ext != ".yml" && ext != ".yaml":
		return "", "", false
	}
	if isPart(file) && onlyMessages(file) {
		return "", "", false
	}
	dirs := strings.Split(path.Dir(file), "/")
	marked := slices.ContainsFunc(dirs, func(dir string) bool { return marker.MatchString(dir) || messagesDir(dir) })
	name := strings.TrimSuffix(path.Base(file), ext)
	if m := wordsName.FindStringSubmatch(name); m != nil && language(m[1]) != "" {
		return language(m[1]), path.Join(path.Dir(file), name[:len(name)-len(m[1])]+"*"), true
	}
	if !marked {
		return "", "", false
	}
	if lang = language(name); lang != "" {
		return lang, path.Join(path.Dir(file), "*"), true
	}
	if at := strings.LastIndexAny(name, "._"); at >= 0 && language(name[at+1:]) != "" {
		return language(name[at+1:]), path.Join(path.Dir(file), name[:at+1]+"*"), true
	}
	for i, dir := range slices.Backward(dirs) {
		if lang = language(dir); lang != "" {
			dirs[i] = "*"
			return lang, path.Join(strings.Join(dirs, "/"), name), true
		}
	}
	return "", "", false
}

// read gives the dictionaries of a file.
func read(ctx context.Context, file string, src []byte) []dictionary {
	lang, group, ok := langOf(file)
	if !ok {
		return catalogue(ctx, file, src)
	}
	d := dictionary{file: file, lang: lang, group: group, words: map[string]int{}}
	if above, after, ok := strings.Cut(group, "*/"); ok { // a folder for each language
		d.family, d.part = above+"*/", after
	} else if name := strings.TrimSuffix(path.Base(group), "*"); name != "" { // "menu.en.json"
		d.family, d.part = path.Dir(group)+"/?", strings.TrimRight(name, "._-")
	}
	var err error
	switch {
	case len(src) > mostBytes:
		d.why = whyLarge
	case isJS(file):
		d.why = d.script(ctx, src)
	case path.Ext(file) == ".json":
		if err = d.json(src); path.Base(file) == "messages.json" && slices.Contains(strings.Split(path.Dir(file), "/"), "_locales") {
			d.extension()
		}
	default:
		err = d.yaml(src)
	}
	if d.why == errNotWords.Error() && isJS(file) && otherWords[lang] && onlyMessages(file) {
		return nil // "messages/to.ts", which has no words in it
	}
	if err != nil {
		d.why = err.Error()
	} else if d.size > mostKeys && d.why == "" {
		d.why = "there is too much in it"
	}
	return []dictionary{d}
}

// extension leaves the words of an extension for a browser: beside "message"
// there are notes for translators, which only one language has to have.
func (d *dictionary) extension() {
	all := d.words
	d.words = map[string]int{}
	for key, line := range all {
		if name, ok := strings.CutSuffix(key, ".message"); ok && !strings.Contains(name, ".") {
			d.words[name] = line
		}
	}
}

var (
	errNotWords = errors.New("this is no dictionary that can be read")
	errDeep     = errors.New("it is nested too deep, or its keys are too long")
)

const (
	whyElsewhere = "a part of its words comes from another place"
	mostDeep     = 30
	longKey      = 1000
	mostKeys     = 8 << 20 // characters of all keys of a file
)

// add takes one key. The forms of a number differ by language.
func (d *dictionary) add(key string, line int) {
	if d.size += len(key); d.size > mostKeys {
		return
	}
	if m := aForm.FindStringSubmatch(key); m != nil {
		key = m[1]
	} else if at := strings.LastIndexByte(key, '.'); at > 0 && forms[key[at+1:]] {
		key = key[:at]
	}
	if _, ok := d.words[key]; !ok {
		d.words[key] = line
	}
}

func under(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func (d *dictionary) json(src []byte) error {
	src = bytes.TrimPrefix(src, []byte("\ufeff"))
	r := json.NewDecoder(bytes.NewReader(src))
	line, seen := 1, 0
	at := func() int {
		to := int(r.InputOffset())
		line += bytes.Count(src[seen:to], []byte("\n"))
		seen = to
		return line
	}
	first, err := r.Token()
	if err != nil || first != json.Delim('{') {
		return errNotWords
	}
	type open struct {
		prefix string
		list   bool
	}
	stack := []open{{}}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		if !r.More() {
			if _, err := r.Token(); err != nil {
				return errNotWords
			}
			stack = stack[:len(stack)-1]
			continue
		}
		key := top.prefix
		if !top.list {
			t, err := r.Token()
			name, ok := t.(string)
			if err != nil || !ok {
				return errNotWords
			}
			key = under(top.prefix, name)
		}
		begins := at()
		t, err := r.Token()
		if err != nil {
			return errNotWords
		}
		mark, isOpen := t.(json.Delim)
		switch {
		case isOpen && (len(stack) > mostDeep || len(key) > longKey):
			return errDeep
		case isOpen && (mark == '[' || top.list): // a list is one word, whatever is in it
			if !top.list {
				d.add(key, begins)
			}
			stack = append(stack, open{key, true})
			if mark == '{' {
				// The names in it are no keys.
				if err := skipObject(r); err != nil {
					return errNotWords
				}
				stack = stack[:len(stack)-1]
			}
		case isOpen:
			stack = append(stack, open{key, false})
		case !top.list:
			d.add(key, begins)
		}
	}
	if _, err := r.Token(); !errors.Is(err, io.EOF) {
		return errNotWords
	}
	return nil
}

// skipObject goes to the end of an object whose begin was read.
func skipObject(r *json.Decoder) error {
	for depth := 1; depth > 0; {
		t, err := r.Token()
		if err != nil {
			return err
		}
		switch t {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
	return nil
}

func (d *dictionary) yaml(src []byte) (err error) {
	defer func() {
		if recover() != nil { // the parser is not ours
			err = errNotWords
		}
	}()
	var doc yaml.Node
	if yaml.Unmarshal(src, &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return errNotWords
	}
	top := doc.Content[0]
	// Rails puts the language on top.
	if len(top.Content) == 2 && language(top.Content[0].Value) == d.lang && top.Content[1].Kind == yaml.MappingNode {
		top = top.Content[1]
	}
	left := 200_000
	var walk func(n *yaml.Node, prefix string, deep int) error
	walk = func(n *yaml.Node, prefix string, deep int) error {
		if deep > mostDeep || len(prefix) > longKey {
			return errDeep
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if left--; left < 0 {
				return errors.New("there is too much in it")
			}
			name, value := n.Content[i], n.Content[i+1]
			if value.Kind == yaml.AliasNode {
				value = value.Alias
			}
			key := under(prefix, name.Value)
			if name.Value == "<<" {
				key = prefix
			}
			if value.Kind == yaml.MappingNode {
				if err := walk(value, key, deep+1); err != nil {
					return err
				}
			} else {
				d.add(key, name.Line)
			}
		}
		return nil
	}
	return walk(top, "", 0)
}

// script reads the object a file gives out.
func (d *dictionary) script(ctx context.Context, src []byte) (why string) {
	tree, why := script(ctx, d.file, src)
	if why != "" {
		return why
	}
	defer tree.Close()
	if tree.RootNode().HasError() {
		return whyInPart
	}
	vars := map[string]*sitter.Node{}
	var given *sitter.Node
	var single []*sitter.Node
	declared := func(n *sitter.Node) {
		children(n, func(v *sitter.Node) {
			name, value := v.ChildByFieldName("name"), plain(v.ChildByFieldName("value"))
			if v.Type() == "variable_declarator" && name != nil && value != nil && value.Type() == "object" {
				vars[name.Content(src)] = value
				single = append(single, value)
			}
		})
	}
	children(tree.RootNode(), func(n *sitter.Node) {
		switch n.Type() {
		case "lexical_declaration", "variable_declaration":
			declared(n)
		case "export_statement":
			if of := n.ChildByFieldName("declaration"); of != nil {
				declared(of)
			} else if of := n.ChildByFieldName("value"); of != nil {
				given = plain(of)
			}
		case "expression_statement": // module.exports = {…}
			if a := n.NamedChild(0); a != nil && a.Type() == "assignment_expression" {
				if to := a.ChildByFieldName("left"); to != nil && strings.HasSuffix(to.Content(src), "exports") {
					given = plain(a.ChildByFieldName("right"))
				}
			}
		}
	})
	if given == nil && len(single) == 1 {
		given = single[0]
	}
	if given != nil && given.Type() == "identifier" {
		given = vars[given.Content(src)]
	}
	if given == nil || given.Type() != "object" {
		return errNotWords.Error()
	}
	return d.object(given, src, "", 0)
}

// plain takes off what stands around an object: brackets, a type, a function
// that gives it back.
func plain(n *sitter.Node) *sitter.Node {
	for range mostDeep {
		if n == nil {
			return nil
		}
		switch n.Type() {
		case "parenthesized_expression", "as_expression", "satisfies_expression":
			n = n.NamedChild(0)
		case "call_expression":
			args := n.ChildByFieldName("arguments")
			if args == nil || args.NamedChildCount() != 1 || args.NamedChild(0).Type() != "object" {
				return n
			}
			n = args.NamedChild(0)
		default:
			return n
		}
	}
	return nil
}

// object takes the keys of an object; why is set when not all are here.
func (d *dictionary) object(n *sitter.Node, src []byte, prefix string, deep int) (why string) {
	if deep > mostDeep || len(prefix) > longKey {
		return errDeep.Error()
	}
	children(n, func(p *sitter.Node) {
		name, value := p.ChildByFieldName("key"), plain(p.ChildByFieldName("value"))
		switch {
		case p.Type() == "shorthand_property_identifier":
			d.add(under(prefix, p.Content(src)), lineOf(p))
		case p.Type() == "method_definition" && p.ChildByFieldName("name") != nil:
			d.add(under(prefix, p.ChildByFieldName("name").Content(src)), lineOf(p))
		case p.Type() != "pair" || name == nil || value == nil || name.Type() == "computed_property_name":
			why = whyElsewhere
		case value.Type() == "object":
			if inner := d.object(value, src, under(prefix, keyOf(name, src)), deep+1); inner != "" {
				why = inner
			}
		default:
			d.add(under(prefix, keyOf(name, src)), lineOf(p))
			d.weigh(value)
		}
	})
	return why
}

// weigh notes whether a value may be a text. A function may give one.
func (d *dictionary) weigh(value *sitter.Node) {
	switch value.Type() {
	case "string", "template_string":
		d.texts++
	case "arrow_function", "function", "function_expression":
	case "array":
		children(value, func(part *sitter.Node) {
			if typ := part.Type(); typ == "string" || typ == "template_string" {
				d.texts++
			} else {
				d.others++
			}
		})
	default:
		d.others++
	}
}

func keyOf(n *sitter.Node, src []byte) string {
	s := n.Content(src)
	if n.Type() == "string" && len(s) >= 2 {
		return s[1 : len(s)-1]
	}
	return s
}

// catalogue finds objects in a script whose keys are languages.
func catalogue(ctx context.Context, file string, src []byte) (out []dictionary) {
	if !isJS(file) || len(src) > mostBytes {
		return nil
	}
	langs := map[string]bool{}
	for _, m := range inScript.FindAllSubmatch(src, -1) {
		if l := language(string(m[1])); l != "" {
			langs[l] = true
		}
	}
	if len(langs) < 2 {
		return nil
	}
	tree, why := script(ctx, file, src)
	if why != "" {
		return []dictionary{{file: file, group: file, why: why}}
	}
	defer tree.Close()
	inPlace := knownName.MatchString(strings.TrimSuffix(path.Base(file), path.Ext(file))) ||
		slices.ContainsFunc(strings.Split(path.Dir(file), "/"), scriptDir.MatchString) ||
		onlyMessages(file) && !isPart(file) && onlyOneObject(tree.RootNode())
	hasLibrary := library.Match(src)
	var names []string // what the nodes around are the value of
	walk(tree.RootNode(), func(n *sitter.Node) bool {
		typ, name := n.Type(), ""
		if len(names) > 0 {
			name = names[len(names)-1]
		}
		if typ == "pair" || typ == "variable_declarator" {
			name = ""
			if of := cmp.Or(n.ChildByFieldName("key"), n.ChildByFieldName("name")); of != nil && of.EndByte()-of.StartByte() < 100 {
				name = keyOf(of, src)
			}
		}
		names = append(names, name)
		if typ != "object" || !onlyLanguages(n, src) {
			return true
		}
		var found []dictionary
		children(n, func(p *sitter.Node) {
			d := dictionary{file: file, lang: language(keyOf(p.ChildByFieldName("key"), src)), line: lineOf(p), words: map[string]int{}}
			d.group = fmt.Sprintf("%s:%08d", file, len(out))
			if p.HasError() {
				d.why = whyInPart
			} else if d.why = d.object(plain(p.ChildByFieldName("value")), src, "", 0); d.why == "" && d.size > mostKeys {
				d.why = "there is too much in it"
			}
			found = append(found, d)
		})
		is, sure := areWords(found, inPlace, hasLibrary && forWords.MatchString(name))
		if !is {
			return true
		}
		for i := range found {
			found[i].maybe = !sure
		}
		out = append(out, found...)
		return false
	}, func() { names = names[:len(names)-1] })
	return out
}

// onlyLanguages reports that all keys of an object are languages, two at least,
// with an object each.
func onlyLanguages(n *sitter.Node, src []byte) bool {
	langs := map[string]bool{}
	c := sitter.NewTreeCursor(n)
	defer c.Close()
	for ok := c.GoToFirstChild(); ok; ok = c.GoToNextSibling() {
		p := c.CurrentNode()
		if !p.IsNamed() || p.Type() == "comment" {
			continue
		}
		name, value := p.ChildByFieldName("key"), plain(p.ChildByFieldName("value"))
		if p.Type() != "pair" || name == nil || value == nil || value.Type() != "object" {
			return false
		}
		lang := language(keyOf(name, src))
		if lang == "" {
			return false
		}
		langs[lang] = true
	}
	return len(langs) >= 2
}

// onlyOneObject reports that a module has one object and no code: beside it are
// types, what is taken from elsewhere, and its name given out.
func onlyOneObject(root *sitter.Node) bool {
	objects, only := 0, true
	value := func(n *sitter.Node) {
		if n = plain(n); n != nil && n.Type() == "object" {
			objects++
		} else if n == nil || n.Type() != "identifier" {
			only = false
		}
	}
	declared := func(n *sitter.Node) {
		switch n.Type() {
		case "lexical_declaration", "variable_declaration":
			children(n, func(v *sitter.Node) { value(v.ChildByFieldName("value")) })
		case "type_alias_declaration", "interface_declaration":
		default:
			only = false
		}
	}
	children(root, func(n *sitter.Node) {
		switch n.Type() {
		case "import_statement":
		case "export_statement":
			if of := n.ChildByFieldName("declaration"); of != nil {
				declared(of)
			} else if of := n.ChildByFieldName("value"); of != nil {
				value(of)
			}
		case "expression_statement":
			if a := n.NamedChild(0); a != nil && a.Type() == "assignment_expression" { // module.exports = {…}
				value(a.ChildByFieldName("right"))
			} else if a == nil || a.Type() != "string" { // "use strict"
				only = false
			}
		default:
			declared(n)
		}
	})
	return only && objects == 1
}

// areWords judges what stands under languages: is it a dictionary, and is that
// sure. place says that the file is one for translations, given that a library
// for them gets it.
func areWords(all []dictionary, place, given bool) (is, sure bool) {
	in := map[string]map[string]bool{} // the key → its languages
	langs := map[string]bool{}
	clear, table, countries, texts, others := false, true, true, 0, 0
	for _, d := range all {
		langs[d.lang] = true
		clear = clear || !otherWords[d.lang]
		countries = countries && alsoCountries[d.lang]
		texts += d.texts
		others += d.others
		for key := range d.words {
			table = table && aboutLanguages[strings.ToLower(key)]
			if in[key] == nil {
				in[key] = map[string]bool{}
			}
			in[key][d.lang] = true
		}
	}
	if place || given {
		if table && len(in) > 0 {
			return false, false
		}
		// Without a text it may still be one whose words are not to be read here.
		return clear || texts > 0 && others == 0, clear || given
	}
	if !clear || table || countries || texts == 0 || others > 0 {
		return false, false
	}
	common := 0
	for _, of := range in {
		if 2*len(of) > len(langs) {
			common++
		}
	}
	return common >= 3 && 3*common >= 2*len(in), false
}
