package fsutil

import "strings"

// IsGitPath reports whether a workspace-relative path is a repository's
// store, or inside one: any .git on the way, the file a worktree or a
// submodule has in its place included.
//
// What is written there runs: a hook at the next commit, core.fsmonitor from
// the config at the next `git status`. So nothing that edits the project's
// files writes under it; git itself does, when its command is allowed.
//
// The names the file system takes for .git count as .git: another case, a
// trailing dot or space, a stream (.git::$INDEX_ALLOCATION), the 8.3 name,
// and on HFS+ characters it ignores.
func IsGitPath(rel string) bool {
	for _, name := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if name = CanonicalName(name); name == ".git" || name == "git~1" {
			return true
		}
	}
	return false
}

// CanonicalName is the name a file system may take name for: lower case,
// without the stream, the trailing dots and spaces Windows drops, and the
// invisible characters HFS+ does.
func CanonicalName(name string) string {
	name, _, _ = strings.Cut(name, ":")
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 0x200c && r <= 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x206a && r <= 0x206f, r == 0xfeff:
			return -1
		}
		return r
	}, name)
	return strings.ToLower(strings.TrimRight(name, ". "))
}
