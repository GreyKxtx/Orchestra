package ckg

import (
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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
	rules []ignoreRule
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
		var rules []ignoreRule
		for _, name := range ignoreFileNames {
			rules = append(rules, readIgnoreFile(filepath.Join(r.root, filepath.FromSlash(rel), name))...)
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
			if f.rules[i].matches(name, isDir, r.fold) {
				return !f.rules[i].negate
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

// ignoreRule is one pattern of an ignore file.
type ignoreRule struct {
	negate  bool
	dirOnly bool
	// base is the pattern when it has no slash: it matches a name at any
	// depth. Otherwise path is the pattern's segments, matched from the ignore
	// file's directory down; "**" stands for any number of them.
	base string
	path []string
}

// readIgnoreFile parses an ignore file; one that is missing, a link (git does
// not follow it, and it may lead out of the workspace) or unreadable has no
// patterns.
func readIgnoreFile(path string) []ignoreRule {
	info, err := os.Lstat(path)
	if err != nil || info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rules []ignoreRule
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		if rule, ok := parseIgnoreLine(line); ok {
			rules = append(rules, rule)
		}
	}
	return rules
}

func parseIgnoreLine(line string) (ignoreRule, bool) {
	line = trimTrailingSpaces(strings.TrimSuffix(line, "\r"))
	if line == "" || line[0] == '#' {
		return ignoreRule{}, false
	}
	var rule ignoreRule
	if line[0] == '!' {
		rule.negate = true
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = line[:len(line)-1]
	}
	if line == "" {
		return ignoreRule{}, false
	}
	if !strings.Contains(line, "/") {
		rule.base = line
		return rule, true
	}
	rule.path = strings.Split(strings.TrimPrefix(line, "/"), "/")
	return rule, true
}

// trimTrailingSpaces drops the spaces that end a line, except one a backslash
// keeps.
func trimTrailingSpaces(line string) string {
	end := len(line)
	for end > 0 && line[end-1] == ' ' {
		end--
	}
	if end == len(line) {
		return line
	}
	slashes := 0
	for end-slashes > 0 && line[end-slashes-1] == '\\' {
		slashes++
	}
	if slashes%2 == 1 {
		end++
	}
	return line[:end]
}

// matches reports whether the pattern names name, a path under the ignore
// file's directory.
func (p ignoreRule) matches(name string, isDir, fold bool) bool {
	if p.dirOnly && !isDir {
		return false
	}
	if p.base != "" {
		return wildMatch(p.base, pathpkg.Base(name), fold)
	}
	return matchSegments(p.path, strings.Split(name, "/"), fold)
}

func matchSegments(pattern, name []string, fold bool) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			if len(pattern) == 1 {
				return len(name) > 0 // "a/**" is what is in a, not a
			}
			for i := 0; i <= len(name); i++ {
				if matchSegments(pattern[1:], name[i:], fold) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 || !wildMatch(pattern[0], name[0], fold) {
			return false
		}
		pattern, name = pattern[1:], name[1:]
	}
	return len(name) == 0
}

// wildMatch matches one name against one glob as git's wildmatch does, byte by
// byte: *, ?, [a-z], [!a-z], [[:alpha:]] and \ to take a character as it is.
// path.Match has neither [!…] nor the named classes.
func wildMatch(pattern, name string, fold bool) bool {
	// The last star seen, and where the name stood: a mismatch after it goes
	// back and lets the star take one more byte.
	starP, starN := -1, 0
	p, n := 0, 0
	for n < len(name) {
		width := 0 // how much of the pattern this byte of the name uses up
		if p < len(pattern) {
			switch c := pattern[p]; c {
			case '*':
				starP, starN = p, n
				p++
				continue
			case '?':
				width = 1
			case '[':
				if ok, w := matchClass(pattern[p:], name[n], fold); ok {
					width = w
				}
			case '\\':
				if p+1 < len(pattern) && sameByte(pattern[p+1], name[n], fold) {
					width = 2
				}
			default:
				if sameByte(c, name[n], fold) {
					width = 1
				}
			}
		}
		if width > 0 {
			p += width
			n++
			continue
		}
		if starP < 0 {
			return false
		}
		starN++
		p, n = starP+1, starN
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

func sameByte(a, b byte, fold bool) bool {
	return a == b || (fold && lowerByte(a) == lowerByte(b))
}

func lowerByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

func upperByte(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - ('a' - 'A')
	}
	return b
}

// matchClass matches c against the bracket expression pattern begins with and
// returns that expression's length. One that is never closed matches nothing.
func matchClass(pattern string, c byte, fold bool) (bool, int) {
	i := 1
	negate := i < len(pattern) && (pattern[i] == '!' || pattern[i] == '^')
	if negate {
		i++
	}
	in := func(lo, hi byte) bool {
		if lo <= c && c <= hi {
			return true
		}
		return fold && (lo <= lowerByte(c) && lowerByte(c) <= hi || lo <= upperByte(c) && upperByte(c) <= hi)
	}
	matched := false
	for first := true; ; first = false {
		if i >= len(pattern) {
			return false, 0
		}
		if pattern[i] == ']' && !first {
			return matched != negate, i + 1
		}
		if strings.HasPrefix(pattern[i:], "[:") {
			if end := strings.Index(pattern[i+2:], ":]"); end >= 0 {
				if inNamedClass(pattern[i+2:i+2+end], c, fold) {
					matched = true
				}
				i += end + 4
				continue
			}
		}
		lo := pattern[i]
		if lo == '\\' {
			if i++; i >= len(pattern) {
				return false, 0
			}
			lo = pattern[i]
		}
		i++
		hi := lo
		if i+1 < len(pattern) && pattern[i] == '-' && pattern[i+1] != ']' {
			i++
			if hi = pattern[i]; hi == '\\' {
				if i++; i >= len(pattern) {
					return false, 0
				}
				hi = pattern[i]
			}
			i++
		}
		if in(lo, hi) {
			matched = true
		}
	}
}

func inNamedClass(class string, c byte, fold bool) bool {
	lower := c >= 'a' && c <= 'z'
	upper := c >= 'A' && c <= 'Z'
	digit := c >= '0' && c <= '9'
	graph := c > ' ' && c < 0x7f
	switch class {
	case "alnum":
		return lower || upper || digit
	case "alpha":
		return lower || upper
	case "digit":
		return digit
	case "lower":
		return lower || (fold && upper)
	case "upper":
		return upper || (fold && lower)
	case "xdigit":
		return digit || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
	case "space":
		return c == ' ' || (c >= '\t' && c <= '\r')
	case "blank":
		return c == ' ' || c == '\t'
	case "punct":
		return graph && !lower && !upper && !digit
	case "graph":
		return graph
	case "print":
		return graph || c == ' '
	case "cntrl":
		return c < ' ' || c == 0x7f
	}
	return false
}
