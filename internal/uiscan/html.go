package uiscan

import (
	"html"
	"path"
	"regexp"
	"strings"
)

func isPage(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".html", ".htm", ".vue":
		return true
	}
	return false
}

// page is the elements of a file in the order they begin.
type page struct {
	elements []element
	texts    []text // that stand in no element
	styles   []text
	cut      int // the line where the file ends in the middle of something
}

type text struct {
	text string
	line int
}

// element is a tag. parent is its place in the list, -1 for none.
type element struct {
	tag     string
	line    int
	parent  int
	attrs   []attr
	texts   []text
	some    bool // it has content that is worked out while the program runs
	unknown bool // some of its attributes are not known
	open    bool // the file ends before it does, or it cannot be read inside
	icon    bool // of a set of icons
}

type attr struct {
	name, value string
	some        bool // the value is worked out while the program runs
}

// get gives an attribute by its name in small letters.
func (e *element) get(name string) (attr, bool) {
	for _, a := range e.attrs {
		if a.name == name {
			return a, true
		}
	}
	return attr{}, false
}

var (
	noContent = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
		"link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}
	// onlyText have no tags inside.
	onlyText = map[string]bool{"script": true, "style": true, "textarea": true, "title": true, "iframe": true, "noembed": true, "xmp": true}
	// endsLast is ended by another of its kind.
	endsLast = map[string]bool{"li": true, "option": true, "tr": true, "td": true, "th": true, "p": true, "dt": true, "dd": true}
	// programs are what a template has among the text.
	programs = [][2]string{{"{{", "}}"}, {"{%", "%}"}, {"<%", "%>"}, {"<?", "?>"}}
)

// mostAttrs is of one element, as looking one up goes through them.
const mostAttrs = 100

type htmlReader struct {
	src  string
	at   int
	line int
	page page
	open []int
	tags map[string]int  // how many of a kind are open
	gone map[string]bool // signs that do not come again
	work int
}

// readHTML reads a page. What is wrong in it is taken as a browser would, more
// or less.
func readHTML(src string) (*page, int) {
	r := &htmlReader{src: src, line: 1, tags: map[string]int{}, gone: map[string]bool{}}
	r.skip(r.frontMatter())
	for r.at < len(r.src) {
		r.work++
		if !r.next() {
			r.page.cut = r.line
			break
		}
	}
	for _, i := range r.open {
		r.page.elements[i].open = true
	}
	return &r.page, r.work
}

var (
	aLineDrawn = regexp.MustCompile(`^---[ \t]*\r?$`)
	aSetting   = regexp.MustCompile(`^["'\w][^<>]*:(?:\s|$)`)
)

// frontMatter is where the settings end that a page may have before it, between
// two lines "---"; 0 when there are none. Something else than settings between
// two such lines, and what has no second one, is a part of the page.
func (r *htmlReader) frontMatter() int {
	at, settings := 0, false
	for first := true; at < len(r.src); first = false {
		line, _, more := strings.Cut(r.src[at:], "\n")
		at = min(at+len(line)+1, len(r.src))
		r.work += 1 + len(line)/16
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		text := strings.TrimSpace(line)
		switch drawn := aLineDrawn.MatchString(line); {
		case first && !drawn:
			return 0
		case first:
		case drawn:
			return at
		case settings || text == "" || text[0] == '#':
		case !aSetting.MatchString(line):
			return 0
		default:
			settings = true
		}
		if !more {
			return 0
		}
	}
	return 0
}

// find looks for a sign from here on.
func (r *htmlReader) find(sign string, from int) int {
	if r.gone[sign] || from > len(r.src) {
		return -1
	}
	i := strings.Index(r.src[from:], sign)
	if i < 0 {
		r.gone[sign] = true
		return -1
	}
	r.work += i / 16
	return from + i
}

func (r *htmlReader) skip(to int) string {
	part := r.src[r.at:to]
	r.line += strings.Count(part, "\n")
	r.at = to
	return part
}

func (r *htmlReader) space() {
	for r.at < len(r.src) && r.src[r.at] <= ' ' {
		r.skip(r.at + 1)
	}
}

// next takes one piece; false when the file ends inside it.
func (r *htmlReader) next() bool {
	rest := r.src[r.at:]
	over := func(sign string) bool {
		end := r.find(sign, r.at)
		if end >= 0 {
			r.skip(end + len(sign))
		}
		return end >= 0
	}
	switch {
	case strings.HasPrefix(rest, "<!--"):
		return over("-->")
	case r.program():
		if n := len(r.open); n > 0 {
			r.page.elements[r.open[n-1]].some = true
		}
	case strings.HasPrefix(rest, "<!"):
		return over(">")
	case strings.HasPrefix(rest, "</") && len(rest) > 2 && letter(rest[2]):
		tag := strings.ToLower(r.word(r.at + 2))
		if !over(">") {
			return false
		}
		r.close(tag)
	case rest[0] == '<' && len(rest) > 1 && letter(rest[1]):
		return r.tag()
	default:
		end := 1
		for end < len(rest) && rest[end] != '<' && (rest[end] != '{' || end+1 >= len(rest) || rest[end+1] != '{' && rest[end+1] != '%') {
			end++
		}
		line := r.line
		r.text(r.skip(r.at+end), line)
	}
	return true
}

// program goes over a piece of a template.
func (r *htmlReader) program() bool {
	for _, p := range programs {
		if strings.HasPrefix(r.src[r.at:], p[0]) {
			if end := r.find(p[1], r.at+2); end >= 0 {
				r.skip(end + 2)
				return true
			}
		}
	}
	return false
}

func letter(c byte) bool { return 'a' <= c|0x20 && c|0x20 <= 'z' }

// word is the name of a tag.
func (r *htmlReader) word(from int) string {
	end := from
	for end < len(r.src) && r.src[end] > ' ' && r.src[end] != '>' && r.src[end] != '/' {
		end++
	}
	return r.src[from:end]
}

func (r *htmlReader) text(s string, line int) {
	n := len(r.open)
	trimmed := strings.TrimLeft(s, " \t\r\n")
	if trimmed == "" {
		return
	}
	line += strings.Count(s[:len(s)-len(trimmed)], "\n")
	to := &r.page.texts
	if n > 0 {
		to = &r.page.elements[r.open[n-1]].texts
	}
	*to = append(*to, text{html.UnescapeString(strings.TrimSpace(trimmed)), line})
}

func (r *htmlReader) close(tag string) {
	if r.tags[tag] == 0 {
		return
	}
	for n := len(r.open) - 1; n >= 0; n-- {
		r.work++
		last := r.page.elements[r.open[n]].tag
		r.open = r.open[:n]
		r.tags[last]--
		if last == tag {
			return
		}
	}
}

func (r *htmlReader) tag() bool {
	name := r.word(r.at + 1)
	e := element{line: r.line, tag: strings.ToLower(name), parent: -1}
	if n := len(r.open); n > 0 && endsLast[e.tag] && r.page.elements[r.open[n-1]].tag == e.tag {
		r.close(e.tag)
	}
	r.at += 1 + len(name)
	closed := false
	for {
		r.work++
		r.space()
		if r.at >= len(r.src) {
			return false
		}
		if c := r.src[r.at]; c == '>' {
			r.at++
			break
		} else if c == '/' {
			r.at++
			closed = r.at < len(r.src) && r.src[r.at] == '>'
			continue
		}
		if r.program() {
			e.unknown = true
			continue
		}
		a, ok := r.attr()
		if !ok {
			return false
		}
		if len(e.attrs) < mostAttrs {
			e.attrs = append(e.attrs, a)
		} else {
			e.unknown = true
		}
	}
	if n := len(r.open); n > 0 {
		e.parent = r.open[n-1]
	}
	r.page.elements = append(r.page.elements, e)
	i := len(r.page.elements) - 1
	switch {
	case noContent[e.tag] || closed:
	case onlyText[e.tag]:
		return r.raw(i)
	default:
		r.open = append(r.open, i)
		r.tags[e.tag]++
	}
	return true
}

// attr reads one attribute of a tag.
func (r *htmlReader) attr() (attr, bool) {
	begin := r.at
	for r.at++; r.at < len(r.src) && r.src[r.at] > ' ' && r.src[r.at] != '=' && r.src[r.at] != '>' && r.src[r.at] != '/'; {
		r.at++
	}
	a := attr{name: strings.ToLower(r.src[begin:r.at])}
	r.space()
	if r.at < len(r.src) && r.src[r.at] == '=' {
		r.at++
		r.space()
		if r.at >= len(r.src) {
			return a, false
		}
		if quote := r.src[r.at]; quote == '"' || quote == '\'' {
			end := r.find(string(rune(quote)), r.at+1)
			if end < 0 {
				return a, false
			}
			a.value = r.skip(end + 1)
			a.value = a.value[1 : len(a.value)-1]
		} else {
			end := r.at
			for end < len(r.src) && r.src[end] > ' ' && r.src[end] != '>' {
				end++
			}
			a.value = r.skip(end)
		}
	}
	a.value = html.UnescapeString(a.value)
	for _, p := range programs[:3] {
		a.some = a.some || strings.Contains(a.value, p[0])
	}
	// Vue and Angular mark a value that is worked out before its name.
	for _, sign := range []string{"v-bind:", ":", "[attr.", "["} {
		if name, ok := strings.CutPrefix(a.name, sign); ok {
			a.name, a.some = strings.TrimSuffix(name, "]"), true
			break
		}
	}
	return a, true
}

// raw takes what has no tags in it up to its end.
func (r *htmlReader) raw(i int) bool {
	tag := r.page.elements[i].tag
	line, from := r.line, r.at
	for {
		r.work++
		end := r.find("</", r.at)
		if end < 0 {
			r.page.elements[i].open = true
			return false
		}
		r.skip(end + 2)
		if !strings.EqualFold(r.word(r.at), tag) {
			continue
		}
		switch body := r.src[from:end]; {
		case tag == "style":
			r.page.styles = append(r.page.styles, text{body, line})
		case tag != "script" && strings.TrimSpace(body) != "":
			r.page.elements[i].texts = []text{{html.UnescapeString(strings.TrimSpace(body)), line}}
		}
		end = r.find(">", r.at)
		if end >= 0 {
			r.skip(end + 1)
		}
		return end >= 0
	}
}
