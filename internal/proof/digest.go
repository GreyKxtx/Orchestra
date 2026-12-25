package proof

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// View is the code a proof speaks of: the disk with the edits that wait for a
// decision over it, so that accepting them changes nothing here. Paths are from
// the root, with /.
type View interface {
	// Files are the files of the project that its owner keeps: without what git
	// ignores and what the settings exclude.
	Files(ctx context.Context) ([]string, error)
	// Hash names the content of a file; fs.ErrNotExist when it is gone.
	Hash(ctx context.Context, path string) (string, error)
	// Read is the content of a file; fs.ErrNotExist when there is none.
	Read(ctx context.Context, path string) ([]byte, error)
}

// Code is the part of a project a claim rests on, as it was at one moment.
type Code struct {
	files map[string]string // path → what names its content
	// missing is what the claim speaks of and the project does not have. With
	// it nothing can be proven, and nothing would ever make the proof stale.
	missing []string
}

// Digest names the code; empty when it could not hold a proof. No file at all is
// no code either: it would read as unchanged for ever.
func (c Code) Digest() string {
	if len(c.files) == 0 || len(c.missing) > 0 {
		return ""
	}
	parts := []string{"code"}
	for _, path := range sortedKeys(c.files) {
		parts = append(parts, path, c.files[path])
	}
	return digestOf(parts...)
}

// Changed names the files that differ between two moments, sorted.
func Changed(before, after Code) []string {
	var out []string
	for path, hash := range before.files {
		if now, ok := after.files[path]; !ok || now != hash {
			out = append(out, path)
		}
	}
	for path := range after.files {
		if _, ok := before.files[path]; !ok {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// CodeDigest names the code the claim rests on. It is empty, with no error,
// when the claim speaks of what is not there: a quote that is gone or no longer
// the only one, a scope or a project without a file. An error means the code could not be
// read whole, and nothing is known.
func CodeDigest(ctx context.Context, v View, c Claim) (string, error) {
	code, err := Measure(ctx, v, c)
	if err != nil {
		return "", err
	}
	return code.Digest(), nil
}

// Measure takes the code the claim rests on: for a place in the code the quote
// alone, wherever in its file it stands, for the rest every file of the project
// or of the scope, without its texts. Measured before a run and after it, it
// tells which files changed meanwhile (Record.Measured).
func Measure(ctx context.Context, v View, c Claim) (Code, error) {
	if c.Kind == Place {
		return measurePlace(ctx, v, c)
	}
	files, err := v.Files(ctx)
	if err != nil {
		return Code{}, fmt.Errorf("the project's code: %w", err)
	}
	code := Code{files: map[string]string{}}
	met := make([]bool, len(c.Scope))
	for _, path := range files {
		if err := ctx.Err(); err != nil {
			return Code{}, err
		}
		if isRecord(path) || isBackup(path) || isText(path) || !inScope(path, c.Scope, met) {
			continue
		}
		hash, err := v.Hash(ctx, path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // gone since it was listed
		}
		if err != nil {
			return Code{}, fmt.Errorf("the project's code: %w", err)
		}
		code.files[path] = hash
	}
	for i, s := range c.Scope {
		if !met[i] {
			code.missing = append(code.missing, s)
		}
	}
	return code, nil
}

// inScope reports whether path is one of the scope's files or in one of its
// folders, and marks which of them have a file. No scope is the whole project.
func inScope(path string, scope []string, met []bool) bool {
	in := len(scope) == 0
	for i, s := range scope {
		if path == s || strings.HasPrefix(path, s+"/") {
			met[i], in = true, true
		}
	}
	return in
}

func measurePlace(ctx context.Context, v View, c Claim) (Code, error) {
	data, err := v.Read(ctx, c.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Code{}, fmt.Errorf("the place in the code: %w", err)
	}
	// Line endings are the checkout's, not the code's.
	quote := unixLines(c.Quote)
	if !occursOnce(unixLines(string(data)), quote) {
		return Code{missing: []string{c.Path}}, nil
	}
	return Code{files: map[string]string{c.Path: digestOf("quote", quote)}}, nil
}

func unixLines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// occursOnce: two that overlap are two.
func occursOnce(text, quote string) bool {
	i := strings.Index(text, quote)
	return quote != "" && i >= 0 && !strings.Contains(text[i+1:], quote)
}
