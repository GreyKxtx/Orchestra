// Package parse reads what builds and tests wrote. It runs nothing.
//
// The text is not ours: a program of the project wrote it, and it may be of
// any length, cut in the middle, coloured, or in another encoding. A line, a
// message, a list and what is held at one time all have a bound, and what is
// given back is valid UTF-8 without control characters.
//
// Nor is it to be believed: a program may print what a good run prints. So
// the exit code of the command is asked for everywhere, and nothing that was
// printed makes a result look better than the code allows.
package parse

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// maxLine is the longest line that is read; the go command itself cuts a
	// test's output into pieces of 4 KB.
	maxLine = 1 << 20
	maxPath = 1 << 10
)

// readLines gives fn every line of r without its end. A line over maxLine
// comes as its beginning, with long set. The slice is fn's until it returns.
func readLines(r io.Reader, fn func(line []byte, long bool)) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var line []byte
	long := false
	for {
		part, err := br.ReadSlice('\n')
		more := errors.Is(err, bufio.ErrBufferFull)
		if room := maxLine - len(line); len(part) > room {
			part, long = part[:room], true
		}
		if !more && len(line) == 0 {
			line = part // the usual case: nothing to put together
		} else {
			line = append(line, part...)
		}
		if more {
			continue
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if len(line) > 0 {
			fn(trimEnd(line), long)
		}
		if err != nil {
			return nil
		}
		line, long = nil, false
	}
}

func trimEnd(line []byte) []byte {
	if n := len(line); n > 0 && line[n-1] == '\n' {
		line = line[:n-1]
	}
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	return line
}

// clean is s without colours, other control characters and what is not seen
// but changes how the rest is shown, as the marks of direction do; what is
// not UTF-8 becomes U+FFFD. Line ends and tabs stay.
func clean(s string) string {
	plain := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 0x7f || c < 0x20 && c != '\n' && c != '\t' {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	// After a title without an end no other is looked for on its line: an
	// input of nothing but beginnings would be read over and over.
	noTitle := false
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			n := 2
			if title := strings.HasPrefix(s[i:], "\x1b]"); !title || !noTitle {
				n = escapeLen(s[i:])
				noTitle = noTitle || title && n == 2
			}
			i += n
			continue
		}
		noTitle = noTitle && s[i] != '\n'
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		switch {
		case r == '\n' || r == '\t':
		case r < 0x20, r >= 0x7f && r < 0xa0, unseen(r):
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// unseen: marks of direction, spaces without a width, line ends other than
// \n. The two joiners stay, some scripts write words with them.
func unseen(r rune) bool {
	return r == 0x2028 || r == 0x2029 || unicode.Is(unicode.Cf, r) && r != 0x200c && r != 0x200d
}

// escapeLen is the length of the terminal sequence s begins with. One that
// does not end on its line is taken for its first two bytes, so that it hides
// nothing of what follows.
func escapeLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[': // colours and the cursor
		for i := 2; i < len(s) && s[i] >= 0x20 && s[i] < 0x7f; i++ {
			if s[i] >= 0x40 {
				return i + 1
			}
		}
		return 2
	case ']': // titles and links
		// Longer than any real one is not looked at.
		for i := 2; i < len(s) && i < maxPath && s[i] != '\n'; i++ {
			if s[i] == 0x07 {
				return i + 1
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
		}
		return 2
	}
	if s[1] >= 0x20 && s[1] < 0x7f {
		return 2
	}
	return 1
}

// head is the first n bytes of s at most, to a whole character. It does not
// hold on to the rest of s.
func head(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.Clone(s[:n])
}

// tail is the last n bytes of s at most: from the start of a line where there
// is one, else from a whole character.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	if s[i-1] != '\n' {
		if nl := strings.IndexByte(s[i:], '\n'); nl >= 0 && nl < n-1 {
			i += nl + 1
		} else {
			for i < len(s) && !utf8.RuneStart(s[i]) {
				i++
			}
		}
	}
	return strings.Clone(s[i:])
}

// project is the folder paths are told from.
type project struct {
	roots  []string // slashes; the folder and, where it is a link, what it leads to
	module string   // the module of its go.mod, "" when there is none
}

func newProject(root string) project {
	if root == "" {
		return project{}
	}
	p := project{roots: []string{path.Clean(slashes(root))}}
	// A program may name its folder by where the link leads.
	if real, err := filepath.EvalSymlinks(root); err == nil {
		if real = path.Clean(slashes(real)); real != p.roots[0] {
			p.roots = append(p.roots, real)
		}
	}
	return p
}

// newGoProject also knows the module's name, which turns a package into its
// folder.
func newGoProject(root string) project {
	p := newProject(root)
	if root == "" {
		return p
	}
	f, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return p
	}
	defer f.Close()
	_ = readLines(io.LimitReader(f, 64<<10), func(line []byte, _ bool) {
		words := strings.Fields(string(line))
		if p.module == "" && len(words) >= 2 && words[0] == "module" {
			p.module = strings.Trim(words[1], "\"`")
		}
	})
	return p
}

// dir is the folder of a package of the module, "." for the module's own.
func (p project) dir(pkg string) (string, bool) {
	if p.module == "" {
		return "", false
	}
	if pkg == p.module {
		return ".", true
	}
	return strings.CutPrefix(pkg, p.module+"/")
}

// rel is a path a program wrote as one of the project: from its root, with
// slashes. "" for a file outside it and for a name that did not come through
// whole. Both kinds of paths are read on every system: the string decides.
func (p project) rel(file string) string {
	file = slashes(file)
	if file == "" || len(file) > maxPath || strings.ContainsRune(file, utf8.RuneError) {
		return ""
	}
	switch first, _, _ := strings.Cut(file, "/"); first {
	case "$WORK", "$GOROOT", "$GOPATH", "_cgo_gotypes.go", "_testmain.go":
		return "" // the go command's own
	}
	got := ""
	switch {
	case isAbs(file):
		for _, root := range p.roots {
			if got = within(root, path.Clean(file)); got != "" {
				break
			}
		}
	case len(p.roots) > 0:
		got = within(p.roots[0], path.Join(p.roots[0], file))
	default:
		got = path.Clean(file)
	}
	if got == "." || got == ".." || strings.HasPrefix(got, "../") || isDrive(got) {
		return ""
	}
	return got
}

// within is full from root, "" when it is not under it. Folders of a drive
// letter are compared without regard to case, as Windows does.
func within(root, full string) string {
	if root == "/" {
		return strings.TrimPrefix(full, "/")
	}
	dirs, parts := strings.Split(root, "/"), strings.Split(full, "/")
	if len(parts) <= len(dirs) {
		return ""
	}
	fold := isDrive(root)
	for i, d := range dirs {
		if d != parts[i] && !(fold && strings.EqualFold(d, parts[i])) {
			return ""
		}
	}
	return strings.Join(parts[len(dirs):], "/")
}

func slashes(p string) string {
	return strings.TrimPrefix(strings.ReplaceAll(p, `\`, "/"), "//?/")
}

func isAbs(p string) bool {
	return strings.HasPrefix(p, "/") || isDrive(p) && len(p) > 2 && p[2] == '/'
}

func isDrive(p string) bool {
	return len(p) >= 2 && p[1] == ':' && (p[0]|0x20) >= 'a' && (p[0]|0x20) <= 'z'
}
