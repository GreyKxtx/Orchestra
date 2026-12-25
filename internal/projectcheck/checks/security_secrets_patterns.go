package checks

import (
	"path"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/secretscan"
)

// The forms of keys are secretscan's. What is added here are the places where
// a value beside the name of a secret says nothing.

var (
	secretsDocuments = []string{".md", ".mdx", ".markdown", ".rst", ".adoc"}
	secretsShowcases = []string{"doc", "docs", "documentation", "example", "examples", "sample", "samples"}
)

// secretsShown reports a file that shows how something is used. The passwords
// and tokens in it are made up nearly always, however random they look. A key
// of a known form is one there too.
func secretsShown(file string) bool {
	file = strings.ToLower(file)
	if slices.Contains(secretsDocuments, path.Ext(file)) {
		return true
	}
	return slices.ContainsFunc(strings.Split(path.Dir(file), "/"), func(dir string) bool { return slices.Contains(secretsShowcases, dir) })
}

// secretsNear is how many lines the two halves of a key stand apart at most.
const secretsNear = 5

// secretsHalves are the lines, in order, of the values that may be the secret
// half of a key: long random ones whose name says "secret".
func secretsHalves(found []secretscan.Match) (lines []int) {
	for _, m := range found {
		if m.Random && !m.Example && strings.Contains(strings.ToLower(m.Name), "secret") {
			lines = append(lines, m.Line)
		}
	}
	return lines
}

func secretsBeside(lines []int, line int) bool {
	at, _ := slices.BinarySearch(lines, line-secretsNear)
	return at < len(lines) && lines[at] <= line+secretsNear
}
