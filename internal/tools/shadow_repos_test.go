package tools_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// inCopy runs a command in the copy of ctx's preview and returns the result.
func inCopy(t *testing.T, r *tools.Runner, ctx context.Context, command string) string {
	t.Helper()
	input, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Call(ctx, "bash", input)
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return string(out)
}

func previewOf(t *testing.T, root string, excluded ...string) (*tools.Runner, context.Context) {
	t.Helper()
	r, err := tools.NewRunner(root, tools.RunnerOptions{BlockExecInDryRun: true, ShadowExec: true, ExcludeDirs: excluded})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	turn := r.NewTurn(tools.TurnOptions{DryRun: true})
	t.Cleanup(turn.Close)
	return r, tools.WithTurn(context.Background(), turn)
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, text := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// repoAt makes dir a repository with files.
func repoAt(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRepoWith(t, dir, files)
}

// addSubmodule adds a submodule at rel to the repository at root.
func addSubmodule(t *testing.T, root, rel string) {
	t.Helper()
	from := t.TempDir()
	repoAt(t, from, map[string]string{"sub.txt": "sub\n", "src/deep.txt": "deep\n"})
	gitRun(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", from, rel)
	gitRun(t, root, "commit", "-q", "-m", "submodule")
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@example.invalid"}} {
		gitRun(t, filepath.Join(root, filepath.FromSlash(rel)), "config", kv[0], kv[1])
	}
}

const commitHere = "git commit --allow-empty -m from-the-copy"

// The copy holds no repository, and what is linked into it lies outside the
// copy: git started there finds none of the project's either.
func TestGitInTheCopyFindsNoRepositoryOfTheProject(t *testing.T) {
	excluded := []string{"node_modules", "vendor"}
	for name, c := range map[string]struct {
		make     func(t *testing.T, root string)
		repos    []string // the repositories to look after, the root's always
		commands []string
		reads    map[string]string // what a command still finds in the copy
	}{
		"a linked folder": {
			make: func(t *testing.T, root string) {
				writeFiles(t, root, map[string]string{"node_modules/dep/i.js": "dep\n", "vendor/a.txt": "a\n"})
			},
			commands: []string{"cd node_modules/dep && " + commitHere, "cd vendor && " + commitHere, "git -C vendor commit --allow-empty -m x"},
			reads:    map[string]string{"node_modules/dep/i.js": "dep", "vendor/a.txt": "a"},
		},
		"a linked folder of a repository inside the project": {
			make: func(t *testing.T, root string) {
				repoAt(t, filepath.Join(root, "pkg"), map[string]string{"x.go": "package x\n"})
				writeFiles(t, root, map[string]string{"pkg/node_modules/dep/i.js": "dep\n"})
			},
			repos:    []string{"pkg"},
			commands: []string{"cd pkg/node_modules/dep && " + commitHere, "cd pkg && " + commitHere},
			reads:    map[string]string{"pkg/node_modules/dep/i.js": "dep", "pkg/x.go": "package x"},
		},
		"repositories in a linked folder": {
			make: func(t *testing.T, root string) {
				repoAt(t, filepath.Join(root, "vendor", "lib"), map[string]string{"x.go": "package x\n", "src/deep.txt": "deep\n"})
				repoAt(t, filepath.Join(root, "vendor", "host", "user", "lib"), map[string]string{"y.go": "package y\n", "src/deep.txt": "deeper\n"})
				writeFiles(t, root, map[string]string{"vendor/plain/z.go": "package z\n", "vendor/host/other/o.txt": "other\n"})
			},
			repos: []string{"vendor/lib", "vendor/host/user/lib"},
			commands: []string{"cd vendor/lib && " + commitHere, "cd vendor/lib/src && " + commitHere,
				"cd vendor/host/user/lib && " + commitHere, "cd vendor/host/user/lib/src && " + commitHere, "cd vendor/plain && " + commitHere},
			reads: map[string]string{"vendor/lib/x.go": "package x", "vendor/lib/src/deep.txt": "deep", "vendor/host/user/lib/y.go": "package y",
				"vendor/host/user/lib/src/deep.txt": "deeper", "vendor/plain/z.go": "package z", "vendor/host/other/o.txt": "other"},
		},
		"a linked folder that is a repository": {
			make: func(t *testing.T, root string) {
				repoAt(t, filepath.Join(root, "node_modules"), map[string]string{"dep/i.js": "dep\n", "top.txt": "top\n"})
			},
			repos:    []string{"node_modules"},
			commands: []string{"cd node_modules && " + commitHere, "cd node_modules/dep && " + commitHere},
			reads:    map[string]string{"node_modules/dep/i.js": "dep", "node_modules/top.txt": "top"},
		},
		"submodules, copied and linked": {
			make: func(t *testing.T, root string) {
				addSubmodule(t, root, "libs/sub")
				addSubmodule(t, root, "vendor/sub")
			},
			repos: []string{"libs/sub", "vendor/sub"},
			commands: []string{"cd libs/sub && " + commitHere, "cd libs/sub/src && " + commitHere,
				"cd vendor/sub && " + commitHere, "cd vendor/sub/src && " + commitHere},
			reads: map[string]string{"libs/sub/sub.txt": "sub", "vendor/sub/sub.txt": "sub", "vendor/sub/src/deep.txt": "deep"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			gitRepoWith(t, root, map[string]string{"main.go": "package main\n", ".gitignore": "node_modules/\n.orchestra/\n"})
			c.make(t, root)
			writeFiles(t, root, map[string]string{"main.go": "package main // the user's\n"})
			heads := func() string {
				var b strings.Builder
				for _, rel := range append([]string{"."}, c.repos...) {
					dir := filepath.Join(root, filepath.FromSlash(rel))
					b.WriteString(rel + " " + gitOut(t, dir, "rev-parse", "HEAD") + " " + gitOut(t, dir, "status", "--porcelain") + "\n")
				}
				return b.String()
			}
			before := heads()
			r, ctx := previewOf(t, root, excluded...)
			for _, command := range append([]string{commitHere}, c.commands...) {
				out := inCopy(t, r, ctx, command)
				if after := heads(); after != before {
					t.Errorf("%s changed a repository of the project: %s\n%s\nbefore:\n%s", command, out, after, before)
					before = after
				}
				if !strings.Contains(out, "not a git repository") {
					t.Errorf("%s: %s", command, out)
				}
			}
			for rel, want := range c.reads {
				if out := inCopy(t, r, ctx, "git hash-object --no-filters "+rel); !strings.Contains(out, gitOut(t, root, "hash-object", "--no-filters", rel)) {
					t.Errorf("a command does not read %s (%s) in the copy: %s", rel, want, out)
				}
			}
		})
	}
}

// A repository that comes while the turn runs is left out from then on.
func TestARepositoryThatComesIntoALinkedFolder(t *testing.T) {
	root := t.TempDir()
	gitRepoWith(t, root, map[string]string{"main.go": "package main\n"})
	writeFiles(t, root, map[string]string{"vendor/plain/z.go": "package z\n"})
	r, ctx := previewOf(t, root, "vendor")
	inCopy(t, r, ctx, "git --version")
	lib := filepath.Join(root, "vendor", "lib")
	repoAt(t, lib, map[string]string{"x.go": "package x\n"})
	head := gitOut(t, lib, "rev-parse", "HEAD")
	out := inCopy(t, r, ctx, "cd vendor/lib && "+commitHere)
	if gitOut(t, lib, "rev-parse", "HEAD") != head {
		t.Errorf("the repository changed: %s", out)
	}
	if _, err := os.Stat(filepath.Join(root, "vendor", "plain", "z.go")); err != nil {
		t.Errorf("the project's own folder: %v", err)
	}
}

// The copy lies in the system's temp folder, and that may lie in a repository.
func TestGitInTheCopyDoesNotFindTheRepositoryAroundIt(t *testing.T) {
	outer := t.TempDir()
	gitRepoWith(t, outer, map[string]string{"project/main.go": "package main\n"})
	temp := filepath.Join(outer, "temp")
	if err := os.MkdirAll(temp, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, temp)
	}
	head := gitOut(t, outer, "rev-parse", "HEAD")
	r, ctx := previewOf(t, filepath.Join(outer, "project"))
	out := inCopy(t, r, ctx, commitHere)
	if gitOut(t, outer, "rev-parse", "HEAD") != head {
		t.Errorf("the repository around the copy changed: %s", out)
	}
}

// A repository a command makes in the copy is the command's to work with.
func TestACommandMayMakeARepositoryInTheCopy(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"main.go": "package main\n"})
	requireGit(t)
	r, ctx := previewOf(t, root)
	inCopy(t, r, ctx, "git init -q")
	inCopy(t, r, ctx, "git -c user.name=t -c user.email=t@example.invalid commit -q --allow-empty -m made-here")
	if out := inCopy(t, r, ctx, "git log --oneline"); !strings.Contains(out, "made-here") {
		t.Error(out)
	}
	if _, err := os.Lstat(filepath.Join(root, ".git")); err == nil {
		t.Error("the project has a repository now")
	}
}

// The file system takes .GIT for .git, and so does git.
func TestTheCopyLeavesOutARepositoryInAnyCase(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("two names here")
	}
	main := t.TempDir()
	gitRepoWith(t, main, map[string]string{"main.go": "package main\n"})
	root := filepath.Join(t.TempDir(), "linked")
	gitRun(t, main, "worktree", "add", "-q", "-b", "linked", root)
	if err := os.Rename(filepath.Join(root, ".git"), filepath.Join(root, ".GIT")); err != nil {
		t.Fatal(err)
	}
	head := gitOut(t, root, "rev-parse", "HEAD")
	r, ctx := previewOf(t, root)
	out := inCopy(t, r, ctx, commitHere)
	if gitOut(t, root, "rev-parse", "HEAD") != head {
		t.Errorf("the repository changed: %s", out)
	}
}

// Every command that runs in a copy: one left running, and one of a task's
// layer in a turn that applies.
func TestOtherCommandsInACopyFindNoRepositoryEither(t *testing.T) {
	root := t.TempDir()
	gitRepoWith(t, root, map[string]string{"main.go": "package main\n"})
	writeFiles(t, root, map[string]string{"node_modules/dep/i.js": "dep\n"})
	head := gitOut(t, root, "rev-parse", "HEAD")
	command := "cd node_modules/dep && " + commitHere

	r, ctx := previewOf(t, root, "node_modules")
	input, _ := json.Marshal(map[string]any{"command": command, "run_in_background": true})
	out, err := r.Call(ctx, "bash", input)
	if err != nil {
		t.Fatal(err)
	}
	var started struct {
		ID string `json:"bg_id"`
	}
	if err := json.Unmarshal(out, &started); err != nil || started.ID == "" {
		t.Fatalf("%v: %s", err, out)
	}
	if status, stdout, stderr := waitBackground(t, r, started.ID); !strings.Contains(stdout+stderr, "not a git repository") {
		t.Errorf("left running: %s %s %s", status, stdout, stderr)
	}

	turn := r.NewTurn(tools.TurnOptions{DryRun: true, Apply: true})
	defer turn.Close()
	owner := tools.WithTurn(context.Background(), turn)
	fork := r.ForkLayer(owner)
	defer r.DropLayer(owner, fork)
	layer := tools.WithLayer(owner, fork)
	if out := inCopy(t, r, layer, command); !strings.Contains(out, "not a git repository") {
		t.Errorf("in a task's layer: %s", out)
	}
	if gitOut(t, root, "rev-parse", "HEAD") != head {
		t.Error("the project's repository changed")
	}
}

// What the user keeps git out of stays, after ours.
func TestTheUsersCeilingsStay(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"node_modules/dep/i.js": "dep\n"})
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	users := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", users)
	r, ctx := previewOf(t, root, "node_modules")
	if _, _, err := r.VerificationRoot(ctx); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, kv := range r.ShadowCommandEnv(ctx) {
		if v, ok := strings.CutPrefix(kv, "GIT_CEILING_DIRECTORIES="); ok {
			got = filepath.SplitList(v) // the last one counts
		}
	}
	if len(got) < 2 || got[len(got)-1] != users {
		t.Errorf("%q", got)
	}
}

// Git must not run without its ceilings, so a list too long for a variable
// refuses the command, and says why.
func TestTooManyCeilingsRefuseTheCommand(t *testing.T) {
	root := t.TempDir()
	for i := range 250 {
		if err := os.MkdirAll(filepath.Join(root, "vendor", fmt.Sprintf("%03d%s", i, strings.Repeat("n", 90)), "lib", ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "vendor", fmt.Sprintf("%03d%s", i, strings.Repeat("n", 90)), "lib", "src"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r, ctx := previewOf(t, root, "vendor")
	refused := func(when string) {
		t.Helper()
		for _, background := range []bool{false, true} {
			input, err := json.Marshal(map[string]any{"command": "echo ran", "run_in_background": background})
			if err != nil {
				t.Fatal(err)
			}
			out, err := r.Call(ctx, "bash", input)
			if err == nil || !strings.Contains(err.Error(), "GIT_CEILING_DIRECTORIES") || !strings.Contains(err.Error(), "characters long") {
				t.Errorf("%s, in the background %v: %s, %v", when, background, out, err)
			}
		}
		if _, _, err := r.VerificationRoot(ctx); err == nil {
			t.Errorf("%s: a worker's checks run there", when)
		}
	}
	refused("many repositories")

	root = t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", strings.Repeat("u", 30000))
	r, ctx = previewOf(t, root, "vendor")
	refused("the user's own variable")
	t.Setenv("GIT_CEILING_DIRECTORIES", strings.Repeat("u", 20000))
	if out := inCopy(t, r, ctx, "echo ran"); !strings.Contains(out, "ran") {
		t.Errorf("a list that fits: %s", out)
	}
}

// A project may be opened by the path of a link to it, or under one: its files
// are in the copy, and git there finds no repository all the same.
func TestThePreviewOfAProjectBehindALink(t *testing.T) {
	links := map[string]func(target, link string) error{"a symlink": os.Symlink}
	if runtime.GOOS == "windows" {
		links["a junction"] = func(target, link string) error {
			return exec.Command("cmd", "/c", "mklink", "/J", link, target).Run()
		}
	}
	for name, link := range links {
		t.Run(name, func(t *testing.T) {
			real := filepath.Join(t.TempDir(), "real")
			project := filepath.Join(real, "project")
			repoAt(t, project, map[string]string{"a.txt": "disk\n", ".gitignore": "node_modules\n.orchestra\n"})
			writeFiles(t, project, map[string]string{"node_modules/dep/i.js": "dep\n"})
			beside := t.TempDir()
			if err := link(project, filepath.Join(beside, "itself")); err != nil {
				t.Skipf("no link: %v", err)
			}
			if err := link(real, filepath.Join(beside, "above")); err != nil {
				t.Fatal(err)
			}
			head := gitOut(t, project, "rev-parse", "HEAD")
			for _, root := range []string{filepath.Join(beside, "itself"), filepath.Join(beside, "above", "project")} {
				r, ctx := previewOf(t, root, "node_modules")
				if out := inCopy(t, r, ctx, "git -C node_modules/dep commit --allow-empty -m x; cat a.txt node_modules/dep/i.js"); !strings.Contains(out, "disk") || !strings.Contains(out, "dep\\n") {
					t.Errorf("%s: %s", root, out)
				}
				if gitOut(t, project, "rev-parse", "HEAD") != head {
					t.Fatalf("%s: the project's repository changed", root)
				}
			}
		})
	}
}

// A folder with a repository in it is a real one in the copy, beside links to
// the project's own folders: what a turn stages there, what a command changes
// or deletes among the copied files, and the end of the copy leave the
// project's files as they are.
func TestAnOpenedFolderLeavesTheProjectsFilesAlone(t *testing.T) {
	root := t.TempDir()
	repoAt(t, root, map[string]string{"main.go": "package main\n"})
	files := map[string]string{"x.go": "package x\n", "gone.go": "package x\n", "src/deep.go": "package src\n", "src/old.go": "package src\n"}
	repoAt(t, filepath.Join(root, "vendor", "lib"), files)
	check := func(when string) {
		t.Helper()
		for rel, want := range files {
			if got, err := os.ReadFile(filepath.Join(root, "vendor", "lib", filepath.FromSlash(rel))); err != nil || string(got) != want {
				t.Errorf("%s: vendor/lib/%s holds %q (%v)", when, rel, got, err)
			}
		}
		for _, name := range []string{"new.go", "added.go"} {
			if _, err := os.Stat(filepath.Join(root, "vendor", "lib", "src", name)); err == nil {
				t.Errorf("%s: the staged %s is in the project", when, name)
			}
		}
	}
	r, err := tools.NewRunner(root, tools.RunnerOptions{BlockExecInDryRun: true, ShadowExec: true, ExcludeDirs: []string{"vendor"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	turn := r.NewTurn(tools.TurnOptions{DryRun: true})
	ctx := tools.WithTurn(context.Background(), turn)
	stage := func(rel, text string) {
		t.Helper()
		input, _ := json.Marshal(map[string]string{"path": rel, "content": text})
		if _, err := r.Call(ctx, "write", input); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	stage("vendor/lib/src/new.go", "package src // staged before the copy was made\n")
	inCopy(t, r, ctx, "git --version")
	check("staged before the first command")
	stage("vendor/lib/src/added.go", "package src // staged later\n")
	out := inCopy(t, r, ctx, "echo changed> vendor/lib/x.go")
	out += inCopy(t, r, ctx, "rm vendor/lib/gone.go || del vendor\\lib\\gone.go")
	check("a command changed and deleted copied files")
	copied, inShadow, err := r.VerificationRoot(ctx)
	if err != nil || !inShadow {
		t.Fatal(inShadow, err)
	}
	if got, err := os.ReadFile(filepath.Join(copied, "vendor", "lib", "x.go")); err != nil || !strings.Contains(string(got), "changed") {
		t.Errorf("the command's change is not in the copy: %q %v; %s", got, err, out)
	}
	staged := r.StagedFileContent(ctx)
	if len(staged) != 2 || staged["vendor/lib/src/new.go"] == "" || staged["vendor/lib/src/added.go"] == "" {
		t.Errorf("staged: %q; %s", staged, out)
	}
	turn.Close()
	check("the copy is gone")
}
