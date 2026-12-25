// Package gitignore answers what git would leave out of a tree: the patterns
// of its .gitignore files, by git's rules. It is a leaf: standard library only.
package gitignore

import (
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"
)

// Tree is a directory tree with its .gitignore files. A file governs its own
// directory and what is below; the deepest one that matches a path decides,
// within a file the last pattern does, and nothing under an ignored directory
// comes back.
//
// Only the tree's own files are read, each on the first question that needs
// it: git also looks at the ignore files above a repository's subdirectory and
// at the user's global one, which lie outside the tree. A Tree is one
// goroutine's.
type Tree struct {
	root string
	over func(rel string) (data []byte, ok bool)
	fold bool
	dirs map[string]*directory
}

// directory is a directory's standing: ignored itself, or the rules that
// govern what is in it, the nearest file first. Its own file is among them
// once read says it was looked for.
type directory struct {
	ignored bool
	read    bool
	files   []ruleFile
}

type ruleFile struct {
	dir   string // the directory it is in, under the root
	rules []Rule
}

// Open is the tree at root as its ignore files are now.
func Open(root string) *Tree {
	return &Tree{
		root: root,
		fold: runtime.GOOS == "windows" || runtime.GOOS == "darwin",
		dirs: map[string]*directory{},
	}
}

// OpenOver is Open with some of the ignore files not as the disk has them:
// where over knows the file at rel, its data stands in place of the one there,
// and no data is a file that is gone.
func OpenOver(root string, over func(rel string) (data []byte, ok bool)) *Tree {
	t := Open(root)
	t.over = over
	return t
}

// Ignored reports whether rel, a slash-separated path under the root and a
// directory when isDir, is ignored — by itself or with a directory above it.
func (t *Tree) Ignored(rel string, isDir bool) bool {
	if rel == "" || rel == "." {
		return false
	}
	if isDir {
		return t.standing(rel).ignored
	}
	parent := t.governing(parentDir(rel))
	return parent.ignored || t.matches(rel, false, parent.files)
}

// governing is a directory's standing with its own ignore file read.
func (t *Tree) governing(rel string) *directory {
	d := t.standing(rel)
	if !d.ignored && !d.read {
		if rules := t.rulesIn(rel); len(rules) > 0 {
			d.files = append([]ruleFile{{dir: rel, rules: rules}}, d.files...)
		}
		d.read = true
	}
	return d
}

// rulesIn is what the ignore file of the directory rel says.
func (t *Tree) rulesIn(rel string) []Rule {
	name := pathpkg.Join(rel, ".gitignore")
	if t.over != nil {
		if data, ok := t.over(name); ok {
			return parse(data)
		}
	}
	return ReadFile(filepath.Join(t.root, filepath.FromSlash(name)))
}

// standing is whether a directory is ignored, worked out from the ones above
// it on the first question.
func (t *Tree) standing(rel string) *directory {
	if d := t.dirs[rel]; d != nil {
		return d
	}
	d := &directory{}
	if rel != "" {
		parent := t.governing(parentDir(rel))
		d.ignored = parent.ignored || t.matches(rel, true, parent.files)
		d.files = parent.files
	}
	t.dirs[rel] = d
	return d
}

// matches decides one path whose parent directory is not ignored.
func (t *Tree) matches(rel string, isDir bool, files []ruleFile) bool {
	for _, f := range files {
		name := rel
		if f.dir != "" {
			name = rel[len(f.dir)+1:]
		}
		for i := len(f.rules) - 1; i >= 0; i-- {
			if f.rules[i].Matches(name, isDir, t.fold) {
				return !f.rules[i].Negate
			}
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

// Rule is one pattern of an ignore file.
type Rule struct {
	// Negate marks a pattern that takes a path back ("!keep.log").
	Negate  bool
	dirOnly bool
	// base is the pattern when it has no slash: it matches a name at any
	// depth. Otherwise path is the pattern's segments, matched from the ignore
	// file's directory down; "**" stands for any number of them.
	base string
	path []string
}

// ReadFile parses an ignore file; one that is missing, a link (git does
// not follow it, and it may lead out of the workspace) or unreadable has no
// patterns.
func ReadFile(path string) []Rule {
	info, err := os.Lstat(path)
	if err != nil || info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parse(data)
}

func parse(data []byte) []Rule {
	var rules []Rule
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		if rule, ok := parseLine(line); ok {
			rules = append(rules, rule)
		}
	}
	return rules
}

func parseLine(line string) (Rule, bool) {
	line = trimTrailingSpaces(strings.TrimSuffix(line, "\r"))
	if line == "" || line[0] == '#' {
		return Rule{}, false
	}
	var rule Rule
	if line[0] == '!' {
		rule.Negate = true
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = line[:len(line)-1]
	}
	if line == "" {
		return Rule{}, false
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

// Matches reports whether the pattern names name, a path under the ignore
// file's directory. fold compares without case, as git does where file names
// have none.
func (p Rule) Matches(name string, isDir, fold bool) bool {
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
