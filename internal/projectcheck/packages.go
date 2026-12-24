package projectcheck

import (
	"bytes"
	"context"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// source is a file of the graph and what reading it told.
type source struct {
	ckg.ProjectFile
	lines           int
	test, generated bool
	// Of a Go file, by its package clause:
	command bool // package main
	doc     bool // it has a comment that describes the package
	ignored bool // no build takes it in
}

// maxSourceRead bounds what is read of a file. The graph takes in none larger,
// but a file may have grown since it did.
const maxSourceRead = 1 << 20

// readSources reads every file of the graph once. One that cannot be read, or
// that now leads out of the project, is counted and says nothing more.
func readSources(ctx context.Context, root string, files []ckg.ProjectFile) ([]source, error) {
	out := make([]source, 0, len(files))
	dirs := dirResolver{root: root, real: map[string]string{}}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s := source{ProjectFile: f, test: isTestFile(f.Path)}
		data := dirs.read(f.Path)
		s.lines = countLines(data)
		s.generated = isGenerated(f.Path, data)
		if f.Language == "go" {
			s.readClause(data)
		}
		out = append(out, s)
	}
	return out, nil
}

// dirResolver resolves each folder once: resolving every file of a large
// project by itself costs more than reading it.
type dirResolver struct {
	root string
	real map[string]string // "" for a folder that leads out of the project
}

// read reads a regular file of a folder of the project; a link is not
// followed, as the graph does not follow one.
func (r dirResolver) read(file string) []byte {
	dir := path.Dir(file)
	real, asked := r.real[dir]
	if !asked {
		real, _, _ = fsutil.ResolveInWorkspace(r.root, filepath.Join(r.root, filepath.FromSlash(dir)))
		r.real[dir] = real
	}
	if real == "" {
		return nil
	}
	name := filepath.Join(real, path.Base(file))
	if st, err := os.Lstat(name); err != nil || !st.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, _ := io.ReadAll(io.LimitReader(f, maxSourceRead))
	return data
}

func countLines(data []byte) int {
	n := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// readClause reads what stands before a Go file's first declaration.
func (s *source) readClause(data []byte) {
	f, err := parser.ParseFile(token.NewFileSet(), "", data, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return
	}
	s.command = f.Name.Name == "main"
	// Text leaves the directives out: "//go:generate" describes nothing.
	s.doc = f.Doc != nil && strings.TrimSpace(f.Doc.Text()) != ""
	for _, group := range f.Comments {
		for _, c := range group.List {
			if c.Pos() < f.Package && constraint.IsGoBuild(c.Text) {
				expr, err := constraint.Parse(c.Text)
				if err == nil {
					tag, ok := expr.(*constraint.TagExpr)
					s.ignored = ok && tag.Tag == "ignore"
				}
			}
		}
	}
}

// goPackage is a directory with Go code that is not there for the tests alone.
type goPackage struct {
	dir, module        string
	command, doc, test bool
}

// goPackages are the project's packages by directory. What the go tool passes
// over, and what no one writes by hand, makes none.
func goPackages(sources []source) []goPackage {
	byDir, tested := map[string]*goPackage{}, map[string]bool{}
	for _, s := range sources {
		if s.Language != "go" || unseenByGo(s.Path) {
			continue
		}
		dir := path.Dir(s.Path)
		if strings.HasSuffix(s.Path, "_test.go") {
			tested[dir] = true
		}
		if s.test || s.generated || s.ignored {
			continue
		}
		p := byDir[dir]
		if p == nil {
			p = &goPackage{dir: dir, module: s.Module}
			byDir[dir] = p
		}
		p.command = p.command || s.command
		p.doc = p.doc || s.doc
	}
	out := make([]goPackage, 0, len(byDir))
	for dir, p := range byDir {
		p.test = tested[dir]
		out = append(out, *p)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].dir < out[b].dir })
	return out
}

// unseenByGo reports a path the go tool's "./..." does not match.
func unseenByGo(file string) bool {
	for _, part := range strings.Split(file, "/") {
		if part == "testdata" || strings.HasPrefix(part, "_") || strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}
