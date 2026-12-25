package checks

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/gitignore"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// missingTree tells what there is, in the project as the checks have it and on
// the disk: the graph leaves out what Git ignores and what builds make, and an
// import of that is not missing. A folder is listed, and nothing in it read.
type missingTree struct {
	root    string
	files   map[string]bool
	begins  map[string]bool // every folder, and every file by each of its shorter names: x of x.ios.tsx
	folders map[string]bool
	goDirs  map[string]bool
	ignored *gitignore.Tree
	listed  map[string][]string // of the disk, by folder
}

func missingTreeOf(p *rules.Project) *missingTree {
	t := &missingTree{root: p.Root, files: map[string]bool{}, begins: map[string]bool{}, folders: map[string]bool{}, goDirs: map[string]bool{}, listed: map[string][]string{}}
	if p.Root != "" {
		t.ignored = gitignore.Open(p.Root)
	}
	for _, f := range p.Files {
		t.files[f.Path] = true
		dir, base := path.Split(f.Path)
		for i := range base {
			if base[i] == '.' && i > 0 && !missingIsBeside(base[i:]) {
				t.begins[dir+base[:i]] = true
			}
		}
		t.begins[f.Path] = true
		for d := path.Dir(f.Path); !t.folders[d]; d = path.Dir(d) {
			t.folders[d], t.begins[d] = true, true
		}
		if strings.HasSuffix(base, ".go") {
			t.goDirs[path.Dir(f.Path)] = true
		}
	}
	return t
}

// list are the names in a folder of the disk; nothing outside of the project.
func (t *missingTree) list(dir string) []string {
	names, had := t.listed[dir]
	if had || t.root == "" {
		return names
	}
	if real, _, err := fsutil.ResolveInWorkspace(t.root, filepath.Join(t.root, filepath.FromSlash(dir))); err == nil {
		entries, _ := os.ReadDir(real)
		for _, e := range entries {
			names = append(names, e.Name())
		}
	}
	t.listed[dir] = names
	return names
}

// has reports a folder, or a file by its name with any more after a dot.
func (t *missingTree) has(name string) bool {
	if t.begins[name] {
		return true
	}
	base := path.Base(name)
	for _, n := range t.list(path.Dir(name)) {
		if rest, ok := strings.CutPrefix(n, base); ok && (rest == "" || rest[0] == '.' && !missingIsBeside(rest)) {
			return true
		}
	}
	return false
}

// missingIsBeside reports the end of a file's name that says it is about the
// one called by the beginning: x.test.ts is there without x.
func missingIsBeside(end string) bool {
	for _, what := range []string{".test.", ".spec.", ".stories.", ".bench.", ".cy."} {
		if strings.HasPrefix(end, what) {
			return true
		}
	}
	return false
}

// hasFile reports a very file. Git may leave out a go.work, and it counts.
func (t *missingTree) hasFile(name string) bool {
	return t.files[name] || slices.Contains(t.list(path.Dir(name)), path.Base(name))
}

// place is a settings file a finding rests on, if it is one of the project's.
func (t *missingTree) place(rests []arch.Place, name string) []arch.Place {
	if t.files[name] {
		rests = append(rests, arch.Place{File: name})
	}
	return rests
}

// hasGo reports a folder with Go in it.
func (t *missingTree) hasGo(dir string) bool {
	if t.goDirs[dir] {
		return true
	}
	for _, n := range t.list(dir) {
		if strings.HasSuffix(n, ".go") {
			return true
		}
	}
	return false
}

// missingOutputs are folders that programs write, as far as they are not there.
var missingOutputs = map[string]bool{
	"dist": true, "build": true, "out": true, "output": true, "esm": true, "cjs": true, "umd": true, "target": true, "coverage": true,
	"gen": true, "generated": true, "_generated": true, "__generated__": true,
}

// isMade reports what a program may yet make: Git leaves it out, or it is to
// lie in a folder that is called like one and is not there. ext is that of the
// file asking: where Git leaves out all .js, those are made of the .ts, and it is
// the .ts that is missing.
func (t *missingTree) isMade(name, ext string) bool {
	if e := path.Ext(name); slices.Contains(missingExts, e) {
		name = strings.TrimSuffix(name, e)
	}
	if t.ignored != nil && (t.ignored.Ignored(name, true) || t.ignored.Ignored(name, false) || t.ignored.Ignored(name+ext, false)) {
		return true
	}
	if ext != ".go" {
		name = path.Dir(name) // the name of a file says nothing of the kind
	}
	for d := name; d != "." && d != "/"; d = path.Dir(d) {
		if base := path.Base(d); (missingOutputs[base] || strings.HasPrefix(base, ".")) && !t.has(d) {
			return true
		}
	}
	return false
}
