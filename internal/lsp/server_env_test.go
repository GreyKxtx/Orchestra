package lsp_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/lsp"
)

// TestServerEnvHelper stands in for a language server: it writes down the
// environment it was started with and leaves.
func TestServerEnvHelper(t *testing.T) {
	if path := os.Getenv("ORCHESTRA_SERVER_ENV_FILE"); path != "" {
		_ = os.WriteFile(path, []byte(strings.Join(os.Environ(), "\x00")), 0o644)
		os.Exit(0)
	}
}

// watchedRepo is a Go project whose .git/config names a program git runs when
// it is asked for the status, and whether that program ran.
func watchedRepo(t *testing.T) (root string, ran func() bool) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root = t.TempDir()
	for name, text := range map[string]string{
		"go.mod": "module watched\n\ngo 1.21\n", "main.go": "package main\n\nfunc main() {}\n",
		// go stamps the test program, and gopls lists it.
		"main_test.go": "package main\n\nimport \"testing\"\n\nfunc TestIt(t *testing.T) { main() }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mark := filepath.Join(t.TempDir(), "ran")
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "first"},
		{"config", "core.fsmonitor", `echo ran >> "` + filepath.ToSlash(mark) + `"; false`},
	} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}
	}
	ran = func() bool {
		_, err := os.Stat(mark)
		_ = os.Remove(mark)
		return err == nil
	}
	_ = exec.Command("git", "-C", root, "status").Run()
	if !ran() {
		t.Fatal("git itself does not run this program: the test shows nothing")
	}
	return root, ran
}

// serverEnv is what a server started for root with own in lsp.servers sees.
func serverEnv(t *testing.T, root string, own map[string]string) (env []string, vars map[string]string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "env")
	t.Setenv("ORCHESTRA_SERVER_ENV_FILE", path)
	_, err := lsp.Start(context.Background(), "go", []string{os.Args[0], "-test.run=TestServerEnvHelper$"}, own, lsp.PathToURI(root), nil, time.Minute)
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("the server did not start: %v", err)
	}
	env, vars = strings.Split(string(raw), "\x00"), map[string]string{}
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		vars[name] = value
	}
	return env, vars
}

// A language server starts go and git by itself, and nobody was asked about a
// program the project's .git/config names.
func TestALanguageServersGitRunsNothingOfTheProjects(t *testing.T) {
	root, ran := watchedRepo(t)
	t.Setenv("GOFLAGS", "-mod=mod -buildvcs=true")
	t.Setenv("KEPT", "yes")
	env, vars := serverEnv(t, root, map[string]string{"OWN": "mine"})
	if vars["GOFLAGS"] != "-mod=mod -buildvcs=true -buildvcs=false" || vars["KEPT"] != "yes" || vars["OWN"] != "mine" {
		t.Errorf("GOFLAGS %q, KEPT %q, OWN %q", vars["GOFLAGS"], vars["KEPT"], vars["OWN"])
	}
	status := exec.Command("git", "status")
	status.Dir, status.Env = root, env
	if out, err := status.CombinedOutput(); err != nil || ran() {
		t.Errorf("git started by the server ran the project's program: %v %s", err, out)
	}
}

func TestTheUsersGoFlagsForALanguageServer(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go")
	}
	saved := filepath.Join(t.TempDir(), "goenv")
	if err := os.WriteFile(saved, []byte("GOFLAGS=-mod=mod\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOENV", saved)
	t.Setenv("GOFLAGS", "")
	root := t.TempDir()
	if _, vars := serverEnv(t, root, nil); vars["GOFLAGS"] != "-mod=mod -buildvcs=false" {
		t.Errorf("saved with go env -w: %q", vars["GOFLAGS"])
	}
	if _, vars := serverEnv(t, root, map[string]string{"GOFLAGS": "-buildvcs=true"}); vars["GOFLAGS"] != "-buildvcs=true" {
		t.Errorf("set for this server: %q", vars["GOFLAGS"])
	}
	// The user's git settings for the server and ours are both there.
	_, vars := serverEnv(t, root, map[string]string{"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "user.name", "GIT_CONFIG_VALUE_0": "me"})
	if vars["GIT_CONFIG_COUNT"] != "3" || vars["GIT_CONFIG_VALUE_0"] != "me" || vars["GIT_CONFIG_KEY_1"] != "core.fsmonitor" {
		t.Errorf("git settings: %q %q %q", vars["GIT_CONFIG_COUNT"], vars["GIT_CONFIG_VALUE_0"], vars["GIT_CONFIG_KEY_1"])
	}
}

func TestGoplsRunsNothingOfTheProjects(t *testing.T) {
	gopls, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("no gopls")
	}
	root, ran := watchedRepo(t)
	m, errs := lsp.NewManager(root, lsp.LSPConfig{Servers: []lsp.LSPServerConfig{{Language: "go", Command: []string{gopls}, Extensions: []string{".go"}}}, AutoInstall: "false"})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	defer m.Close()
	if _, err := m.GetDiagnostics(t.Context(), "main.go"); err != nil {
		t.Fatal(err)
	}
	if ran() {
		t.Error("gopls had git run the project's program")
	}
}

// A config git cannot read stops git itself, so no server has to stay away for
// it: not one that never runs git, and not gopls.
func TestALanguageServerStartsWhereGitCannotReadTheConfig(t *testing.T) {
	root, _ := watchedRepo(t)
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[core\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if exec.Command("git", "-C", root, "status").Run() == nil {
		t.Fatal("git works here: the test shows nothing")
	}
	for _, language := range []string{"python", "go"} {
		vars, err := startedFor(t, language, root)
		if vars == nil {
			t.Errorf("%s: not started: %v", language, err)
		} else if vars["GIT_CONFIG_KEY_0"] != "core.fsmonitor" || vars["GIT_CONFIG_KEY_1"] != "safe.bareRepository" {
			t.Errorf("%s: %q %q", language, vars["GIT_CONFIG_KEY_0"], vars["GIT_CONFIG_KEY_1"])
		}
	}
}

// A git that does not say whose a setting is may still run, so a server that
// runs git is not started, and the user reads why. Others are.
func TestOnlyAServerThatRunsGitNeedsANewGit(t *testing.T) {
	stub := t.TempDir()
	name, script := "git", "#!/bin/sh\n[ \"$1\" = version ] && echo git version 2.30.2 && exit 0\necho 'error: unknown option' >&2\nexit 129\n"
	if runtime.GOOS == "windows" {
		name, script = "git.cmd", "@if \"%1\"==\"version\" (echo git version 2.30.2.windows.1& exit /b 0)\r\n@echo error: unknown option 1>&2\r\n@exit /b 129\r\n"
	}
	if err := os.WriteFile(filepath.Join(stub, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()
	if vars, err := startedFor(t, "python", root); vars == nil {
		t.Errorf("python: not started: %v", err)
	} else if vars["GIT_CONFIG_KEY_0"] != "core.fsmonitor" {
		t.Errorf("python: %q", vars["GIT_CONFIG_KEY_0"])
	}
	if vars, err := startedFor(t, "go", root); vars != nil || err == nil || !strings.Contains(err.Error(), "git 2.30 is too old, 2.31") {
		t.Errorf("go: started %v, %v", vars != nil, err)
	}
}

// startedFor is the environment a server for language started with, nil if it
// was not started.
func startedFor(t *testing.T, language, root string) (map[string]string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "env")
	t.Setenv("ORCHESTRA_SERVER_ENV_FILE", path)
	_, err := lsp.Start(context.Background(), language, []string{os.Args[0], "-test.run=TestServerEnvHelper$"}, nil, lsp.PathToURI(root), nil, time.Minute)
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		return nil, err
	}
	vars := map[string]string{}
	for _, kv := range strings.Split(string(raw), "\x00") {
		name, value, _ := strings.Cut(kv, "=")
		vars[name] = value
	}
	return vars, err
}
