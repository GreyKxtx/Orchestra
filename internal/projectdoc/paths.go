package projectdoc

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// DeadPath is a path a topic names and the project does not have.
type DeadPath struct {
	Topic TopicID
	Path  string
}

var pathRe = regexp.MustCompile(`^[\w.-]+(/[\w.-]+)+/?$`)

// DeadPaths finds the paths in backticks that lead to nothing, or out of the
// project. It is a hint for the reader, not a reason to refuse a text.
func DeadPaths(root string, d Document) []DeadPath {
	var out []DeadPath
	for _, t := range Topics {
		var f fence
		for _, line := range strings.Split(d.Text(t.ID), "\n") {
			if f.step(line) {
				continue
			}
			for _, p := range codeSpans(line) {
				dead := DeadPath{t.ID, p}
				// "./..." is how Go names all packages, not a folder.
				if !pathRe.MatchString(p) || strings.Contains(p, "...") ||
					slices.Contains(out, dead) || pathExists(root, p) {
					continue
				}
				out = append(out, dead)
			}
		}
	}
	return out
}

func pathExists(root, p string) bool {
	abs, _, err := fsutil.ResolveInWorkspace(root, p)
	if err == nil {
		_, err = os.Stat(abs)
	}
	// What may not be looked at is there.
	return err == nil || errors.Is(err, fs.ErrPermission)
}

// codeSpans are the texts in backticks of one line, in order. A span ends at a
// run of as many backticks as opened it.
func codeSpans(line string) []string {
	var out []string
	for {
		start := strings.IndexByte(line, '`')
		if start < 0 {
			return out
		}
		line = line[start:]
		rest := strings.TrimLeft(line, "`")
		n := len(line) - len(rest)
		end := closingRun(rest, n)
		if end < 0 {
			line = rest
			continue
		}
		if s := strings.TrimSpace(rest[:end]); s != "" {
			out = append(out, s)
		}
		line = rest[end+n:]
	}
}

// closingRun is where the run of exactly n backticks starts in s, or -1.
func closingRun(s string, n int) int {
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		run := len(s[i:]) - len(strings.TrimLeft(s[i:], "`"))
		if run == n {
			return i
		}
		i += run
	}
	return -1
}
