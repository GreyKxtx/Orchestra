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

	goFile  *goFile
	parser  *sitter.Parser
	tree    *sitter.Tree
	treeErr error
	parsing time.Duration // spent on it so far, by whichever check asked first
	// What the check looking at it now was given: nothing, for a file that
	// cannot be parsed, or a tree with errors in it. The second is no proof of
	// a broken file: a grammar may be older than the language.
	broken, faulty bool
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
// looked at.
func (f *File) Go() (*token.FileSet, *ast.File, error) {
	if f.Language != "go" {
		return nil, nil, fmt.Errorf("%s is not a Go file", f.Path)
	}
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
// type ERROR. The nodes die with the file: using one later is a crash no
// recover catches.
func (f *File) Tree() (*sitter.Node, error) {
	if f.tree == nil && f.treeErr == nil {
		lang := ckg.SitterLanguageFor(strings.ToLower(path.Ext(f.Path)))
		if lang == nil {
			return nil, fmt.Errorf("there is no grammar for %s", f.Path)
		}
		defer f.timed(time.Now())
		f.parser = sitter.NewParser()
		f.parser.SetLanguage(lang)
		if f.tree, f.treeErr = f.parser.ParseCtx(context.Background(), nil, f.Src); f.treeErr != nil || f.tree == nil {
			f.tree, f.treeErr = nil, errNotParsed
		}
	}
	if f.treeErr != nil {
		f.broken = true
		return nil, f.treeErr
	}
	root := f.tree.RootNode()
	f.faulty = f.faulty || root.HasError()
	return root, nil
}

func (f *File) timed(start time.Time) { f.parsing += time.Since(start) }

// close frees what the garbage collector does not see the size of.
func (f *File) close() {
	if f.tree != nil {
		f.tree.Close()
	}
	if f.parser != nil {
		f.parser.Close()
	}
	f.parser, f.tree, f.treeErr = nil, nil, errors.New("the file is closed")
}

// isBinary reports what no editor shows as text.
func isBinary(src []byte) bool {
	return bytes.IndexByte(src[:min(len(src), 8000)], 0) >= 0
}

// IsTestFile reports a file that is there for the tests alone.
func IsTestFile(file string) bool {
	base := strings.ToLower(path.Base(file))
	stem := strings.TrimSuffix(base, path.Ext(base))
	if strings.HasSuffix(base, "_test.go") || strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") ||
		strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(stem, "_test") || base == "conftest.py") {
		return true
	}
	for _, dir := range strings.Split(strings.ToLower(path.Dir(file)), "/") {
		switch dir {
		case "test", "tests", "__tests__", "__mocks__", "testdata", "e2e":
			return true
		}
	}
	return false
}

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
