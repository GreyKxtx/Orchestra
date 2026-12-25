package tasks

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// go asks git about the repository to stamp a program it builds, and git reads
// the project's own .git/config for that. A verification builds to see whether
// the code compiles, so it starts no git, nor does the
// language server it asks. Our own questions, about the filters and
// for its version, are not of those.
func TestAWorkersVerificationStartsNoGit(t *testing.T) {
	root := stagedModule(t).WorkspaceRoot()
	for rel, text := range map[string]string{
		"cmd/main.go":      "package main\n\nfunc main() {}\n",
		"cmd/main_test.go": "package main\n\nimport \"testing\"\n\nfunc TestMain_(t *testing.T) { main() }\n",
		".git/HEAD":        "ref: refs/heads/main\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stub := t.TempDir()
	called := filepath.Join(stub, "called")
	name, script := "git", "#!/bin/sh\ncase \"$*\" in *filter*|version) exit 1;; esac\necho \"$@\" >> '"+called+"'\n"
	if runtime.GOOS == "windows" {
		name, script = "git.cmd", "@echo %* | findstr filter >nul && exit /b 1\r\n@if \"%*\"==\"version\" exit /b 1\r\n@echo %* >> \""+called+"\"\r\n"
	}
	if err := os.WriteFile(filepath.Join(stub, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))

	for where, opts := range map[string]tools.RunnerOptions{
		"the project":              {},
		"a preview without a copy": {DryRun: true, BlockExecInDryRun: true},
		"a preview's copy":         {DryRun: true, BlockExecInDryRun: true, ShadowExec: true},
	} {
		r, err := tools.NewRunner(root, opts)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Close() })
		report := VerifyWorkerOutcome(t.Context(), r, []string{"cmd/main.go"}, WorkerVerifyOptions{AffectedTests: true, AllowExec: true})
		for _, name := range []string{"go_build", "go_test"} {
			if c, ok := findCheck(report, name); !ok || c.Skip || !c.OK {
				t.Errorf("%s: %s: %+v", where, name, report.Checks)
			}
		}
		if args, err := os.ReadFile(called); err == nil {
			t.Errorf("%s: git was called: %s", where, args)
			_ = os.Remove(called)
		}
	}
}
