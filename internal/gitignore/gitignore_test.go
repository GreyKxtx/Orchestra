package gitignore

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The rules are git's, so git is the judge: every path below is asked of both.
func TestTree_AgreesWithGit(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git here")
	}
	root := t.TempDir()
	// Nothing of the machine's own git configuration takes part.
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL="+filepath.Join(root, "none"), "GIT_CONFIG_NOSYSTEM=1", "HOME="+root, "USERPROFILE="+root, "XDG_CONFIG_HOME="+root)
	run := func(stdin string, args ...string) string {
		cmd := exec.Command(git, append([]string{"-C", root}, args...)...)
		cmd.Env, cmd.Stdin = env, strings.NewReader(stdin)
		out, err := cmd.Output()
		if ee := (*exec.ExitError)(nil); err != nil && !(asExit(err, &ee) && ee.ExitCode() == 1) {
			t.Fatalf("git %v: %v", args, err)
		}
		return string(out)
	}
	run("", "init", "-q")
	for rel, content := range map[string]string{
		".gitignore":        "# comment\n*.log\n!keep.log\n/out\nbuild/\ndocs/**/*.pdf\n**/cache\na/**/z\n*.[oa]\nfile[!0-9].txt\nspace\\ \ntrail   \n\\#hash\n\\!bang\n",
		"sub/.gitignore":    "!deep.log\n/only-here\nnested/\r\n",
		"build2/.gitignore": "*\n!.gitignore\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{
		"a.log", "keep.log", "x/keep.log", "x/a.log", "out", "out/x", "cmd/out/main.go", "build/a", "x/build/a", "build.go",
		"docs/a.pdf", "docs/x/y/a.pdf", "a.pdf", "cache/x", "x/cache/y", "a/z", "a/b/c/z", "a/b/zz",
		"m.o", "m.a", "m.c", "file1.txt", "filex.txt", "trail", "#hash", "!bang", "hash",
		"sub/deep.log", "sub/other.log", "sub/only-here", "sub/x/only-here", "sub/nested/f", "only-here",
		"build2/x", "build2/.gitignore", "build2/d/e",
	}
	want := map[string]bool{}
	for _, p := range strings.Split(run(strings.Join(paths, "\x00")+"\x00", "check-ignore", "-z", "--stdin", "--no-index"), "\x00") {
		if p != "" {
			want[p] = true
		}
	}
	if len(want) == 0 {
		t.Fatal("git ignores none of these: the test measures nothing")
	}
	tree := Open(root)
	for _, p := range paths {
		if got := tree.Ignored(p, false); got != want[p] {
			t.Errorf("%s: ignored = %v, git says %v", p, got, want[p])
		}
	}
}

func asExit(err error, target **exec.ExitError) bool {
	ee, ok := err.(*exec.ExitError)
	*target = ee
	return ok
}

func TestTree_NoFilesIgnoreNothing(t *testing.T) {
	tree := Open(t.TempDir())
	if tree.Ignored("dist/app.js", false) || tree.Ignored("", true) || tree.Ignored("node_modules", true) {
		t.Error("a tree without .gitignore ignores something")
	}
}

// The rules may be asked of a tree whose ignore files are not on the disk yet.
func TestOpenOver_TakesTheFileItIsGiven(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".gitignore", "sub/.gitignore"} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte("*.old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree := OpenOver(root, func(rel string) ([]byte, bool) {
		switch rel {
		case ".gitignore":
			return []byte("*.new\n"), true
		case "sub/.gitignore":
			return nil, true // deleted
		}
		return nil, false
	})
	for path, want := range map[string]bool{"a.new": true, "a.old": false, "sub/b.new": true, "sub/b.old": false} {
		if got := tree.Ignored(path, false); got != want {
			t.Errorf("%s: ignored = %v, want %v", path, got, want)
		}
	}
}
