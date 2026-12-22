package ckg

import (
	"io/fs"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/gitignore"
)

// alwaysExcluded are the directories no scan enters, together with the
// project's exclude_dirs. An ignore file cannot take them back.
var alwaysExcluded = []string{".git", "vendor", "node_modules", "dist", "build", ".orchestra"}

// outputDirs are directories tools write: builds, caches, environments. They
// are left out like the ones above, but any ignore file may take one back
// ("!target/"), since a project can name its source so. Names that are source
// as often as output (bin, out, obj, coverage) are left to the ignore files.
var outputDirs = map[string]bool{
	".next": true, ".nuxt": true, ".output": true, ".svelte-kit": true, ".angular": true, ".docusaurus": true,
	".turbo": true, ".parcel-cache": true, ".vercel": true, ".netlify": true, ".wrangler": true, ".serverless": true,
	".cache": true, ".yarn": true, "bower_components": true,
	".venv": true, "venv": true, "__pycache__": true, ".tox": true, ".nox": true, ".eggs": true,
	".mypy_cache": true, ".pytest_cache": true, ".ruff_cache": true, "site-packages": true,
	"target": true, ".gradle": true, ".dart_tool": true, ".terraform": true,
	".build": true, "DerivedData": true, "Pods": true, "_build": true,
}

// ignoreFileNames are the files whose patterns say what the graph leaves out,
// in the order they are read: in one directory the later one has the last word.
var ignoreFileNames = []string{".gitignore", ".orchestraignore"}

// isIgnoreFile reports whether a path names an ignore file: a change to one
// changes which other files belong to the graph.
func isIgnoreFile(rel string) bool {
	base := pathpkg.Base(rel)
	for _, name := range ignoreFileNames {
		if base == name {
			return true
		}
	}
	return false
}

// ignoreRules says which paths of a workspace the graph leaves out: the
// excluded directories, and what the ignore files name, by git's rules — a
// file governs its own directory and what is below, the deepest one that
// matches decides, within a file the last pattern does, and nothing under an
// ignored directory comes back. The scanner and the watcher both ask it, so
// they agree on what the tree is.
//
// Only the workspace's own files are read: git also looks at the ignore files
// above a repository's subdirectory and at the user's global one, which lie
// outside the project.
type ignoreRules struct {
	root     string
	excluded []string
	// fold compares names without case, as git does where file names have none.
	fold bool

	// dirs is what is known of each directory asked about, by its path under
	// the root. It is filled on demand: a pass over a few named paths reads
	// the ignore files above them and no others.
	mu   sync.Mutex
	dirs map[string]*ignoreDir
}

// ignoreDir is a directory's standing: ignored itself, or the rule files that
// govern what is in it, the nearest first. Its own are among them once read
// says they were looked for.
type ignoreDir struct {
	ignored bool
	read    bool
	files   []ignoreFile
}

type ignoreFile struct {
	dir   string // the directory it is in, under the root
	rules []gitignore.Rule
}

func newIgnoreRules(root string, exclude []string) *ignoreRules {
	r := &ignoreRules{
		root:     root,
		excluded: append([]string(nil), alwaysExcluded...),
		fold:     runtime.GOOS == "windows" || runtime.GOOS == "darwin",
		dirs:     map[string]*ignoreDir{},
	}
	for _, e := range exclude {
		e = strings.Trim(filepath.ToSlash(strings.TrimSpace(e)), "/")
		if e != "" && !strings.HasPrefix(e, "!") {
			r.excluded = append(r.excluded, e)
		}
	}
	return r
}

// reset forgets what was read, so the next question reads the ignore files as
// they are now.
func (r *ignoreRules) reset() {
	r.mu.Lock()
	r.dirs = map[string]*ignoreDir{}
	r.mu.Unlock()
}

// ignored reports whether a path under the root ("" is the root itself), a
// directory when isDir, is left out of the graph.
func (r *ignoreRules) ignored(rel string, isDir bool) bool {
	if rel == "" || rel == "." {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if isDir {
		return r.standing(rel).ignored
	}
	parent := r.governing(parentDir(rel))
	return parent.ignored || r.matches(rel, false, parent.files)
}

// listed tells the rules what a walk found in a directory. Most have no
// ignore file, and the disk need not be asked for one.
func (r *ignoreRules) listed(rel string, entries []fs.DirEntry) {
	for _, e := range entries {
		if isIgnoreFile(e.Name()) {
			return
		}
	}
	r.mu.Lock()
	r.standing(rel).read = true
	r.mu.Unlock()
}

// governing is a directory's standing with its own ignore files read.
func (r *ignoreRules) governing(rel string) *ignoreDir {
	d := r.standing(rel)
	if !d.ignored && !d.read {
		var rules []gitignore.Rule
		for _, name := range ignoreFileNames {
			rules = append(rules, gitignore.ReadFile(filepath.Join(r.root, filepath.FromSlash(rel), name))...)
		}
		if len(rules) > 0 {
			d.files = append([]ignoreFile{{dir: rel, rules: rules}}, d.files...)
		}
		d.read = true
	}
	return d
}

// standing is whether a directory is ignored, worked out from the ones above
// it on the first question.
func (r *ignoreRules) standing(rel string) *ignoreDir {
	d := r.dirs[rel]
	if d != nil {
		return d
	}
	d = &ignoreDir{}
	if rel != "" {
		parent := r.governing(parentDir(rel))
		d.ignored = parent.ignored || r.matches(rel, true, parent.files)
		d.files = parent.files
	}
	r.dirs[rel] = d
	return d
}

// matches decides one path whose parent directory is not ignored.
func (r *ignoreRules) matches(rel string, isDir bool, files []ignoreFile) bool {
	if r.isExcluded(rel) {
		return true
	}
	for _, f := range files {
		name := rel
		if f.dir != "" {
			name = rel[len(f.dir)+1:]
		}
		for i := len(f.rules) - 1; i >= 0; i-- {
			if f.rules[i].Matches(name, isDir, r.fold) {
				return !f.rules[i].Negate
			}
		}
	}
	return isDir && outputDirs[pathpkg.Base(rel)]
}

// isExcluded applies exclude_dirs: a name matches a directory or file of that
// name anywhere, a path that place under the root; both may be globs.
func (r *ignoreRules) isExcluded(rel string) bool {
	base := pathpkg.Base(rel)
	for _, e := range r.excluded {
		subject := base
		if strings.Contains(e, "/") {
			subject = rel
		}
		if subject == e {
			return true
		}
		if ok, _ := pathpkg.Match(e, subject); ok {
			return true
		}
	}
	return false
}

func parentDir(rel string) string {
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		return rel[:i]
	}
	return ""
}
