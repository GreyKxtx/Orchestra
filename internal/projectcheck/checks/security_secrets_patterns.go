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

// secretsHalves are the lines, in order, that have what may be the secret half
// of an AWS key: near are those of a value whose name says "secret", inLine
// those of one without a name, which says something only in the line of the id.
type secretsHalves struct{ near, inLine []int }

func secretsHalvesOf(found []secretscan.Match) (h secretsHalves) {
	for _, m := range found {
		switch {
		case !m.AWSSecret || !m.Random || m.Example:
		case strings.Contains(strings.ToLower(m.Name), "secret"):
			h.near = append(h.near, m.Line)
		case m.Name == "":
			h.inLine = append(h.inLine, m.Line)
		}
	}
	return h
}

func (h secretsHalves) beside(line int) bool {
	at, _ := slices.BinarySearch(h.near, line-secretsNear)
	_, here := slices.BinarySearch(h.inLine, line)
	return here || at < len(h.near) && h.near[at] <= line+secretsNear
}
