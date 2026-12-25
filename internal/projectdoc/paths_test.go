package projectdoc

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t testing.TB, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDeadPaths_FindsOnlyPathsThatAreGone(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "internal/core/core.go", "package core\n")
	d := Parse([]byte("## Architecture\n\n" +
		"- `internal/core/core.go`, `internal/core/`, `internal/gone`, again `internal/gone`\n" +
		"- plain internal/other, `go test ./...`, `./...`, `core.go`, `../outside/x`\n" +
		"```\n`internal/shown`\n```\n\n" +
		"## Code rules\n\nSee ``docs/old.md``.\n\n# Other\n\n`not/a/topic`\n"))
	want := []DeadPath{
		{TopicArchitecture, "internal/gone"},
		{TopicArchitecture, "../outside/x"},
		{TopicRules, "docs/old.md"},
	}
	if got := DeadPaths(root, d); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}
