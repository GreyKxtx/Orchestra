// Package uiscan looks at how the pages of a project are written: whether a
// text can be told from its ground, whether a button has a name and can be
// reached with the keyboard, whether a text is left out of the dictionaries.
//
// It reads the source and draws nothing, so it knows only what one place says
// by itself. What depends on another place is left out; what could not be read
// is a Spot of its own, of the kind Unread.
//
// Pages and styles are read here. Scripts go through Parse: do not run Markup
// and Dictionaries over projects of others before how deep a file may be is
// bounded there.
package uiscan

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Spot is a place to look at.
type Spot struct {
	Kind, File, Subject string
	Line                int
	Facts               map[string]string
}

// The kinds of a Spot.
const (
	// LowContrast: Subject is the selector. Facts: "color", "background",
	// "ratio", "need", and "theme" where it is not the usual one.
	LowContrast = "low_contrast"
	// NoName: a button or a field that says nothing to who cannot see it.
	NoName = "no_name"
	// NoKeyboard: something that is clicked and is no button. Facts: "missing".
	NoKeyboard = "no_keyboard"
	// Untranslated: a text in the page though the project has dictionaries.
	Untranslated = "untranslated"
	// MissingKey: Subject is the key. Facts: "in" and "missing", languages. With
	// "what" = "file" it is no key but a file that a language has not at all.
	MissingKey = "missing_key"
	// MaybeMissingKey says the same of an object that only looks like a
	// dictionary: a suspicion, for it may be any table by language.
	MaybeMissingKey = "maybe_missing_key"
	// Unread is no finding: this file, or a part of it, was not looked at.
	// Facts: "why". Whoever gets one cannot say that the rest is clean.
	Unread = "unread"
)

const (
	mostBytes   = 1 << 20 // of a file
	mostThemes  = 8
	mostLook    = 50_000_000 // characters that are gone through for variables
	mostNested  = 20_000_000 // and for selectors of rules inside others
	longValue   = 2000
	longSubject = 120

	whyLarge = "it is larger than 1 MiB"
	whyCut   = "it ends in the middle"
	whyOver  = "it was stopped"
)

func unread(file string, line int, why string) Spot {
	return Spot{Kind: Unread, File: file, Line: line, Facts: map[string]string{"why": why}}
}

// inOrder sorts by place.
func inOrder(spots []Spot) []Spot {
	slices.SortStableFunc(spots, func(a, b Spot) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Subject, b.Subject))
	})
	return spots
}

// short is one line of a text.
func short(s string) string {
	s = strings.ToValidUTF8(strings.Join(strings.Fields(s[:min(len(s), 4*longSubject)]), " "), "")
	if r := []rune(s); len(r) > longSubject {
		s = string(r[:longSubject]) + "…"
	}
	return s
}

// Styles finds rules of CSS whose text can hardly be told from its ground:
// under 4.5 to 1, or 3 for large text. It looks at .css files and at the
// <style> of .html and .vue; other languages for styles are not read. The two
// colours have to stand in one rule. Variables are followed through the
// project, in each theme by itself; where a rule or a variable is set
// differently in several places, which one counts is not known and nothing is
// said. When ctx ends, what is left is a Spot of the kind Unread.
func Styles(ctx context.Context, files map[string][]byte) []Spot {
	spots, _ := styles(ctx, files)
	return spots
}

func styles(ctx context.Context, files map[string][]byte) ([]Spot, int) {
	s := sheets{vars: map[string]map[string][]defined{}, inPlace: map[string]bool{}, set: map[string]uint64{}, themes: []string{""}}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		src := files[file]
		page := isPage(file)
		if path.Ext(file) != ".css" && !page {
			continue
		}
		if ctx.Err() != nil {
			return inOrder(append(s.spots, unread(file, 0, whyOver))), s.work
		}
		if len(src) > mostBytes {
			s.spots = append(s.spots, unread(file, 0, whyLarge))
			continue
		}
		if !page {
			s.read(file, string(src), 1)
			continue
		}
		read, work := readHTML(string(src))
		s.work += work
		if read.cut > 0 {
			s.spots = append(s.spots, unread(file, read.cut, whyCut))
		}
		for _, style := range read.styles {
			s.read(file, style.text, style.line)
		}
	}
	if len(s.themes) > mostThemes {
		s.spots = append(s.spots, unread(s.themeAt, 0, fmt.Sprintf("there are more than %d themes, the others are not looked at", mostThemes)))
		s.themes = s.themes[:mostThemes]
	}
	for i := range s.rules {
		if ctx.Err() != nil {
			s.spots = append(s.spots, unread(s.rules[i].file, s.rules[i].line, whyOver))
			break
		}
		s.look(&s.rules[i])
	}
	if s.looked > mostLook {
		s.spots = append(s.spots, unread(s.rules[len(s.rules)-1].file, 0, "the variables lead too far, not all are followed"))
	}
	return inOrder(s.spots), s.work + s.looked
}

type sheets struct {
	rules   []rule
	vars    map[string]map[string][]defined // name → theme → values
	inPlace map[string]bool                 // variables that are set for a part of the page
	set     map[string]uint64               // theme, selector → the colours it is given; 0 for several
	themes  []string                        // "" is the usual one
	themeAt string                          // the file that had the last of them
	spots   []Spot
	work    int
	looked  int
	nested  int
}

type defined struct{ file, value string }

// rule is one block with what it sets.
type rule struct {
	file      string
	prelude   string
	selectors []selector
	set       map[string]string
	images    bool // it had a picture as its ground at some time
	line      int  // of the colour
	where     *places
}

// places is for what a variable of a rule is set.
type places struct {
	themes  []string // of the whole page in them
	inPlace bool     // of a part of a page
}

type selector struct{ theme, rest string }

// frame is a block that is open.
type frame struct {
	kind  int
	theme string // that the system asks for
	rule  rule
}

const (
	aGroup = iota // @media, @layer
	aRule
	skipped // what is no part of the screen
)

var (
	named    = regexp.MustCompile(`\s*\[data-[\w-]*(?:theme|mode|scheme|color)[\w-]*\s*[~|^$*]?=\s*["']?([\w-]+)["']?\s*(?:[is]\s*)?\]|\.([\w-]+)`)
	aTheme   = regexp.MustCompile(`^(?:(?:theme|mode|vscode)-.+|.+-(?:theme|mode)|dark|light)$`)
	without  = regexp.MustCompile(`:not\([^()]*\)`)
	asked    = regexp.MustCompile(`prefers-color-scheme\s*:\s*(dark|light)`)
	noScreen = regexp.MustCompile(`(?i)^@(?:media\s+(?:only\s+)?(?:print|speech)\b|media\b.*forced-colors|(?:-webkit-)?keyframes\b|font-face\b|page\b|property\b|counter-style\b|font-feature-values\b)`)
	theRoot  = regexp.MustCompile(`^(?::root|html|body|:host|\*|::before|::after|\*::before|\*::after|::backdrop|html body|:root body)?$`)
	isOff    = regexp.MustCompile(`(?i)disabled`)
	aHeading = regexp.MustCompile(`(?:^|[\s>])h[1-3]$`)
)

// read goes through one sheet.
func (s *sheets) read(file, src string, line int) {
	var open []frame
	var text strings.Builder // of the prelude or the declaration, without notes
	begins := line
	brackets := 0
	finish := func() {
		if len(open) > 0 {
			s.declare(&open[len(open)-1], text.String(), begins)
		}
		text.Reset()
		brackets = 0
	}
	put := func(part string) {
		if text.Len() == 0 {
			if part[0] <= ' ' {
				return
			}
			begins = line
		}
		text.WriteString(part)
	}
	for i := 0; i < len(src); {
		s.work++
		c := src[i]
		end := i + 1
		switch {
		case strings.HasPrefix(src[i:], "/*"):
			after := strings.Index(src[i+2:], "*/")
			if after < 0 {
				s.spots = append(s.spots, unread(file, line, whyCut))
				return
			}
			end = i + after + 4
			put(" ")
		case c == '"' || c == '\'':
			for end < len(src) && src[end] != c && src[end] != '\n' {
				if src[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(src) {
				s.spots = append(s.spots, unread(file, line, whyCut))
				return
			}
			end++
			put(src[i:end])
		case c == '\\' && i+1 < len(src):
			end++
			put(src[i:end])
		case c == ';' && brackets == 0:
			finish()
		case c == '{':
			open = append(open, s.open(open, file, text.String(), line))
			text.Reset()
			brackets = 0
		case c == '}':
			finish()
			if len(open) > 0 {
				s.close(open[len(open)-1])
				open = open[:len(open)-1]
			}
		default:
			if c == '(' {
				brackets++
			} else if c == ')' {
				brackets = max(brackets-1, 0)
			}
			put(src[i:end])
		}
		line += strings.Count(src[i:end], "\n")
		i = end
	}
	if len(open) > 0 {
		s.spots = append(s.spots, unread(file, line, whyCut))
	}
}

// open begins a block.
func (s *sheets) open(above []frame, file, prelude string, line int) frame {
	s.work += len(prelude)
	prelude = strings.Join(strings.Fields(prelude), " ")
	var f frame
	outer := ""
	if n := len(above); n > 0 {
		if above[n-1].kind == skipped {
			return frame{kind: skipped}
		}
		f.theme, outer = above[n-1].theme, above[n-1].rule.prelude
	}
	switch {
	case strings.HasPrefix(prelude, "@"):
		if noScreen.MatchString(prelude) {
			return frame{kind: skipped}
		}
		if m := asked.FindStringSubmatch(prelude); m != nil {
			f.theme = m[1]
		}
		if outer == "" {
			return f
		}
		prelude = outer // what stands in it is for the rule around it
	case outer == "":
	case strings.Contains(prelude, "&"):
		prelude = strings.Replace(prelude, "&", outer, 1)
	default:
		prelude = outer + " " + prelude
	}
	if len(above) > 0 && len(prelude) > longValue {
		return frame{kind: skipped} // nested so deep that nobody can tell what it is for
	}
	if len(above) > 0 {
		if s.nested += len(prelude); s.nested > mostNested {
			if s.nested-len(prelude) <= mostNested {
				s.spots = append(s.spots, unread(file, line, "too many rules stand inside others, those from here on are not looked at"))
			}
			return frame{kind: skipped}
		}
	}
	s.work += len(prelude)
	f.kind = aRule
	f.rule = rule{file: file, prelude: prelude, set: map[string]string{}}
	for part := range strings.SplitSeq(prelude, ",") {
		f.rule.selectors = append(f.rule.selectors, selectorOf(part, f.theme))
	}
	return f
}

// selectorOf takes the theme out of a selector.
func selectorOf(text, theme string) selector {
	if strings.Contains(text, ":not(") {
		text = without.ReplaceAllString(text, "")
	}
	// Most have no theme, and there may be very many.
	if !slices.ContainsFunc([]string{"[data-", "dark", "light", "theme", "mode", "vscode"}, func(s string) bool { return strings.Contains(text, s) }) {
		return selector{theme, strings.Join(strings.Fields(text), " ")}
	}
	var rest strings.Builder
	at := 0
	for _, m := range named.FindAllStringSubmatchIndex(text, -1) {
		name := ""
		if m[2] >= 0 {
			name = text[m[2]:m[3]]
		} else if name = text[m[4]:m[5]]; !aTheme.MatchString(name) {
			continue
		}
		theme = strings.ToLower(name)
		for _, usual := range []string{"dark", "light"} {
			if strings.Contains(theme, usual) {
				theme = usual
			}
		}
		rest.WriteString(text[at:m[0]])
		at = m[1]
	}
	rest.WriteString(text[at:])
	return selector{theme, strings.Join(strings.Fields(rest.String()), " ")}
}

// places works out once what holds for every variable of a rule.
func (s *sheets) places(r *rule) *places {
	if r.where != nil {
		return r.where
	}
	r.where = &places{}
	for _, sel := range r.selectors {
		s.work++
		s.theme(sel.theme, r.file)
		if !theRoot.MatchString(sel.rest) {
			r.where.inPlace = true
		} else if !slices.Contains(r.where.themes, sel.theme) && slices.Contains(s.themes, sel.theme) {
			r.where.themes = append(r.where.themes, sel.theme)
		}
	}
	return r.where
}

// declare takes one "name: value".
func (s *sheets) declare(f *frame, text string, line int) {
	name, value, ok := strings.Cut(text, ":")
	if !ok || f.kind != aRule {
		return
	}
	s.work += len(text)
	name, value = strings.TrimSpace(name), strings.TrimSpace(value)
	if at := strings.LastIndexByte(value, '!'); at >= 0 && strings.EqualFold(strings.TrimSpace(value[at+1:]), "important") {
		value = strings.TrimSpace(value[:at])
	}
	if strings.HasPrefix(name, "--") {
		f.rule.set[name] = value
		where := s.places(&f.rule)
		for _, theme := range where.themes {
			s.work++
			s.define(name, theme, defined{f.rule.file, value})
		}
		if where.inPlace {
			s.inPlace[name] = true
		}
		return
	}
	switch name = strings.ToLower(name); name {
	case "background", "background-color", "background-image":
		f.rule.images = f.rule.images || isImage(value)
		if name == "background-image" {
			return
		}
		name = "background"
	case "color":
		f.rule.line = line
	case "font":
		delete(f.rule.set, "font-size")
		delete(f.rule.set, "font-weight")
	case "font-size", "font-weight", "opacity", "visibility", "display", "filter", "mix-blend-mode", "background-clip", "-webkit-background-clip",
		"-webkit-text-fill-color":
	default:
		return
	}
	f.rule.set[name] = value
}

func (s *sheets) define(name, theme string, d defined) {
	if s.vars[name] == nil {
		s.vars[name] = map[string][]defined{}
	}
	all := s.vars[name][theme]
	if n := len(all); n > 0 && all[n-1].file == d.file { // files come one after another
		all[n-1] = d
		return
	}
	s.vars[name][theme] = append(all, d)
}

func (s *sheets) theme(name, file string) {
	if len(s.themes) <= mostThemes && !slices.Contains(s.themes, name) {
		s.themes = append(s.themes, name)
		s.themeAt = file
	}
}

func (s *sheets) close(f frame) {
	if f.kind != aRule {
		return
	}
	color, ground := f.rule.set["color"], f.rule.set["background"]
	if color == "" && ground == "" && !f.rule.images {
		return
	}
	s.work += len(color) + len(ground)
	colors := max(hash(color+"\x00"+ground), 1)
	for _, sel := range f.rule.selectors {
		s.work++
		s.theme(sel.theme, f.rule.file)
		what := colors
		key := f.rule.key(sel.theme, sel.rest)
		if had, ok := s.set[key]; ok && had != what {
			what = 0
		}
		s.set[key] = what
	}
	if color != "" && ground != "" && !f.rule.images {
		s.rules = append(s.rules, f.rule)
	}
}

// key names a selector: in a page or a module of its own it is another one.
func (r *rule) key(theme, selector string) string {
	if strings.Contains(r.file, ".module.") || isPage(r.file) {
		return r.file + "\x00" + theme + "\x00" + selector
	}
	return theme + "\x00" + selector
}

func hash(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := range len(s) {
		h = (h ^ uint64(s[i])) * 1099511628211
	}
	return h
}

func isImage(value string) bool {
	value = strings.ToLower(value)
	return slices.ContainsFunc([]string{"url(", "gradient(", "image", "element(", "paint("}, func(s string) bool { return strings.Contains(value, s) })
}

// look works out the contrast of a rule in every theme.
func (s *sheets) look(r *rule) {
	for _, name := range []string{"filter", "mix-blend-mode", "background-clip", "-webkit-background-clip", "-webkit-text-fill-color"} {
		if v := r.set[name]; v != "" && v != "none" && v != "normal" && v != "border-box" && v != "padding-box" {
			return
		}
	}
	if o := r.set["opacity"]; o != "" && o != "1" && o != "100%" || r.set["visibility"] == "hidden" || r.set["display"] == "none" || isOff.MatchString(r.prelude) {
		return
	}
	type pair struct{ color, ground rgb }
	said := map[pair]bool{}
	done := map[string]bool{}
	for _, sel := range r.selectors[:min(len(r.selectors), 50)] {
		if s.set[r.key(sel.theme, sel.rest)] == 0 {
			continue
		}
		themes := s.themes
		if sel.theme != "" {
			themes = []string{sel.theme}
		}
		for _, theme := range themes {
			if _, other := s.set[r.key(theme, sel.rest)]; other && theme != sel.theme {
				continue // this theme has a rule of its own
			}
			if done[theme] || !slices.Contains(s.themes, theme) {
				continue
			}
			done[theme] = true
			color, ok := s.color(r, theme, r.set["color"])
			if !ok {
				continue
			}
			ground, ok := s.ground(r, theme)
			if !ok || color == ground { // of one colour: there is no text on it
				continue
			}
			ratio, need := contrast(color, ground), s.need(r, theme, sel)
			if ratio >= need || said[pair{color, ground}] {
				continue
			}
			said[pair{color, ground}] = true
			facts := map[string]string{"color": color.String(), "background": ground.String(),
				"ratio": fmt.Sprintf("%.2f", math.Floor(ratio*100)/100), "need": strconv.FormatFloat(need, 'g', -1, 64)}
			if theme != "" {
				facts["theme"] = theme
			}
			s.spots = append(s.spots, Spot{Kind: LowContrast, File: r.file, Subject: short(r.prelude), Line: r.line, Facts: facts})
		}
	}
}

// value puts the values of variables into a text. ok is false when one of them
// is not known, or there is no end to them.
func (s *sheets) value(r *rule, theme, text string) (string, bool) {
	for range 50 {
		s.looked += min(len(text), longValue)
		if len(text) > longValue || s.looked > mostLook {
			return "", false
		}
		at := strings.LastIndex(text, "var(") // the innermost comes last
		if at < 0 {
			return text, true
		}
		depth, end := 0, at+3
		for ; end < len(text); end++ {
			if text[end] == '(' {
				depth++
			} else if text[end] == ')' {
				if depth--; depth == 0 {
					break
				}
			}
		}
		if end >= len(text) {
			return "", false
		}
		name, instead, has := strings.Cut(text[at+4:end], ",")
		value, state := s.variable(r, theme, strings.TrimSpace(name))
		if state == unsure || state == unset && !has {
			return "", false
		}
		if state == unset {
			value = strings.TrimSpace(instead)
		}
		if len(value) > longValue {
			return "", false
		}
		text = text[:at] + value + text[end+1:]
	}
	return "", false
}

const (
	unset = iota
	unsure
	known
)

func (s *sheets) variable(r *rule, theme, name string) (string, int) {
	if v, ok := r.set[name]; ok {
		return v, known
	}
	if s.inPlace[name] {
		return "", unsure
	}
	themes := []string{theme, ""}
	if theme == "" {
		themes = themes[1:]
	}
	for _, theme := range themes {
		all := s.vars[name][theme]
		if len(all) == 0 {
			continue
		}
		if i, ok := slices.BinarySearchFunc(all, r.file, func(d defined, file string) int { return cmp.Compare(d.file, file) }); ok {
			return all[i].value, known
		}
		for i, d := range all {
			s.looked++
			if i > 20 || d.value != all[0].value {
				return "", unsure
			}
		}
		return all[0].value, known
	}
	return "", unset
}

func (s *sheets) color(r *rule, theme, text string) (rgb, bool) {
	text, ok := s.value(r, theme, text)
	if !ok {
		return rgb{}, false
	}
	return parseColor(text)
}

// ground is the one colour a background has.
func (s *sheets) ground(r *rule, theme string) (found rgb, ok bool) {
	text, ok := s.value(r, theme, r.set["background"])
	if !ok || isImage(text) {
		return rgb{}, false
	}
	parts, ok := words(text)
	count := 0
	for _, p := range parts {
		if c, is := parseColor(p); is {
			found, count = c, count+1
		} else if strings.Contains(p, "(") || strings.EqualFold(p, "transparent") || strings.HasPrefix(p, "#") {
			return rgb{}, false
		}
	}
	return found, ok && count == 1
}

// words are the parts of a value; ok is false when it has several layers.
func words(text string) (out []string, ok bool) {
	depth, begin := 0, -1
	for i := range len(text) {
		if begin < 0 && text[i] > ' ' {
			begin = i
		}
		if begin >= 0 && depth == 0 && text[i] <= ' ' {
			out = append(out, text[begin:i])
			begin = -1
		}
		switch text[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return nil, false
			}
		}
	}
	if begin >= 0 {
		out = append(out, text[begin:])
	}
	return out, true
}

var (
	aSize   = regexp.MustCompile(`^(\d*\.?\d+)(px|pt|rem)$`)
	aFont   = regexp.MustCompile(`(?:^|\s)(\d*\.?\d+[a-z%]+)(?:\s*/|\s)`)
	aWeight = regexp.MustCompile(`(?:^|\s)(bold|bolder|[1-9]00)\s`)
)

// need is the least contrast for the text: 4.5, or 3 when it is large or may be.
func (s *sheets) need(r *rule, theme string, sel selector) float64 {
	size, ok := s.value(r, theme, r.set["font-size"])
	weight, ok2 := s.value(r, theme, r.set["font-weight"])
	font, ok3 := s.value(r, theme, r.set["font"])
	if !ok || !ok2 || !ok3 {
		return 3
	}
	if font != "" {
		if m := aFont.FindStringSubmatch(font); m != nil && size == "" {
			size = m[1]
		} else if size == "" {
			return 3
		}
		if m := aWeight.FindStringSubmatch(font); m != nil && weight == "" {
			weight = m[1]
		}
	}
	heading := aHeading.MatchString(sel.rest)
	if size == "" {
		if heading {
			return 3
		}
		return 4.5
	}
	m := aSize.FindStringSubmatch(strings.ToLower(size))
	if m == nil {
		return 3
	}
	px, _ := strconv.ParseFloat(m[1], 64)
	px *= map[string]float64{"px": 1, "pt": 4.0 / 3, "rem": 16}[m[2]]
	number, _ := strconv.Atoi(weight)
	bold := number >= 700 || strings.HasPrefix(weight, "bold") || weight == "" && heading
	if px >= 24 || bold && px >= 18.66 {
		return 3
	}
	return 4.5
}
