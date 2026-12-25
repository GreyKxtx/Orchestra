package ckg

import (
	"context"
	"path"
	"slices"
	"strings"
)

// goFiles are the project's Go files by path, with what says which of several
// files with one full name a use of it may mean.
type goFiles map[string]goFile

type goFile struct {
	pkg  string // of its package clause
	root string // the directory of its module
}

// readGoFiles reads them under the caller's read lock.
func readGoFiles(ctx context.Context, s *Store) (goFiles, error) {
	type row struct{ path, pkg, module, fqn string }
	rows, err := queryFacts(ctx, s, "go files", `
		SELECT path, COALESCE(package, ''), COALESCE(module_path, ''), COALESCE(package_fqn, '') FROM files WHERE language = 'go'`,
		func(r *row) []any { return []any{&r.path, &r.pkg, &r.module, &r.fqn} })
	if err != nil {
		return nil, err
	}
	out := make(goFiles, len(rows))
	for _, r := range rows {
		// A package is named by its module and its directory under that one's.
		under := strings.TrimPrefix(strings.TrimPrefix(r.fqn, r.module), "/")
		out[r.path] = goFile{pkg: r.pkg, root: strings.TrimSuffix(strings.TrimSuffix(parentDir(r.path), under), "/")}
	}
	return out, nil
}

// meant are, of the files that declare a full name, those a use of it in the
// file from may mean, and whether all of them are bodies of one symbol, each
// for another build. If not, the graph does not know which one is meant.
//
// Files are alternatives, of which a use means one, in Go only:
//   - In modules of one name, as two programs in a repository can be. A use in
//     one of these is of its own module's; one from outside may be of any.
//   - In one directory with one package clause: no build has two of them, so a
//     use in one of them is of that one. A use in another file may be of any.
//
// They are not where one build has them all. A package x and its external tests
// x_test have one full name for what each declares, and the graph has New() and
// x.New() in the tests as the same call: both are kept, also where the file
// has a New of its own. In the other languages files of one build share a name
// by overloads, extensions of several types and parts of a class, and all are
// kept: the links to them are by name, and claim no more.
func (g goFiles) meant(from string, files []string) (of []string, sure bool) {
	user, isGo := g[from]
	if !isGo || len(files) < 2 {
		return files, true
	}
	files = keepIfAny(files, func(f string) bool {
		d, known := g[f] // not known: a file the graph has not read yet
		return !known || d.root == user.root
	})
	files = keepIfAny(files, func(f string) bool { return g.visible(f, from) })
	if slices.Contains(files, from) {
		files = keepIfAny(files, func(f string) bool { return f == from || g[f].pkg != user.pkg })
	}
	for _, f := range files {
		if g[f] != g[files[0]] {
			return files, false
		}
	}
	return files, true
}

// visible says whether Go lets a file use what another one declares, as far as
// tests go: what is in a test file is for the tests beside it, and what is in
// an external one for those of its own package, or of one that cannot be read.
func (g goFiles) visible(declares, uses string) bool {
	if !strings.HasSuffix(declares, "_test.go") {
		return true
	}
	return strings.HasSuffix(uses, "_test.go") && path.Dir(uses) == path.Dir(declares) &&
		(!strings.HasSuffix(g[declares].pkg, "_test") || g[uses].pkg == "" || g[uses].pkg == g[declares].pkg)
}

// keepIfAny are the files that pass, or all of them when none does.
func keepIfAny(files []string, passes func(string) bool) []string {
	var out []string
	for _, f := range files {
		if passes(f) {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return files
	}
	return out
}
