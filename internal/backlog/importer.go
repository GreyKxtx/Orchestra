package backlog

import (
	"bytes"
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
	"unicode"
	"unicode/utf8"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Candidate is what looks like open work in one of the project's documents. It
// is only shown: a person chooses what becomes a task, and the document is
// never written to. Its text is somebody's, cleaned for showing.
type Candidate struct {
	Key         string // of the document's path and the item's text, 16 signs: the same wherever the item moves in it
	Title, Text string
	Source      string   // docs/follow-ups/README.md, without what a line cannot show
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
	Files      int         // documents opened
	// Truncated: there may be more. A limit was met, or a document or a folder
	// is too large or could not be read as a text.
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
	maxEntries    = 20000         // names looked at in root, and as many under docs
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
// Links are not followed. A document that cannot be read, is too large or is not
// text in UTF-8 is passed over with Truncated, and does not end the search.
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
	top, whole, err := readNames(root, maxEntries)
	if err != nil {
		return Found{}, err
	}
	if !whole {
		s.found.Truncated = true
		// It may be among the names that were not read.
		if st, err := os.Lstat(filepath.Join(root, "docs")); err == nil && !slices.ContainsFunc(top, func(e fs.DirEntry) bool { return strings.EqualFold(e.Name(), "docs") }) {
			top = append(top, fs.FileInfoToDirEntry(st))
		}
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
	entries, whole, err = readNames(abs, s.left)
	return entries, whole && err == nil
}

// readNames gives up to limit names of a folder, in order.
func readNames(dir string, limit int) (entries []fs.DirEntry, whole bool, err error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	entries, err = f.ReadDir(limit + 1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	whole = len(entries) <= limit
	if !whole {
		entries = entries[:limit]
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, whole, err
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
	s.found.Files++
	data, err := readInside(s.root, filepath.Join(s.root, filepath.FromSlash(rel)), MaxImportFile)
	if err != nil || len(data) > MaxImportFile || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		s.found.Truncated = true
		return true
	}
	if name := path.Base(rel); IsTaskFileName(name) {
		if _, err := Parse(name, data); !errors.Is(err, ErrForeign) {
			return true // a task of ours
		}
	}
	seen := map[string]bool{}
	for _, c := range candidatesIn(s.ctx, rel, data) {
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

	strikeRe    = regexp.MustCompile(`(?s)~~.+?~~`)
	tickedRe    = regexp.MustCompile(`^([ \t]*(?:[-*+]|\d{1,9}[.)])[ \t]+)\[[xX]\]([ \t]|$)`)
	underlineRe = regexp.MustCompile(`^ {0,3}(?:=+|-+)[ \t]*$`)
)

// draft is a document in which work is looked for.
type draft struct {
	*document
	comment []bool // lines of an HTML comment
	chapter []bool // the first line of a heading that is underlined
}

func newDraft(data []byte) *draft {
	d := &draft{document: &document{lines: splitLines(strings.TrimPrefix(string(data), utf8BOM))}}
	d.fenced = make([]bool, len(d.lines))
	d.comment = make([]bool, len(d.lines))
	d.chapter = make([]bool, len(d.lines))
	// A fence in a comment opens nothing, nor does the sign of a comment in code. A
	// comment that is never closed hides nothing.
	closed := -1 // the last line that can end one
	for i, l := range d.lines {
		if strings.Contains(l.text, "-->") {
			closed = i
		}
	}
	comment, fence := false, ""
	for i, l := range d.lines {
		rest := l.text
		if !comment {
			if d.fenced[i], fence = fenced(l.text, fence); d.fenced[i] {
				continue
			}
			var begins bool
			if rest, begins = strings.CutPrefix(strings.TrimSpace(l.text), "<!--"); !begins || i >= closed && !strings.Contains(rest, "-->") {
				continue
			}
		}
		d.comment[i] = true
		comment = !strings.Contains(rest, "-->")
	}
	begin := -1  // the first line of the paragraph here
	free := true // not in a list's item or a quote, which go on till an empty line
	for i, l := range d.lines {
		switch {
		case l.blank() || d.fenced[i] || d.comment[i] || headingRe.MatchString(l.text):
			begin, free = -1, true
		case begin >= 0 && underlineRe.MatchString(l.text):
			d.chapter[begin] = true
			begin = -1
		case isMarkdownRule(l.text):
			begin, free = -1, true
		case listRe.MatchString(l.text) || strings.HasPrefix(strings.TrimSpace(l.text), ">"):
			begin, free = -1, false
		case begin < 0 && free && indentOf(l.text) == 0:
			begin = i
		}
	}
	return d
}

// candidatesIn finds the open items of one document. Line by line and once:
// what belongs to an item is not looked through for others, so that a part of a
// piece of work does not stand beside it as another one. When ctx ends, what was
// found so far is given.
func candidatesIn(ctx context.Context, source string, data []byte) []Candidate {
	shown := oneLine(source)
	if strings.HasPrefix(shown, "check:") {
		return nil // its tasks would be taken for those of a check (importKey)
	}
	d := newDraft(data)
	var out []Candidate
	inList := false
	for i := 0; i < len(d.lines) && ctx.Err() == nil; {
		text := d.lines[i].text
		at := i
		i++
		width := indentOf(text)
		if d.fenced[at] || d.lines[at].blank() {
			inList = inList && (width > 0 || !d.fenced[at])
			continue
		}
		if d.comment[at] {
			continue
		}
		inList = listRe.MatchString(text) && (inList || width < 4) || inList && width > 0
		end := d.hanging
		var first string
		if m := numberedRe.FindStringSubmatchIndex(text); m != nil {
			if m[2] >= 0 {
				first = strings.TrimLeft(text[m[3]:], " \t")
			} else {
				end = d.toNextNumber
				first = strings.TrimLeft(text, " ")
			}
		} else if m := openBoxRe.FindStringSubmatch(text); m != nil && (width < 4 || inList) {
			first = m[2]
		} else {
			continue
		}
		// Before the end is looked for, which may be far: below an item that is
		// closed there may be open ones, and all of it is gone through again.
		c := Candidate{Source: shown, Line: at + 1}
		n := d.paragraph(at)
		var after string
		if c.Title, c.Mark, after = titleOf(d.join(first, at, at+n)); c.Title == "" {
			continue
		}
		i = end(at)
		d.fill(&c, source, first, after, at, n, i)
		out = append(out, c)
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
func (d *draft) hanging(at int) int {
	width := indentOf(d.lines[at].text)
	end := at + 1
	for i := at + 1; i < len(d.lines); i++ {
		if d.lines[i].blank() {
			if d.fenced[i] && end == i {
				end = i + 1 // an empty line of the item's code
			}
			continue
		}
		inside := indentOf(d.lines[i].text) > width || d.goesOn(i) && !d.comment[i] && !numberedRe.MatchString(d.lines[i].text)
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
func (d *draft) toNextNumber(at int) int {
	end := at + 1
	for end < len(d.lines) && (d.fenced[end] || d.comment[end] ||
		!d.chapter[end] && !headingRe.MatchString(d.lines[end].text) && !numberedRe.MatchString(d.lines[end].text)) {
		end++
	}
	return end
}

// paragraph is how many lines the first paragraph of an item has.
func (d *draft) paragraph(at int) int {
	n := 1
	for i := at + 1; i < len(d.lines) && d.goesOn(i) && !d.comment[i]; i++ {
		if text := d.lines[i].text; numberedRe.MatchString(text) || headingRe.MatchString(strings.TrimLeft(text, " \t")) {
			break
		}
		n++
	}
	return n
}

// join is the lines [at, end) with first in place of the first one.
func (d *draft) join(first string, at, end int) string {
	lines := []string{strings.TrimSpace(first)}
	for _, l := range d.lines[at+1 : end] {
		lines = append(lines, strings.TrimSpace(l.text))
	}
	return strings.Join(lines, "\n")
}

// struck: something is struck out, and no word is left beside it.
func struck(s string) bool {
	left := strikeRe.ReplaceAllString(s, "")
	return left != s && !strings.ContainsFunc(left, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// titleOf takes the title from the first paragraph of an item: the bold it
// begins with, if that is a title and not a word that is stressed, or all of it.
// after is what the title leaves. Work that is closed has no title: it is struck
// out, or its title with a number is, whatever is noted after that.
func titleOf(para string) (title, mark, after string) {
	if struck(para) {
		return "", "", ""
	}
	bold, rest := "", ""
	if inner, ok := strings.CutPrefix(para, "**"); ok {
		if bold, rest, ok = strings.Cut(inner, "**"); !ok {
			bold = ""
		}
	}
	if m := numberRe.FindStringSubmatchIndex(bold); m != nil {
		mark = numberRe.ReplaceAllString(bold[:m[1]], "$1$2")
		bold = bold[m[1]:]
		if struck(bold) {
			return "", "", ""
		}
	} else if numberedRe.MatchString(para) {
		return "", "", "" // the number is struck out, or the bold is never closed
	}
	bold = strings.TrimSpace(bold)
	ends := strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, ":")
	switch {
	case bold == "" && mark != "":
		return "", "", ""
	case bold == "":
		title = para
	case mark != "" || strings.TrimSpace(rest) == "" || !struck(bold) && (ends || strings.HasSuffix(bold, ".") || strings.HasSuffix(bold, ":")):
		title = bold
		if !strings.HasSuffix(title, "..") {
			title = strings.TrimRight(title, ".,:;") // the sentence went on after the bold
		}
		if ends && !strings.HasPrefix(rest, "..") {
			rest = rest[1:]
		}
		after = strings.TrimSpace(rest)
	default:
		title = bold + rest
	}
	title = oneLine(title)
	if short := shorten(title, MaxTitle); short != title {
		after = title + "\n\n" + after
		title = short
	}
	return title, mark, after
}

// fill gives a candidate its key and its text. The item is the lines [at, end),
// of which the first n are the paragraph the title was taken from; first is the
// first of them without the signs of a list, and after what the title has left.
func (d *draft) fill(c *Candidate, source, first, after string, at, n, end int) {
	for end > at+n && !d.fenced[end-1] && (d.lines[end-1].blank() || isMarkdownRule(d.lines[end-1].text)) {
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
	c.Text = asDescription(after + "\n" + strings.Join(lines[n:], "\n"))
	// The work is the same one when a part of it is ticked.
	for i := range lines {
		if !d.fenced[at+i] {
			lines[i] = tickedRe.ReplaceAllString(lines[i], "$1[ ]$2")
		}
	}
	sum := sha256.Sum256([]byte(source + "\n" + strings.Join(lines, "\n")))
	c.Key = hex.EncodeToString(sum[:])[:16]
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
