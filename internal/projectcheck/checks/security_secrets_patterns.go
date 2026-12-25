package checks

import (
	"path"
	"slices"
	"strings"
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
