// Package toolpath resolves workspace-relative paths with traversal checks.
package toolpath

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
)

// ResolveWorkspacePath resolves a relative path within workspace with realpath-based security checks.
// Returns absolute path, relative path (with forward slashes), and error.
func ResolveWorkspacePath(workspaceRoot, p string) (abs string, relSlash string, _ error) {
	abs, relSlash, _, err := resolve(workspaceRoot, p)
	return abs, relSlash, err
}

// ResolveForWrite is ResolveWorkspacePath for a path the tools are about to
// change: it refuses a repository's store too (fsutil.IsGitPath), by its name
// or through a link.
func ResolveForWrite(workspaceRoot, p string) (abs string, relSlash string, _ error) {
	abs, relSlash, real, err := resolve(workspaceRoot, p)
	if err != nil {
		return "", "", err
	}
	if fsutil.IsGitPath(relSlash) || fsutil.IsGitPath(real) {
		return "", "", protocol.NewError(protocol.InvalidParams,
			"refusing "+relSlash+": it is git's own store, and what is written there runs with the next git command. "+
				"Use git (the git tools, or bash) for what you need, or ask the user",
			map[string]any{"path": p, "reason": "git directory"})
	}
	return abs, relSlash, nil
}

// RealRel is the workspace-relative path of the file p leads to: through
// links, and with the short names of Windows spelled out.
func RealRel(workspaceRoot, p string) (string, error) {
	_, _, real, err := resolve(workspaceRoot, p)
	return real, err
}

// resolve checks p and returns, beside its absolute and relative form, the
// relative path of the file it really leads to.
func resolve(workspaceRoot, p string) (abs, relSlash, realSlash string, _ error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", "", "", protocol.NewError(protocol.InvalidLLMOutput, "path is empty", nil)
	}

	if filepath.IsAbs(p) {
		abs = filepath.Clean(p)
	} else {
		abs = filepath.Clean(filepath.Join(workspaceRoot, filepath.FromSlash(p)))
	}

	rel, err := filepath.Rel(workspaceRoot, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", "", "", protocol.NewError(protocol.PathTraversal, "path escapes workspace", map[string]any{
			"path": p,
		})
	}

	rootAbs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to get absolute workspace root: %w", err)
	}
	rootReal := rootAbs
	if rp, err := fsutil.RealPath(rootAbs); err == nil {
		rootReal = rp
	}

	absAbs, err := filepath.Abs(abs)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to get absolute path: %w", err)
	}

	real, err := realTarget(absAbs)
	if err != nil {
		return "", "", "", protocol.NewError(protocol.PathTraversal, "cannot resolve path (symlink/junction)", map[string]any{
			"path":  p,
			"error": err.Error(),
		})
	}
	if !IsWithinRoot(rootReal, real) {
		return "", "", "", protocol.NewError(protocol.PathTraversal, "path escapes workspace (via symlink/junction)", map[string]any{
			"path":           p,
			"abs_path":       absAbs,
			"real_path":      real,
			"workspace":      rootAbs,
			"workspace_real": rootReal,
		})
	}

	// By the absolute path, which Windows gives without the dots and spaces at
	// the end of a name: "a.txt." is a.txt, and one file has one name here.
	if r, err := filepath.Rel(rootAbs, absAbs); err == nil {
		rel = r
	}
	relSlash = filepath.ToSlash(rel)
	if realSlash = relSlash; len(real) >= len(rootReal) {
		realSlash = strings.TrimPrefix(filepath.ToSlash(real[len(rootReal):]), "/")
	}
	if IsCredentialFile(relSlash) || IsCredentialFile(realSlash) {
		return "", "", "", protocol.NewError(protocol.InvalidParams,
			"refusing "+relSlash+": it holds this project's credentials, and tools never read or write it",
			map[string]any{"path": p, "reason": "credential file"})
	}
	return absAbs, relSlash, realSlash, nil
}

// realTarget is abs with its links resolved. Of a path that does not exist
// yet, those of the part that does.
func realTarget(abs string) (string, error) {
	rest := ""
	for dir := abs; ; {
		real, err := fsutil.RealPath(dir)
		if err == nil {
			return filepath.Join(real, rest), nil
		}
		// A file in the middle of the path is as good as a missing one: what
		// is under it does not exist.
		parent := filepath.Dir(dir)
		if !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) || parent == dir {
			return "", err
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
	}
}

// IsCredentialFile reports whether a workspace-relative path names a file
// whose whole content is secrets: the provider keys in .orchestra.env, and
// whatever the user kept out of the shared config in .orchestra.local.yml.
//
// Tools resolve paths here before reading, writing or diffing them, so this
// is the one place that keeps a model from putting the project's keys into
// its next prompt — and a run on a free provider from handing them to a
// service that trains on what it is sent. Every name the file system takes
// for the file counts (fsutil.CanonicalName).
func IsCredentialFile(relSlash string) bool {
	return slices.Contains(credentialFiles, fsutil.CanonicalName(path.Base(relSlash)))
}

// CredentialFiles are the names IsCredentialFile knows, for a program that
// walks the tree on its own and has to be told what to leave out (ripgrep).
func CredentialFiles() []string { return slices.Clone(credentialFiles) }

var credentialFiles = []string{".orchestra.env", ".orchestra.local.yml"}

// IsWithinRoot checks if targetAbs is within rootAbs using realpath comparison.
func IsWithinRoot(rootAbs, targetAbs string) bool {
	r := filepath.Clean(rootAbs)
	t := filepath.Clean(targetAbs)

	if runtime.GOOS == "windows" {
		r = strings.TrimPrefix(r, `\\?\`)
		t = strings.TrimPrefix(t, `\\?\`)
		r = strings.ToLower(r)
		t = strings.ToLower(t)
	}

	if r == t {
		return true
	}

	sep := string(os.PathSeparator)
	if !strings.HasSuffix(r, sep) {
		r += sep
	}
	return strings.HasPrefix(t, r)
}

// SamePath compares two paths for equality (case-insensitive on Windows).
func SamePath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
