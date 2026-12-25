package ckg

import (
	"context"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/excludes"
)

// leftOutLook is how many entries of one directory that is left out are looked
// at for code. One with more is taken to have some.
var leftOutLook = 20_000

// LeftOut are the places in the folders with code that the graph does not have
// because an ignore file or exclude_dirs says so, in order: a file, or a
// directory for all that is in it. Code is what imports are read of. A folder
// that is a file is asked about like one.
//
// What no scan enters whatever the settings say, and what tools write, is no
// code of the project and is not among them, unless a folder is such itself.
// Nor is a file that is too large or cannot be read.
func (o *Orchestrator) LeftOut(ctx context.Context, folders []string) ([]string, error) {
	l := leftOut{ctx: ctx, root: o.root, rules: o.scanner.ignores}
	for _, folder := range folders {
		info, ok := l.own(folder)
		if !ok {
			continue
		}
		var err error
		switch {
		case !info.IsDir():
			l.file(folder, info.Mode())
		case l.rules.ignored(folder, true):
			err = l.hidden(folder)
		default:
			err = l.walk(folder)
		}
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(l.found)
	return slices.Compact(l.found), nil
}

type leftOut struct {
	ctx   context.Context
	root  string
	rules *ignoreRules
	found []string
}

func (l *leftOut) path(rel string) string { return filepath.Join(l.root, filepath.FromSlash(rel)) }

// own is the entry at rel, if every directory above it is one of the project's
// own: the graph follows no link.
func (l *leftOut) own(rel string) (info fs.FileInfo, ok bool) {
	for i := range len(rel) + 1 {
		if i < len(rel) && rel[i] != '/' {
			continue
		}
		var err error
		if info, err = os.Lstat(l.path(rel[:i])); err != nil || i < len(rel) && !info.IsDir() {
			return nil, false
		}
	}
	return info, true
}

func (l *leftOut) walk(dir string) error {
	if err := l.ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(l.path(dir))
	if err != nil {
		return nil // the scan says what it could not read
	}
	for _, e := range entries {
		rel := dir + "/" + e.Name()
		switch {
		case !e.IsDir():
			l.file(rel, e.Type())
		case !l.rules.ignored(rel, true):
			err = l.walk(rel)
		case !notOurs(e.Name()):
			err = l.hidden(rel)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *leftOut) file(rel string, mode fs.FileMode) {
	if mode.IsRegular() && isCode(rel) && l.rules.ignored(rel, false) {
		l.found = append(l.found, rel)
	}
}

// hidden notes a directory that is left out if there is code in it.
func (l *leftOut) hidden(dir string) error {
	code, looked := false, 0
	err := filepath.WalkDir(l.path(dir), func(p string, e fs.DirEntry, err error) error {
		if cerr := l.ctx.Err(); cerr != nil {
			return cerr
		}
		if looked++; looked > leftOutLook || err != nil && !errors.Is(err, fs.ErrNotExist) {
			code = true // nobody can say that there is none
			return fs.SkipAll
		}
		switch {
		case err != nil:
			return nil
		case e.IsDir() && looked > 1 && notOurs(e.Name()):
			return fs.SkipDir
		case e.Type().IsRegular() && isCode(p):
			code = true
			return fs.SkipAll
		}
		return nil
	})
	if code {
		l.found = append(l.found, dir)
	}
	return err
}

// notOurs reports a directory that by its name holds no code of the project.
func notOurs(name string) bool { return outputDirs[name] || excludes.New(nil).Match(name) }

func isCode(name string) bool {
	return LinksImports(LanguageFromExt(strings.ToLower(pathpkg.Ext(filepath.ToSlash(name)))))
}
