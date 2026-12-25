package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIgnoredWhole(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		at := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = filepath.Join(root, dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	dirs := []string{"dist", "web/dist", "web/[x] y/dist", "kept/dist", "part/dist", "had/dist", "off/dist", "sub/dist", "holds/dist", "src", "self/.venv", "self/some", "self/index"}
	write(".gitignore", "dist/\n!kept/dist/\npart/dist/*\n!/part/dist\noff/\n")
	for _, d := range dirs {
		write(d+"/deep/f.js", "")
	}
	write("self/.venv/.gitignore", "*\n")
	write("self/some/.gitignore", "*\n!deep\n!f.js\n")
	write("self/index/.gitignore", "*\n")
	ask := func() map[string]bool {
		t.Helper()
		got, err := IgnoredWhole(t.Context(), root, dirs)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got, err := IgnoredWhole(t.Context(), root, dirs); err == nil {
		t.Errorf("without a repository: %v", got)
	}
	run("", "init", "-q")
	run("sub", "init", "-q")
	run("holds/dist/deep", "init", "-q")
	run("", "add", "-f", "had/dist/deep/f.js", "self/index/deep/f.js")
	want := map[string]bool{"dist": true, "web/dist": true, "web/[x] y/dist": true, "self/.venv": true}
	if got := ask(); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}

	// The index may have it under a name that differs in letter case alone.
	run("", "update-index", "--add", "--cacheinfo", "100644,e69de29bb2d1d6434b8b29ae775ad8c2e48c5391,web/Dist/x.js")
	delete(want, "web/dist")
	if got := ask(); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}

	// The project may be a folder of the repository.
	if got, err := IgnoredWhole(t.Context(), filepath.Join(root, "self"), []string{".venv", "some", "index"}); err != nil || !reflect.DeepEqual(got, map[string]bool{".venv": true}) {
		t.Errorf("%v, %v", got, err)
	}

	was := repositoryLook
	defer func() { repositoryLook = was }()
	repositoryLook = 1
	if got := ask(); len(got) != 0 {
		t.Errorf("not looked through: %v", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := IgnoredWhole(ctx, root, dirs); err == nil {
		t.Errorf("cancelled: %v", got)
	}
}
