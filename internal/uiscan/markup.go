package uiscan

import (
	"context"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// Markup looks at one page (.html, .vue) or one script with JSX (.jsx, .tsx,
// .js): buttons and fields without a name, clicks without a keyboard and, when
// the project has dictionaries, texts that are in none. Other files give
// nothing. An element that is given attributes nobody can see here is left out.
// When ctx ends first, a Spot of the kind Unread is all there is.
func Markup(ctx context.Context, path string, src []byte, hasWords bool) []Spot {
	m := marks{file: path, hasWords: hasWords}
	switch {
	case ctx.Err() != nil && (isPage(path) || isScript(path)):
		return []Spot{unread(path, 0, whyOver)}
	case isPage(path):
		if len(src) > mostBytes {
			return []Spot{unread(path, 0, whyLarge)}
		}
		read, _ := readHTML(string(src))
		if m.page = read; read.cut > 0 {
			m.spots = append(m.spots, unread(path, read.cut, whyCut))
		}
	case isScript(path):
		tree, why := script(ctx, path, src)
		if why != "" {
			return []Spot{unread(path, 0, why)}
		}
		defer tree.Close()
		if m.page = readScript(tree.RootNode(), src); tree.RootNode().HasError() {
			m.spots = append(m.spots, unread(path, 0, whyInPart))
		}
	default:
		return nil
	}
	m.look()
	return inOrder(m.spots)
}

func isScript(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".jsx", ".tsx", ".js":
		return true
	}
	return false
}

type marks struct {
	file     string
	hasWords bool
	page     *page
	spots    []Spot
	labels   map[string]bool // the ids labels are for
	anyLabel bool            // one of them is not known
}

// state is what is known of an element by what is around it and in it.
type state struct {
	hidden   bool // nobody meets it
	labelled bool // it is in a label, or in a part that may have one
	keys     bool // it or something around it listens to the keyboard
	asIs     bool // its text is not to be translated
	named    bool // it has text or a name in it
	maybe    bool // it may have
	controls bool // it has a button or a field in it
}

var (
	ownPart  = regexp.MustCompile(`^[A-Z]|[.-]`) // a part of the project or of a library
	anIcon   = regexp.MustCompile(`Icon|Svg|SVG|Spinner|Chevron|^(?:Fa|Md|Io|Bi|Hi|Fi)[A-Z]`)
	aField   = regexp.MustCompile(`Label|Field|FormItem|FormControl|FormGroup`)
	turnsTo  = regexp.MustCompile(`^(?:Trans|Translate|FormattedMessage|T|I18n|i18n-t)$`)
	behind   = regexp.MustCompile(`(?i)overlay|backdrop|scrim`)
	onlyStop = regexp.MustCompile(`^\s*(?:(?:async\s*)?\(?\s*\w*\s*(?::\s*[\w.<>]+\s*)?\)?\s*=>\s*)?\{?\s*(?:\w+\.(?:stopPropagation|preventDefault)\(\)\s*;?\s*)+\}?\s*$`)
	clicks   = []string{"onclick", "@click", "v-on:click", "(click)", "ng-click"}
	keyNames = regexp.MustCompile(`^(?:@|v-on:|\(|on)key(?:down|up|press)`)
	native   = map[string]bool{"button": true, "input": true, "select": true, "textarea": true, "summary": true, "option": true, "label": true,
		"details": true, "audio": true, "video": true, "area": true, "iframe": true, "dialog": true, "form": true, "body": true, "html": true}
	leftAsIs = map[string]bool{"code": true, "pre": true, "kbd": true, "samp": true, "var": true, "script": true, "style": true, "svg": true, "math": true}
)

func (m *marks) look() {
	all := m.page.elements
	is := make([]state, len(all))
	m.labels = map[string]bool{}
	for i := range all {
		e := &all[i]
		if a, ok := e.get("for"); ok {
			m.labels[idOf(a)] = true
			m.anyLabel = m.anyLabel || a.some
		}
		s := &is[i]
		if e.parent >= 0 {
			around := is[e.parent]
			s.hidden, s.labelled, s.keys, s.asIs = around.hidden, around.labelled, around.keys, around.asIs
		}
		m.own(e, s)
	}
	for i := len(all) - 1; i >= 0; i-- {
		e, s := &all[i], &is[i]
		if e.parent < 0 {
			continue
		}
		around := &is[e.parent]
		if s.hidden && !around.hidden {
			continue // it adds nothing
		}
		// What can be chosen is no name of the field.
		around.named = around.named || s.named && e.tag != "option" && e.tag != "optgroup"
		around.maybe = around.maybe || s.maybe
		around.controls = around.controls || s.controls || native[e.tag] && e.tag != "label" || e.tag == "a"
	}
	if m.hasWords && !strings.EqualFold(path.Ext(m.file), ".vue") { // there it is a note
		m.untranslated(&element{texts: m.page.texts})
	}
	for i := range all {
		e, s := &all[i], &is[i]
		if s.hidden || e.open && isEnded(e.tag) {
			continue
		}
		m.name(e, s)
		m.keyboard(e, s)
		if m.hasWords && !s.asIs {
			m.untranslated(e)
		}
	}
}

// isEnded is a tag whose end has to be there to know what is in it. A page or
// a list may go on.
func isEnded(tag string) bool { return !endsLast[tag] && tag != "html" && tag != "body" }

func idOf(a attr) string {
	if a.some {
		return "\x00" + a.value
	}
	return a.value
}

// says reports an attribute that has something in it, or may have.
func (e *element) says(name string) bool {
	a, ok := e.get(name)
	return ok && (a.some || strings.TrimSpace(a.value) != "" && a.value != "true")
}

// own is what an element says of itself.
func (m *marks) own(e *element, s *state) {
	component := ownPart.MatchString(e.tag)
	if a, ok := e.get("aria-hidden"); ok && a.value != "false" && !a.some {
		s.hidden = true
	}
	if a, ok := e.get("hidden"); ok && a.value != "false" && !a.some {
		s.hidden = true
	}
	s.labelled = s.labelled || e.tag == "label" || component && (aField.MatchString(e.tag) || e.says("label") || e.says("title"))
	if a, ok := e.get("translate"); ok && a.value == "no" {
		s.asIs = true
	}
	s.asIs = s.asIs || leftAsIs[e.tag] || turnsTo.MatchString(e.tag)
	for _, a := range e.attrs {
		s.keys = s.keys || keyNames.MatchString(a.name)
		s.asIs = s.asIs || a.name == "data-i18n" || a.name == "v-t" || a.name == "i18n"
		switch {
		case strings.HasPrefix(a.name, "data-i18n"), a.name == "v-text", a.name == "v-html", a.name == "v-t", a.name == "innerhtml",
			a.name == "textcontent", a.name == "dangerouslysetinnerhtml", a.name == "children":
			s.named = true
		}
	}
	if e.tag == "script" || e.tag == "style" || e.tag == "template" {
		return
	}
	s.maybe = s.maybe || e.some || e.unknown
	for _, name := range []string{"aria-label", "aria-labelledby", "title"} {
		s.named = s.named || e.says(name)
	}
	if e.tag == "img" || component {
		s.named = s.named || e.says("alt")
	}
	for _, t := range e.texts {
		s.named = s.named || e.tag != "textarea" && strings.TrimSpace(t.text) != ""
	}
	if component && !e.icon && !anIcon.MatchString(e.tag) {
		s.maybe = true
	}
}

func (m *marks) name(e *element, s *state) {
	if s.named || s.maybe {
		return
	}
	role, _ := e.get("role")
	switch {
	case e.tag == "button", role.value == "button" && !ownPart.MatchString(e.tag):
	case e.tag == "input":
		switch kind, _ := e.get("type"); {
		case kind.some:
			return
		case strings.EqualFold(kind.value, "hidden"), strings.EqualFold(kind.value, "submit"), strings.EqualFold(kind.value, "reset"):
			return
		case strings.EqualFold(kind.value, "button") && e.says("value"), strings.EqualFold(kind.value, "image") && e.says("alt"):
			return
		}
		if m.hasLabel(e, s) {
			return
		}
	case e.tag == "select", e.tag == "textarea":
		if m.hasLabel(e, s) {
			return
		}
	default:
		return
	}
	m.spots = append(m.spots, Spot{Kind: NoName, File: m.file, Subject: shown(e), Line: e.line})
}

func (m *marks) hasLabel(e *element, s *state) bool {
	if s.labelled {
		return true
	}
	id, ok := e.get("id")
	return ok && (m.labels[idOf(id)] || id.some || m.anyLabel)
}

// shown names an element for a person.
func shown(e *element) string {
	for _, name := range []string{"id", "name", "class"} {
		a, ok := e.get(name)
		words := strings.Fields(a.value)
		if !ok || a.some || len(words) == 0 {
			continue
		}
		switch name {
		case "id":
			return short(e.tag + "#" + words[0])
		case "class":
			return short(e.tag + "." + words[0])
		}
		return short(e.tag + "[name=" + words[0] + "]")
	}
	return short(e.tag)
}

func (m *marks) keyboard(e *element, s *state) {
	if ownPart.MatchString(e.tag) || native[e.tag] || e.unknown || s.controls {
		return
	}
	if _, ok := e.get("href"); ok && e.tag == "a" {
		return
	}
	clicked := false
	for _, a := range e.attrs {
		name, _, _ := strings.Cut(a.name, ".")
		for _, click := range clicks {
			if name == click {
				clicked = a.value != "" && a.value != "true" && !onlyStop.MatchString(a.value)
			}
		}
	}
	role, hasRole := e.get("role")
	class, _ := e.get("class")
	if !clicked || role.value == "presentation" || role.value == "none" || behind.MatchString(class.value) {
		return
	}
	if edit, ok := e.get("contenteditable"); ok && edit.value != "false" {
		return
	}
	var missing []string
	if !hasRole {
		missing = append(missing, "role")
	}
	own := false
	for _, a := range e.attrs {
		own = own || keyNames.MatchString(a.name)
	}
	// In a list or a menu the whole has the focus and the keys.
	if _, ok := e.get("tabindex"); !ok && !(hasRole && s.keys && !own) {
		missing = append(missing, "tabindex")
	}
	if !s.keys {
		missing = append(missing, "keys")
	}
	if len(missing) > 0 {
		m.spots = append(m.spots, Spot{Kind: NoKeyboard, File: m.file, Subject: shown(e), Line: e.line,
			Facts: map[string]string{"missing": strings.Join(missing, ", ")}})
	}
}

func (m *marks) untranslated(e *element) {
	said := map[string]bool{} // a title often says the label again
	add := func(s string, line int) {
		if isSentence(s) && !said[s] {
			said[s] = true
			m.spots = append(m.spots, Spot{Kind: Untranslated, File: m.file, Subject: short(s), Line: line})
		}
	}
	for _, t := range e.texts {
		add(t.text, t.line)
	}
	for _, name := range []string{"aria-label", "title", "placeholder", "alt"} {
		if _, ok := e.get("data-i18n-" + name); ok {
			continue
		}
		if a, ok := e.get(name); ok && !a.some {
			add(a.value, e.line)
		}
	}
}

// isSentence reports two words or more that are not a name: a name has a large
// letter at the head of every word.
func isSentence(s string) bool {
	words, small := 0, false
	for _, w := range strings.Fields(s[:min(len(s), 4*longSubject)]) {
		if strings.ContainsAny(w, "/@{}<>=_\\") || strings.Contains(w, "::") {
			continue // an address, a path, a piece of code
		}
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) })
		letters := []rune(w)
		if len(letters) < 2 {
			continue
		}
		words++
		small = small || unicode.IsLower(letters[0]) || !unicode.IsUpper(letters[0]) && !unicode.IsTitle(letters[0])
	}
	return words >= 2 && small
}
