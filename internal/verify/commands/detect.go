package commands

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
)

const (
	maxCommands = 20
	maxDepth    = 4
	maxFolders  = 5000
)

// tree is a project's folders that have build files, from its root, "." first.
type tree struct {
	root     string
	folders  []string
	packages map[string]projectdoc.Package
	// notRun are the lines the document names for work, a demo or production.
	notRun []string
}

func readTree(root string) (*tree, error) {
	if st, err := os.Stat(root); err != nil {
		return nil, fmt.Errorf("the project's folder: %w", err)
	} else if !st.IsDir() {
		return nil, fmt.Errorf("the project's folder: %s is a file", root)
	}
	t := &tree{root: root, packages: map[string]projectdoc.Package{}}
	seen := 0
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if seen++; seen > maxFolders || !shownAsIs(dir) {
			return
		}
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			return
		}
		t.folders = append(t.folders, dir)
		if p, ok := projectdoc.ReadPackage(root, dir); ok {
			t.packages[dir] = p
		}
		for _, e := range entries {
			// A link is no folder here: it is not followed.
			if !e.IsDir() || depth == maxDepth || skipped(e.Name()) {
				continue
			}
			walk(path.Join(dir, e.Name()), depth+1)
		}
	}
	walk(".", 0)
	return t, nil
}

func skipped(folder string) bool {
	switch folder {
	case "node_modules", "vendor", "testdata":
		return true
	}
	return strings.HasPrefix(folder, ".") || strings.HasPrefix(folder, "_")
}

// Detect finds the commands of a project's Go modules and JavaScript packages,
// 20 at most: a folder comes with all of its commands or with none. A project
// without any gives an empty list.
func Detect(root string) ([]Command, error) {
	t, err := readTree(root)
	if err != nil {
		return nil, err
	}
	return t.detect(), nil
}

func (t *tree) detect() []Command {
	list := []Command{}
	for _, dir := range t.folders {
		var here []Command
		add := func(kind Kind, parser, program string, args ...string) {
			c := Command{Kind: kind, Program: program, Args: args, Parser: parser, Source: sourceDetected}
			if dir != "." {
				c.Dir = dir
			}
			if t.inspect(&c) {
				here = append(here, c)
			}
		}
		if projectdoc.IsGoModule(t.root, dir) && t.builtHere(dir) {
			add(Build, parserGo, "go", "build", "./...")
			add(Vet, parserGo, "go", "vet", "./...")
			add(Test, parserGoTest, "go", "test", "-json", "./...")
			add(Cover, "", "go", "test", "-coverprofile="+coverFile, "./...")
		}
		if p, ok := t.packages[dir]; ok {
			for _, s := range []struct {
				kind   Kind
				script string
			}{{Build, "build"}, {Test, "test"}} {
				if p.Has(s.script) && !t.runFromAbove(dir, s.script) {
					add(s.kind, "", p.Manager, "run", s.script)
				}
			}
		}
		if projectdoc.IsFile(t.root, path.Join(dir, "tsconfig.json")) {
			// The installed compiler by its file: nothing looks for it
			// elsewhere, and nothing is loaded.
			if tsc := t.installed(dir, "typescript/bin/tsc"); tsc != "" {
				add(Types, parserTSC, "node", tsc, "--noEmit")
			}
		}
		if len(list)+len(here) > maxCommands {
			break
		}
		list = append(list, here...)
	}
	return inOrder(list)
}

// builtHere reports whether the go command takes the module by itself: with a
// go.work in the project above it, only when that one names it.
func (t *tree) builtHere(module string) bool {
	for dir := module; ; dir = path.Dir(dir) {
		if uses, ok := projectdoc.ReadGoWork(t.root, dir); ok {
			return slices.ContainsFunc(uses, func(use string) bool {
				return path.Join(dir, filepath.ToSlash(use)) == module
			})
		}
		if dir == "." {
			return true
		}
	}
}

// runFromAbove reports a script the top of the package's workspace has too:
// it is the one that builds or tests them all.
func (t *tree) runFromAbove(dir, script string) bool {
	for dir != "." {
		dir = path.Dir(dir)
		if p, ok := t.packages[dir]; ok && p.Workspaces && p.Has(script) {
			return true
		}
	}
	return false
}

// installed finds a file of node_modules as node does: from the folder up to
// the project's root. The path is from the folder; "" when it is not there. A
// copy of the project may have its node_modules linked in, so where the file
// lies does not matter; nobody reads it here.
func (t *tree) installed(dir, file string) string {
	up := ""
	for {
		name := path.Join("node_modules", file)
		if st, err := os.Stat(filepath.Join(t.root, filepath.FromSlash(path.Join(dir, name)))); err == nil && st.Mode().IsRegular() {
			return up + name
		}
		if dir == "." {
			return ""
		}
		dir, up = path.Dir(dir), up+"../"
	}
}
