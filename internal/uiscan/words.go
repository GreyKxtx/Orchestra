package uiscan

import (
	"bytes"
	"encoding/json"
	"errors"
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
	why        string // why it is not known, or not whole
	line       int
	words      map[string]int // the key → its line
}

// Dictionaries finds keys that one language of a dictionary has and another
// has not. Dictionaries are .json, .yml, .yaml, .js and .ts files that are
// named after a language and lie in a folder like "locales" or "i18n", and
// objects in scripts whose keys are languages. A language of one country
// ("en-GB") takes what it has not from its language, when that is there.
func Dictionaries(files map[string][]byte) []Spot {
	var spots []Spot
	groups := map[string][]dictionary{}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		for _, d := range read(file, files[file]) {
			if d.why != "" {
				spots = append(spots, unread(d.file, d.line, d.why))
			}
			groups[d.group] = append(groups[d.group], d)
		}
	}
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		spots = append(spots, compare(groups[group])...)
	}
	return inOrder(spots)
}

// HasWords reports that a project has a dictionary, which is what Markup asks.
func HasWords(files map[string][]byte) bool {
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if _, _, ok := langOf(file); ok || len(read(file, files[file])) > 0 {
			return true
		}
	}
	return false
}

// compare finds the keys that are not in all languages.
func compare(all []dictionary) []Spot {
	// "en" goes first: most write a text in it before the others.
	slices.SortStableFunc(all, func(a, b dictionary) int {
		if (a.lang == "en") != (b.lang == "en") {
			if a.lang == "en" {
				return -1
			}
			return 1
		}
		return strings.Compare(a.lang, b.lang)
	})
	langs := map[string]bool{}
	for _, d := range all {
		langs[d.lang] = true
	}
	var whole []dictionary
	for _, d := range all {
		base, _, country := strings.Cut(d.lang, "-")
		if d.why == "" && !(country && langs[base]) {
			whole = append(whole, d)
		}
	}
	var spots []Spot
	seen := map[string]bool{}
	for i, d := range whole {
		for _, key := range slices.Sorted(maps.Keys(d.words)) {
			if seen[key] {
				continue
			}
			seen[key] = true
			var in, missing []string
			for j, other := range whole {
				if _, ok := other.words[key]; ok {
					in = append(in, other.lang)
				} else if j != i {
					missing = append(missing, other.lang)
				}
			}
			if len(missing) > 0 {
				spots = append(spots, Spot{Kind: MissingKey, File: d.file, Subject: short(key), Line: d.words[key],
					Facts: map[string]string{"in": some(in), "missing": some(missing)}})
			}
		}
	}
	return spots
}

func some(langs []string) string {
	if len(langs) > 20 {
		langs = append(slices.Clone(langs[:20]), "…")
	}
	return strings.Join(langs, ", ")
}

const codes = " aa ab ae af ak am an ar as av ay az ba be bg bh bi bm bn bo br bs ca ce ch co cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj fo fr fy ga gd gl gn gu gv ha he hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks ku kv kw ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny oc oj om or os pa pi pl ps pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss st su sv sw ta te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh yi yo za zh zu fil "

var (
	aCode     = regexp.MustCompile(`^([a-z]{2,3})(?:[-_]([A-Za-z]{4}|[A-Z]{2}|[a-z]{2}|[0-9]{3}))?$`)
	wordsDir  = regexp.MustCompile(`(?i)^_?(?:locales?|i18n|l10n|intl|nls|lang|langs|languages?|translations?|messages|strings)$`)
	scriptDir = regexp.MustCompile(`(?i)^_?(?:locales?|i18n|l10n|intl|nls|translations?|messages)$`)
	wordsName = regexp.MustCompile(`(?i)^(?:messages|strings|translations?|locale|lang|i18n)[._-](.+)$`)
	inScript  = regexp.MustCompile(`["']?\b([a-z]{2}(?:[-_][A-Za-z]{2})?)["']?\s*:\s*\{`)
	aForm     = regexp.MustCompile(`^(.+)_(?:zero|one|two|few|many|other|plural)$`)
	forms     = map[string]bool{"zero": true, "one": true, "two": true, "few": true, "many": true, "other": true}
)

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
	dirs := strings.Split(path.Dir(file), "/")
	marked := slices.ContainsFunc(dirs, marker.MatchString)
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
func read(file string, src []byte) []dictionary {
	lang, group, ok := langOf(file)
	if !ok {
		return catalogue(file, src)
	}
	d := dictionary{file: file, lang: lang, group: group, words: map[string]int{}}
	var err error
	switch {
	case len(src) > mostBytes:
		d.why = whyLarge
	case isJS(file):
		d.why = d.script(src)
	case path.Ext(file) == ".json":
		err = d.json(src)
	default:
		err = d.yaml(src)
	}
	if err != nil {
		d.why = err.Error()
	}
	return []dictionary{d}
}

var (
	errNotWords = errors.New("this is no dictionary that can be read")
	errDeep     = errors.New("it is nested too deep, or its keys are too long")
)

const (
	whyElsewhere = "a part of its words comes from another place"
	mostDeep     = 30
	longKey      = 1000
)

// add takes one key. The forms of a number differ by language.
func (d *dictionary) add(key string, line int) {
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
func (d *dictionary) script(src []byte) (why string) {
	tree, why := script(d.file, src)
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
		}
	})
	return why
}

func keyOf(n *sitter.Node, src []byte) string {
	s := n.Content(src)
	if n.Type() == "string" && len(s) >= 2 {
		return s[1 : len(s)-1]
	}
	return s
}

// catalogue finds objects in a script whose keys are languages.
func catalogue(file string, src []byte) (out []dictionary) {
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
	tree, why := script(file, src)
	if why != "" {
		return []dictionary{{file: file, group: file, why: why}}
	}
	defer tree.Close()
	walk(tree.RootNode(), func(n *sitter.Node) bool {
		if n.Type() != "object" {
			return true
		}
		var found []dictionary
		only := true
		children(n, func(p *sitter.Node) {
			name, value := p.ChildByFieldName("key"), plain(p.ChildByFieldName("value"))
			if !only || p.Type() != "pair" || name == nil || value == nil || value.Type() != "object" {
				only = false
				return
			}
			d := dictionary{file: file, lang: language(keyOf(name, src)), line: lineOf(p), words: map[string]int{}}
			if d.lang == "" {
				only = false
				return
			}
			d.group = file + ":" + strings.Repeat("0", len(out)+1)
			if p.HasError() {
				d.why = whyInPart
			} else {
				d.why = d.object(value, src, "", 0)
			}
			found = append(found, d)
		})
		if !only || len(found) < 2 {
			return true
		}
		out = append(out, found...)
		return false
	}, func() {})
	return out
}
