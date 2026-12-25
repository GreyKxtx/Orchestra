package backlog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Candidate is what looks like open work in one of the project's documents. It
// is only shown: a person chooses what becomes a task, and the document is
// never written to. Its text is somebody's, cleaned for showing.
type Candidate struct {
	Key         string // of the document's path and the item's text, 16 signs: the same wherever the item moves in it
	Title, Text string
	Source      string   // docs/follow-ups/README.md
	Line        int      // from one
	Mark        string   // the item's number in the document, 4.3, if it has one
	Paths       []string // of the paths it names in backquotes, those the project has
	Taken       bool     // it has become a task before
}

// Task is the candidate as Store.Add takes it. The key in From is how the store
// knows next time that it is taken.
func (c Candidate) Task() Task {
	return Task{Title: c.Title, Text: c.Text, State: StateInbox, Paths: c.Paths, From: c.Source + "#" + c.Key}
}

// Found is what a search gave.
type Found struct {
	Candidates []Candidate // by document, then by line
	Files      int         // documents read
	// Truncated: there may be more. A limit was met, or a document or a folder
	// is too large or could not be read.
	Truncated bool
}

// The limits of a search.
const (
	MaxImportFiles = 300
	MaxImportFile  = 256 << 10 // bytes; a longer document is passed over
	MaxCandidates  = 300       // besides those already taken
)

var (
	maxCandidates = MaxCandidates // a variable for the tests, as the next one
	maxEntries    = 20000         // names looked at under docs
)

// FindCandidates looks for open work in the *.md files of root and of its docs
// folder: "- [ ]" items, and paragraphs that begin with a number in bold,
// "**4.3 Title.** text". Ticked and struck out ones and code are not.
//
// skip is asked about every folder and document, by its path from root with
// '/', and those it names are not opened. The folder of the project's own tasks
// is among them: only its caller knows where it is. A task's file is left out by
// what is in it as well. taken is Store.Imported.
//
// Links are not followed. A document that is no text (binary, or in another
// encoding than UTF-8) is passed over in silence, one that cannot be read or is
// too large with Truncated; neither ends the search.
func FindCandidates(ctx context.Context, root string, skip func(rel string) bool, taken map[string]bool) (Found, error) {
	if root == "" {
		return Found{}, errors.New("the search for tasks was not given a project")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return Found{}, err
	}
	if skip == nil {
		skip = func(string) bool { return false }
	}
	s := search{ctx: ctx, root: root, skip: skip, taken: taken, left: maxEntries, exists: map[string]bool{}}
	top, err := os.ReadDir(root)
	if err != nil {
		return Found{}, err
	}
	for _, e := range top {
		if isDocument(e) && !s.document(e.Name()) {
			return s.found, ctx.Err()
		}
	}
	for _, e := range top {
		if e.IsDir() && strings.EqualFold(e.Name(), "docs") && !s.folder(e.Name()) {
			break
		}
	}
	return s.found, ctx.Err()
}

// isDocument: a link is neither a regular file nor, for IsDir, a folder.
func isDocument(e fs.DirEntry) bool {
	return e.Type().IsRegular() && strings.EqualFold(path.Ext(e.Name()), ".md")
}

type search struct {
	ctx    context.Context
	root   string
	skip   func(string) bool
	taken  map[string]bool
	left   int             // names that may still be looked at
	fresh  int             // candidates that are not taken
	exists map[string]bool // paths asked about, by the text that names them
	found  Found
}

// folder and document say whether to go on.
func (s *search) folder(rel string) bool {
	if fsutil.IsGitPath(rel) || s.skip(rel) {
		return s.ctx.Err() == nil
	}
	entries, whole := s.names(rel)
	if !whole {
		s.found.Truncated = true
	}
	for _, e := range entries {
		if s.ctx.Err() != nil {
			return false
		}
		if s.left <= 0 {
			s.found.Truncated = true
			return false
		}
		s.left--
		sub := rel + "/" + e.Name()
		if isDocument(e) && !s.document(sub) || e.IsDir() && !s.folder(sub) {
			return false
		}
	}
	return true
}

// names reads no more of a folder than may still be looked at.
func (s *search) names(rel string) (entries []fs.DirEntry, whole bool) {
	abs, _, err := fsutil.ResolveInWorkspace(s.root, filepath.Join(s.root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, false
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	entries, err = f.ReadDir(s.left + 1)
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, (err == nil || errors.Is(err, io.EOF)) && len(entries) <= s.left
}

func (s *search) document(rel string) bool {
	if s.ctx.Err() != nil {
		return false
	}
	if s.skip(rel) {
		return true
	}
	if s.found.Files >= MaxImportFiles {
		s.found.Truncated = true
		return false
	}
	data, err := readInside(s.root, filepath.Join(s.root, filepath.FromSlash(rel)), MaxImportFile)
	if err != nil || len(data) > MaxImportFile {
		s.found.Truncated = true
		return true
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return true
	}
	if name := path.Base(rel); IsTaskFileName(name) {
		if _, err := Parse(name, data); !errors.Is(err, ErrForeign) {
			return true // a task of ours
		}
	}
	s.found.Files++
	seen := map[string]bool{}
	for _, c := range candidatesIn(rel, data) {
		if s.ctx.Err() != nil {
			return false
		}
		if seen[c.Key] {
			continue // the same words twice in one document are one piece of work
		}
		seen[c.Key] = true
		if c.Taken = s.taken[c.Key]; !c.Taken {
			if s.fresh >= maxCandidates {
				s.found.Truncated = true
				return false
			}
			s.fresh++
		}
		c.Paths = s.inProject(c.Title + "\n" + c.Text)
		s.found.Candidates = append(s.found.Candidates, c)
	}
	return true
}

var (
	codeRe = regexp.MustCompile("`([^`\n]+)`")
	// the line after a path: watch.go:65, watch.go:65-70
	placeRe = regexp.MustCompile(`:\d+(?:[-:]\d+)?$`)
)

const maxPathTries = 60 // texts in backquotes looked up for one candidate

func (s *search) inProject(text string) []string {
	var out []string
	for _, m := range codeRe.FindAllStringSubmatch(text, maxPathTries) {
		p := strings.ReplaceAll(placeRe.ReplaceAllString(strings.TrimSpace(m[1]), ""), `\`, "/")
		p = strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/")
		if len(out) == MaxPaths {
			break
		}
		if p == "" || p == "." || len(p) > MaxPathLen || p != oneLine(p) || slices.Contains(out, p) || !s.has(p) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (s *search) has(p string) bool {
	known, asked := s.exists[p]
	if !asked {
		// IsLocal before the disk: "//server/share" would ask another computer.
		if !strings.Contains(p, ":") && filepath.IsLocal(filepath.FromSlash(p)) && !fsutil.IsGitPath(p) {
			if abs, _, err := fsutil.ResolveInWorkspace(s.root, filepath.Join(s.root, filepath.FromSlash(p))); err == nil {
				_, err = os.Stat(abs)
				known = err == nil
			}
		}
		s.exists[p] = known
	}
	return known
}

var (
	openBoxRe = regexp.MustCompile(`^([ \t]*)(?:[-*+]|\d{1,9}[.)])[ \t]+\[ \][ \t]+(\S.*)$`)
	// A number in bold, struck out or not; the group is a list's mark before it.
	numberedRe = regexp.MustCompile(`^ {0,3}([-*+][ \t]+)?(?:~~)?\*\*(?:~~)?(?:\d{1,3}(?:\.\d{1,3})+[.)]?|\d{1,3}[.)])[ \t]+\S`)
	numberRe   = regexp.MustCompile(`^(?:(\d{1,3}(?:\.\d{1,3})+)[.)]?|(\d{1,3})[.)])\s+`)
)

// candidatesIn finds the open items of one document. Line by line and once:
// what belongs to an item is not looked through for others, so that a part of a
// piece of work does not stand beside it as another one.
func candidatesIn(source string, data []byte) []Candidate {
	d := &document{lines: splitLines(strings.TrimPrefix(string(data), utf8BOM))}
	d.fenced, _ = fencedLines(d.lines)
	var out []Candidate
	inList := false
	for i := 0; i < len(d.lines); {
		text := d.lines[i].text
		at := i
		i++
		width := indentOf(text)
		if d.fenced[at] || d.lines[at].blank() {
			inList = inList && (width > 0 || !d.fenced[at])
			continue
		}
		inList = listRe.MatchString(text) && (inList || width < 4) || inList && width > 0
		var end int
		var first string
		if m := numberedRe.FindStringSubmatchIndex(text); m != nil {
			if m[2] >= 0 {
				end = d.hanging(at)
				first = strings.TrimLeft(text[m[3]:], " \t")
			} else {
				end = d.toNextNumber(at)
				first = strings.TrimLeft(text, " ")
			}
		} else if m := openBoxRe.FindStringSubmatch(text); m != nil && (width < 4 || inList) {
			end = d.hanging(at)
			first = m[2]
		} else {
			continue
		}
		// Below an item that is closed there may be open ones, as below a ticked
		// one: only what is taken into a candidate is not looked through.
		if c, ok := d.candidate(source, first, at, end); ok {
			out = append(out, c)
			i = end
		}
	}
	return out
}

func indentOf(text string) int {
	n := 0
	for _, r := range text {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

// hanging is the end of a list's item: the lines set in deeper than it, and
// those its text goes on in.
func (d *document) hanging(at int) int {
	width := indentOf(d.lines[at].text)
	end := at + 1
	for i := at + 1; i < len(d.lines); i++ {
		if d.lines[i].blank() {
			if d.fenced[i] && end == i {
				end = i + 1 // an empty line of the item's code
			}
			continue
		}
		inside := indentOf(d.lines[i].text) > width || d.goesOn(i) && !numberedRe.MatchString(d.lines[i].text)
		// Code keeps its own setting; it is where its fence is.
		if d.fenced[i] && d.fenced[i-1] {
			inside = end == i
		}
		if !inside {
			break
		}
		end = i + 1
	}
	return end
}

// toNextNumber is the end of an item that is a paragraph with a number: the next
// such one, or a heading.
func (d *document) toNextNumber(at int) int {
	end := at + 1
	for end < len(d.lines) && (d.fenced[end] || !headingRe.MatchString(d.lines[end].text) && !numberedRe.MatchString(d.lines[end].text)) {
		end++
	}
	return end
}

// candidate makes one of the lines [at, end), of which first is the text of the
// first without the signs of a list.
func (d *document) candidate(source, first string, at, end int) (Candidate, bool) {
	for end > at+1 && !d.fenced[end-1] && (d.lines[end-1].blank() || isMarkdownRule(d.lines[end-1].text)) {
		end--
	}
	lines := []string{strings.TrimRight(first, " \t")}
	in := -1 // how far the first line below is set in
	for _, l := range d.lines[at+1 : end] {
		text := strings.TrimRight(l.text, " \t")
		if in < 0 && text != "" {
			in = len(text) - len(strings.TrimLeft(text, " \t"))
		}
		cut := 0
		for cut < in && cut < len(text) && (text[cut] == ' ' || text[cut] == '\t') {
			cut++
		}
		lines = append(lines, text[cut:])
	}
	sum := sha256.Sum256([]byte(source + "\n" + strings.Join(lines, "\n")))
	c := Candidate{Source: source, Line: at + 1, Key: hex.EncodeToString(sum[:])[:16]}

	// The first paragraph, of which the title is taken.
	n := 1
	for n < len(lines) && lines[n] != "" && !d.fenced[at+n] && !listRe.MatchString(lines[n]) && !headingRe.MatchString(lines[n]) {
		n++
	}
	para, rest := strings.Join(lines[:n], "\n"), lines[n:]
	if strings.HasPrefix(strings.TrimLeft(para, "*_ "), "~~") {
		return c, false
	}
	title, after, bold := "", "", false
	if inner, ok := strings.CutPrefix(para, "**"); ok {
		title, after, bold = strings.Cut(inner, "**")
	}
	if bold {
		if m := numberRe.FindStringSubmatchIndex(title); m != nil {
			c.Mark = numberRe.ReplaceAllString(title[:m[1]], "$1$2")
			title = title[m[1]:]
		}
		if strings.HasPrefix(strings.TrimSpace(title), "~~") {
			return c, false
		}
		title = strings.TrimSpace(title)
		if !strings.HasSuffix(title, "..") {
			title = strings.TrimRight(title, ".,:;") // the sentence went on after the bold
		}
	} else {
		if numberedRe.MatchString(para) {
			return c, false // bold that is never closed: no title
		}
		title = para
	}
	c.Title = oneLine(title)
	if short := shorten(c.Title, MaxTitle); short != c.Title {
		after = c.Title + "\n\n" + strings.TrimSpace(after)
		c.Title = short
	}
	if c.Title == "" {
		return c, false
	}
	c.Text = asDescription(strings.TrimLeft(after, " \t\n") + "\n" + strings.Join(rest, "\n"))
	return c, true
}

// shorten cuts at a word where there is one not far back.
func shorten(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	if limit < 1 {
		return "…"
	}
	cut := string([]rune(s)[:limit-1])
	if i := strings.LastIndexByte(cut, ' '); i > len(cut)/2 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut) + "…"
}

// asDescription makes of a document's text one that a task's file takes
// (checkText): what the file has for its own is written in another way, and what
// is too long is cut.
func asDescription(s string) string {
	lines := strings.Split(cleanText(Task{Text: s}.ShownText()), "\n")
	size := 0
	for i, l := range lines {
		_, _, _, ours := ourHeading(l)
		switch {
		case strings.TrimSpace(l) == "---":
			lines[i] = "- - -"
		case ours:
			lines[i] = "    " + l
		case conflictRe.MatchString(l):
			lines[i] = " " + l
		}
		size += utf8.RuneCountInString(lines[i]) + 1
	}
	if size > MaxText {
		size = 0
		for i, l := range lines {
			if n := utf8.RuneCountInString(l) + 1; size+n <= MaxText-100 {
				size += n
				continue
			}
			lines = append(lines[:i:i], shorten(l, MaxText-100-size))
			break
		}
	}
	// A fence that is open, in the document or by the cut, is closed.
	split := make([]line, len(lines))
	for i, l := range lines {
		split[i].text = l
	}
	if _, open := fencedLines(split); open != "" {
		lines = append(lines, open)
	}
	text := cleanText(strings.Join(lines, "\n"))
	if checkText(text) != nil {
		return "" // the title and the place remain, and the document has the rest
	}
	return text
}
