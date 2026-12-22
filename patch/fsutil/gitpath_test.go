package fsutil

import "testing"

func TestIsGitPath(t *testing.T) {
	for path, want := range map[string]bool{
		".git": true, ".git/config": true, "a/b/.git/hooks/x": true, `a\.git\config`: true, "sub/.git": true,
		".GIT/config": true, ".git./config": true, ".git  /x": true, ".git. ./x": true, ".git::$INDEX_ALLOCATION/x": true,
		"GIT~1/config": true, ".g\u200cit/config": true,
		"": false, ".": false, ".gitignore": false, ".github/x": false, "git/config": false, "a.git/config": false,
		".gitmodules": false, "x/.git-keep": false, "...": false,
	} {
		if got := IsGitPath(path); got != want {
			t.Errorf("IsGitPath(%q) = %v, want %v", path, got, want)
		}
	}
}
