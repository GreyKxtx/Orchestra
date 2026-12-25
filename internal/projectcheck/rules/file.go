package rules

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"
	"time"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/ckg"
)

// MaxFileBytes is the size above which no check sees a file.
const MaxFileBytes = 1 << 20

// File is one file while the checks look at it. It is parsed when the first
// of them asks and once for all; nothing of it may be kept after.
type File struct {
	Path, Language  string
	Src             []byte
	Lines           int
	Test, Generated bool

	goFile *goFile
	// The time the check looking at it now has: see Checkpoint. None of it for
	// a file made by hand.
	ctx   context.Context
	until time.Time
	// parseMost is the longest the file may take to parse, 0 for no limit.
	parseMost time.Duration

	tree    *sitter.Tree
	treeErr error
	parsing time.Duration // spent on it so far, by whichever check asked first
	// What the check looking at it now was given: nothing, for a file that
	// cannot be parsed, or a tree with errors in it. The second is no proof of
	// a broken file: a grammar may be older than the language.
	broken, faulty bool

	jobs []*job // of the run
	by   *job   // the one looking at it now
}

// Runs reports whether the check of another line looks at this file in this
// very run: it is on, reads one file where there is no more than one, sees
// this language and has not failed. Only then may a check leave to it what
// both of them find, and LeavesTo says that it did. Ask only with something
// found: whoever asks of a check that failed is noted, for what it finds now
// the other had before. Nobody else looks at a file made by hand.
func (f *File) Runs(sub string) bool {
	for _, j := range f.jobs {
		if j.sub != sub || !j.reads(f.Language, f.Generated) {
			continue
		}
		if j.failed == "" {
			return true
		}
		f.LeavesTo(sub)
	}
	return false
}

// LeavesTo notes that the check looking at the file now passes over something
// because the check of that line finds it. Should that one not get through,
// the run says so of this one.
func (f *File) LeavesTo(sub string) {
	if f.by == nil {
		return
	}
	if f.by.leans == nil {
		f.by.leans = map[string][]string{}
	}
	if files := f.by.leans[sub]; len(files) == 0 || files[len(files)-1] != f.Path {
		f.by.leans[sub] = append(files, f.Path)
	}
}

type goFile struct {
	set  *token.FileSet
	file *ast.File
	err  error
}

func newFile(info FileInfo, src []byte) *File {
	return &File{
		Path: info.Path, Language: info.Language, Src: src, Lines: ckg.CountLines(src),
		Test: info.Test || IsTestFile(info.Path), Generated: info.Generated || IsGenerated(info.Path, src),
	}
}

var errNotParsed = errors.New("the file cannot be parsed")

// Go is the syntax tree of a Go file, with its comments and without resolved
// names. A file with a syntax error has none: half of one would pass for a
// file with nothing to find. Return no hits then; the run says it was not
// looked at. Go through it with Inspect.
func (f *File) Go() (*token.FileSet, *ast.File, error) {
	if f.Language != "go" {
		return nil, nil, fmt.Errorf("%s is not a Go file", f.Path)
	}
	f.Checkpoint()
	if f.goFile == nil {
		defer f.timed(time.Now())
		g := &goFile{set: token.NewFileSet()}
		g.file, g.err = parser.ParseFile(g.set, f.Path, f.Src, parser.ParseComments|parser.SkipObjectResolution)
		if g.err != nil {
			g.file, g.err = nil, errNotParsed // the parser's own words quote the source
		}
		f.goFile = g
	}
	f.broken = f.broken || f.goFile.err != nil
	return f.goFile.set, f.goFile.file, f.goFile.err
}

// Tree is the root of the file's tree-sitter tree, for the languages the
// graph has a grammar of. Where the source is broken the tree has nodes of
// type ERROR; what is found or not found in such a file is not taken for a
// change. Go through it with Walk. The nodes die with the file: using one
// later is a crash no recover catches.
func (f *File) Tree() (*sitter.Node, error) {
	f.Checkpoint()
	if f.tree == nil && f.treeErr == nil {
		lang := ckg.SitterLanguageFor(strings.ToLower(path.Ext(f.Path)))
		if lang == nil {
			return nil, fmt.Errorf("there is no grammar for %s", f.Path)
		}
		f.parseTree(lang)
		f.Checkpoint()
	}
	if f.treeErr != nil {
		f.broken = true
		return nil, f.treeErr
	}
	root := f.tree.RootNode()
	f.faulty = f.faulty || root.HasError()
	return root, nil
}

func (f *File) parseTree(lang *sitter.Language) {
	defer f.timed(time.Now())
	ctx := f.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if f.parseMost > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, f.parseMost)
		defer cancel()
	}
	if f.tree, f.treeErr = parse(ctx, lang, f.Src); f.treeErr != nil || f.tree == nil {
		f.tree, f.treeErr = nil, errNotParsed
	}
}

// timed counts the time of parsing apart: it is every check's, and not taken
// from the one that asked first.
func (f *File) timed(start time.Time) {
	d := time.Since(start)
	f.parsing += d
	if !f.until.IsZero() {
		f.until = f.until.Add(d)
	}
}

// close frees what the garbage collector does not see the size of.
func (f *File) close() {
	if f.tree != nil {
		f.tree.Close()
	}
	f.tree, f.treeErr = nil, errors.New("the file is closed")
}

// isBinary reports what no editor shows as text.
func isBinary(src []byte) bool {
	return bytes.IndexByte(src[:min(len(src), 8000)], 0) >= 0
}

// isWideText reports text in UTF-16, by its mark: every other byte of it is 0,
// but it is no picture.
func isWideText(src []byte) bool {
	return bytes.HasPrefix(src, []byte("\xff\xfe")) || bytes.HasPrefix(src, []byte("\xfe\xff"))
}

// IsTestFile reports a file that is there for the tests alone.
func IsTestFile(file string) bool {
	base := strings.ToLower(path.Base(file))
	stem := strings.TrimSuffix(base, path.Ext(base))
	if strings.HasSuffix(base, "_test.go") || strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") ||
		strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(stem, "_test") || base == "conftest.py") {
		return true
	}
	return isFixture(file) || isIn(file, "test", "tests", "__tests__", "__mocks__", "e2e")
}

func isFixture(file string) bool { return isIn(file, fixtures...) }

// isIn reports a file below a folder of one of these names, in any case.
func isIn(file string, folders ...string) bool {
	return slices.ContainsFunc(strings.Split(strings.ToLower(path.Dir(file)), "/"), func(dir string) bool { return slices.Contains(folders, dir) })
}

// fixtures are the folders of what tests feed on. A file there may be broken
// on purpose.
var fixtures = []string{"testdata", "fixtures", "__fixtures__"}

// IsGenerated reports a file no one writes by hand: by its name, or by what
// its first lines say.
func IsGenerated(file string, data []byte) bool {
	base := strings.ToLower(path.Base(file))
	for _, mark := range []string{".min.", ".bundle.", ".generated.", ".gen.", ".pb."} {
		if strings.Contains(base, mark) {
			return true
		}
	}
	head := data[:min(len(data), 2048)]
	return bytes.Contains(head, []byte("DO NOT EDIT")) || bytes.Contains(head, []byte("@generated"))
}
