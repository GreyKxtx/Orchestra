package memory

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// importMacro matches "@import <path>", the same leading-boundary shape as
// skills' @refs/ macro (internal/skills/refs.go) so "email@import.com" can't
// false-positive.
var importMacro = regexp.MustCompile(`(^|[\s])@import\s+(\S+)`)

// maxImportDepth caps how many files an @import chain may pull in. A doc
// tree that needs more than three hops of indirection is a design problem
// the cap surfaces rather than one Orchestra should silently keep unwinding.
const maxImportDepth = 3

// expandImports replaces every "@import <path>" in content with the target
// file's own trimmed content, resolved relative to dir (the directory of
// the file content came from). A nested @import inside an imported file
// resolves relative to THAT file's own directory, so moving a doc subtree
// doesn't break the imports inside it.
//
// Nothing outside root is read, however the path gets there: an instruction
// file comes with the repository, and what it imports goes into the prompt.
// root is the project's root, not dir — a subfolder's file may import from
// anywhere in the project.
//
// A bad import — outside root, missing file, a cycle, or the depth cap —
// leaves that one "@import ..." line in place with a short inline error note,
// rather than discarding the whole file's content: one broken doc link should
// not take project instructions down with it. The note goes to the model, so
// it names no path of this computer.
func expandImports(content, dir, root string) string {
	return expandImportsWithin(content, dir, root, "the project")
}

// expandImportsWithin is expandImports for a root that the note about a path
// outside it calls boundary.
func expandImportsWithin(content, dir, root, boundary string) string {
	// Both absolute, or a relative root would refuse every import.
	absRoot, errRoot := filepath.Abs(root)
	absDir, errDir := filepath.Abs(dir)
	if errRoot != nil || errDir != nil {
		return content
	}
	return expandImportsDepth(content, absDir, absRoot, boundary, 0, nil)
}

func expandImportsDepth(content, dir, root, boundary string, depth int, stack []string) string {
	return importMacro.ReplaceAllStringFunc(content, func(match string) string {
		sm := importMacro.FindStringSubmatch(match)
		prefix, rel := sm[1], sm[2]

		abs, _, err := fsutil.ResolveInWorkspace(root, filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return match + " (import error: outside " + boundary + ")"
		}
		for _, prev := range stack {
			if prev == abs {
				return match + " (import error: cycle importing " + rel + ")"
			}
		}
		if depth+1 > maxImportDepth {
			return match + " (import error: max depth exceeded)"
		}
		data, err := os.ReadFile(abs)
		if errors.Is(err, fs.ErrNotExist) {
			return match + " (import error: file not found)"
		}
		if err != nil {
			return match + " (import error: cannot read the file)"
		}
		expanded := expandImportsDepth(strings.TrimSpace(string(data)), filepath.Dir(abs), root, boundary, depth+1, append(stack, abs))
		return prefix + expanded
	})
}
