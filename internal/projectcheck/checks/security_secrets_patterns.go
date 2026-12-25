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

// secretsNear is how many lines the two halves of a key stand apart at most,
// and how many bytes, with comments between them; secretsNearInLine is how many
// bytes when they are on one line. A bundle has all it is made of on a few.
const (
	secretsNear       = 5
	secretsNearBytes  = 2000
	secretsNearInLine = 200
)

// secretsHalves are the values, in order, that may be the secret half of an AWS
// key: near are those whose name says "secret", inLine these and those without
// a name, which say something only in the line of the id.
type secretsHalves struct{ near, inLine []secretscan.Match }

func secretsHalvesOf(found []secretscan.Match) (h secretsHalves) {
	for _, m := range found {
		if !m.AWSSecret || !m.Random || m.Example {
			continue
		}
		named := strings.Contains(strings.ToLower(m.Name), "secret")
		if named {
			h.near = append(h.near, m)
		}
		if named || m.Name == "" {
			h.inLine = append(h.inLine, m)
		}
	}
	return h
}

// beside reports whether the other half of id stands close to it.
func (h secretsHalves) beside(id secretscan.Match) bool {
	line := func(m secretscan.Match, line int) int { return m.Line - line }
	// The closest one on the lines before, and on those behind.
	at, _ := slices.BinarySearchFunc(h.near, id.Line, line)
	if at > 0 && h.near[at-1].Line >= id.Line-secretsNear && id.From-h.near[at-1].To <= secretsNearBytes {
		return true
	}
	at, _ = slices.BinarySearchFunc(h.near, id.Line+1, line)
	if at < len(h.near) && h.near[at].Line <= id.Line+secretsNear && h.near[at].From-id.To <= secretsNearBytes {
		return true
	}
	// On its own line the closest ones are its neighbours.
	at, _ = slices.BinarySearchFunc(h.inLine, id.From, func(m secretscan.Match, from int) int { return m.From - from })
	if at > 0 && h.inLine[at-1].Line == id.Line && id.From-h.inLine[at-1].To <= secretsNearInLine {
		return true
	}
	return at < len(h.inLine) && h.inLine[at].Line == id.Line && h.inLine[at].From-id.To <= secretsNearInLine
}
