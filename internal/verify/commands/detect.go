package commands

import (
	"context"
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
	maxFolders  = 20_000
	// maxLooks and maxBytes are for one call: how often a name is looked for,
	// and how much is read of files. Past them nothing more is read, and the
	// commands it was about are not Known.
	maxLooks = 10_000
	maxBytes = 64 << 20
	// maxWork is how many commands are read and names compared for one call.
	maxWork = 2_000_000
)

// tree is a project's folders that have build files, from its root, "." first,
// and what was read of its files, each once.
type tree struct {
	ctx     context.Context
	root    string
	folders []string
	leftOut []LeftOut
	looks   int
	// maxLooks is the bound of that name; a test takes a smaller one.
	maxLooks int
	bytes    int64
	work     int

	packages map[string]found
	sums     map[string]summed
	dirs     map[string]folder
	pins     map[string]goLines
	there    map[string]bool // by path, of the installed packages
	names    map[string]bool // of all scripts
	entries  map[string]listing
	texts    map[string]string // of the files that set a manager up

	// notRun are the lines the document names for work, a demo or production,
	// and the steps of them; false: only as a command by itself, not as a step
	// of another. notCalled are the scripts, targets and files they call.
	notRun    map[string]bool
	notCalled map[string]bool
	// rests are, by the words of a check that stands in such a line and stays,
	// what else the line has.
	rests map[string][]string
}

type found struct {
	projectdoc.Package
	state fileState
}

func readTree(ctx context.Context, root string) (*tree, error) {
	if st, err := os.Stat(root); err != nil {
		return nil, fmt.Errorf("the project's folder: %w", err)
	} else if !st.IsDir() {
		return nil, fmt.Errorf("the project's folder: %s is a file", root)
	}
	t := &tree{ctx: ctx, root: root, maxLooks: maxLooks, packages: map[string]found{}, sums: map[string]summed{}, dirs: map[string]folder{}, pins: map[string]goLines{}, there: map[string]bool{}, entries: map[string]listing{}, texts: map[string]string{}, notRun: map[string]bool{}, notCalled: map[string]bool{}, rests: map[string][]string{}}
	seen, deeper := 0, false
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if ctx.Err() != nil || seen > maxFolders {
			return
		}
		if seen++; seen > maxFolders {
			t.leave("", Note{OverLimit, fmt.Sprintf("%d folders", maxFolders)})
			return
		}
		if !looksAsItIs(dir) {
			t.leave(dir, Note{Reason: Unseen})
			return
		}
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			t.leave(dir, Note{Reason: Unreadable})
			return
		}
		if depth > maxDepth {
			// Only whether something is left out here.
			if slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "go.mod" || e.Name() == "package.json" }) {
				t.leave(dir, Note{OverLimit, fmt.Sprintf("%d folders deep", maxDepth)})
			}
			deeper = deeper || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.IsDir() && !skipped(e.Name()) })
			return
		}
		t.folders = append(t.folders, dir)
		for _, e := range entries {
			// A link is no folder here: it is not followed.
			if e.IsDir() && !skipped(e.Name()) {
				walk(path.Join(dir, e.Name()), depth+1)
			}
		}
	}
	walk(".", 0)
	if deeper {
		t.leave("", Note{OverLimit, "deeper folders were not looked at"})
	}
	return t, ctx.Err()
}

func (t *tree) leave(dir string, why Note) {
	if dir == "." {
		dir = ""
	}
	t.leftOut = append(t.leftOut, LeftOut{Dir: shown(dir), Note: why})
}

func skipped(folder string) bool {
	switch folder {
	case "node_modules", "vendor", "testdata":
		return true
	}
	return strings.HasPrefix(folder, ".") || strings.HasPrefix(folder, "_")
}

// takes reports whether a build file may be read, and counts it. A file that
// is there and cannot be, for its size or for where a link leads, is
// unreadable.
func (t *tree) takes(rel string) fileState {
	at := filepath.Join(t.root, filepath.FromSlash(rel))
	if _, err := os.Lstat(at); err != nil {
		return missing
	}
	if !projectdoc.IsFile(t.root, rel) {
		return unreadable
	}
	st, err := os.Stat(at)
	if err != nil {
		return unreadable
	}
	if t.bytes+st.Size() > maxBytes || t.ctx.Err() != nil {
		return tooMuch
	}
	t.bytes += st.Size()
	return aFile
}

// readPackage is the package.json of a folder, whether the walk came there or
// not.
func (t *tree) readPackage(dir string) found {
	if p, ok := t.packages[dir]; ok {
		return p
	}
	p := found{state: t.takes(path.Join(dir, "package.json"))}
	if p.state == aFile {
		var ok bool
		if p.Package, ok = projectdoc.ReadPackage(t.root, dir); !ok {
			p.state = unreadable
		}
	}
	t.packages[dir] = p
	return p
}

// Detect finds the commands of a project's Go modules and JavaScript packages.
// Folders that begin with "." or "_", node_modules, vendor and testdata are
// not looked into, nor is a folder behind a link. A project without any gives
// an empty list. When ctx ends, so does the reading, with its error.
func Detect(ctx context.Context, root string) (List, error) {
	t, err := readTree(ctx, root)
	if err != nil {
		return List{}, err
	}
	list := t.detect().inOrder()
	return list, ctx.Err()
}

// detect gives all there is, uncut.
func (t *tree) detect() List {
	list := List{Commands: []Command{}}
	for _, dir := range t.folders {
		if t.ctx.Err() != nil {
			break
		}
		in := dir
		if in == "." {
			in = ""
		}
		add := func(kind Kind, parser, program string, args ...string) {
			c := Command{Kind: kind, Program: program, Args: args, Dir: in, Parser: parser, Source: sourceDetected}
			if why, ok := t.inspect(&c); ok {
				list.Commands = append(list.Commands, c)
			} else {
				list.LeftOut = append(list.LeftOut, c.leftOut(why))
			}
		}
		switch is := t.takes(path.Join(dir, "go.mod")); is {
		case unreadable, tooMuch:
			t.leave(dir, Note{is.why(), "go.mod"})
		case aFile:
			switch {
			case !projectdoc.IsGoModule(t.root, dir):
				t.leave(dir, Note{Unreadable, "go.mod"})
			case !t.builtHere(dir):
				t.leave(dir, Note{Outside, "go.work"})
			default:
				// go writes nothing for the null device, whatever the pattern
				// matches; without it a module of one program gets a file.
				add(Build, parserGo, "go", "build", noStamp, "-o", os.DevNull, "./...")
				add(Vet, parserGo, "go", "vet", "./...")
				add(Test, parserGoTest, "go", "test", "-json", "./...")
				add(Cover, "", "go", "test", "-coverprofile="+coverFile, "./...")
			}
		}
		switch p := t.readPackage(dir); p.state {
		case unreadable, tooMuch:
			t.leave(dir, Note{p.state.why(), "package.json"})
		case aFile:
			for _, s := range []struct {
				kind   Kind
				script string
			}{{Build, "build"}, {Test, "test"}} {
				if !p.Has(s.script) {
					continue
				}
				if why := t.fromAbove(dir, s.script); why != "" {
					list.LeftOut = append(list.LeftOut, LeftOut{Kind: s.kind, Dir: in, Text: p.Manager + " run " + s.script, Note: Note{Reason: why}})
					continue
				}
				add(s.kind, "", p.Manager, "run", s.script)
			}
		}
		if projectdoc.IsFile(t.root, path.Join(dir, "tsconfig.json")) {
			// The installed compiler by its file: nothing looks for it
			// elsewhere, and nothing is loaded.
			if tsc := t.installed(dir, compiler); tsc != "" {
				add(Types, parserTSC, "node", tsc, "--noEmit")
			} else {
				list.LeftOut = append(list.LeftOut, LeftOut{Kind: Types, Dir: in, Note: Note{NotFound, "node_modules/typescript"}})
			}
		}
	}
	list.LeftOut = append(t.leftOut, list.LeftOut...)
	return list
}

// builtHere reports whether the go command takes the module by itself: with a
// go.work in the project above it, only when that one names it.
func (t *tree) builtHere(module string) bool {
	for dir := module; ; dir = path.Dir(dir) {
		if t.takes(path.Join(dir, "go.work")) == aFile {
			if uses, ok := projectdoc.ReadGoWork(t.root, dir); ok {
				return slices.ContainsFunc(uses, func(use string) bool {
					return path.Join(dir, filepath.ToSlash(use)) == module
				})
			}
		}
		if dir == "." {
			return true
		}
	}
}

// fromAbove is why a script is not run by itself: the top of the workspace has
// it too. For a package of that workspace it is the one that builds or tests
// them all. Another package in its folders is none of its own, and whether it
// is to be checked is for a person to say, in the document.
func (t *tree) fromAbove(dir, script string) Reason {
	for top := dir; top != "."; {
		top = path.Dir(top)
		p := t.readPackage(top)
		if p.state != aFile || !p.Workspaces || !p.Has(script) {
			continue
		}
		rel := dir
		if top != "." {
			rel = strings.TrimPrefix(dir, top+"/")
		}
		if p.Owns(rel) {
			return FromTop
		}
		return Outside
	}
	return ""
}

// isThere reports a file of node_modules.
func (t *tree) isThere(rel string) bool {
	is, ok := t.there[rel]
	if !ok && t.look() {
		st, err := os.Stat(filepath.Join(t.root, filepath.FromSlash(rel)))
		is = err == nil && st.Mode().IsRegular()
		t.there[rel] = is
	}
	return is
}

// installed finds a file of node_modules as node does: from the folder up to
// the project's root. The path is from the folder; "" when it is not there. A
// copy of the project may have its node_modules linked in, so where the file
// lies does not matter; nobody reads it here.
func (t *tree) installed(dir, file string) string {
	up := ""
	for {
		name := path.Join("node_modules", file)
		if t.isThere(path.Join(dir, name)) {
			return up + name
		}
		if dir == "." {
			return ""
		}
		dir, up = path.Dir(dir), up+"../"
	}
}
