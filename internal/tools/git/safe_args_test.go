package git

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	coregit "github.com/orchestra/orchestra/internal/git"
)

// has reports whether the settings come before the command, where git takes
// them, as "-c key=value".
func has(args []string, setting string) bool {
	for i, a := range args {
		if a == "-c" && i+1 < len(args) && args[i+1] == setting {
			return true
		}
		if !strings.HasPrefix(a, "-") && (i == 0 || args[i-1] != "-c") {
			return false // the command
		}
	}
	return false
}

// A repository's own config names programs git runs: a file system monitor at
// `git status`, an external diff, a text converter, a signature checker, a
// pager, hooks. The tools that only read are not gated, so they start none.
func TestReadCommandsRunNoProgramOfTheRepository(t *testing.T) {
	for _, cmd := range [][]string{{"status", "--short"}, {"log", "-n1"}, {"diff", "--cached"}, {"branch", "--list"}, {"ls-files", "-z"}} {
		args := coregit.ReadArgs(cmd...)
		for _, setting := range []string{"core.fsmonitor=false", "safe.bareRepository=explicit", "log.showSignature=false", "core.hooksPath=/dev/null"} {
			if !has(args, setting) {
				t.Errorf("git %s: no -c %s: %q", cmd[0], setting, args)
			}
		}
		at := slices.Index(args, cmd[0])
		for _, flag := range []string{"--no-pager", "--no-optional-locks"} {
			if i := slices.Index(args, flag); i < 0 || i > at {
				t.Errorf("git %s: %s is missing or after the command: %q", cmd[0], flag, args)
			}
		}
		shows := cmd[0] == "log" || cmd[0] == "diff"
		for _, flag := range []string{"--no-ext-diff", "--no-textconv"} {
			if i := slices.Index(args, flag); shows && i < at || !shows && i >= 0 {
				t.Errorf("git %s: %s: %q", cmd[0], flag, args)
			}
		}
		if rest := args[len(args)-len(cmd)+1:]; !slices.Equal(rest, cmd[1:]) {
			t.Errorf("git %s: its own arguments are %q", cmd[0], rest)
		}
	}
}

// A command that changes the repository is the user's to allow, and runs
// their hooks; only what git starts on its own account is off.
func TestChangingCommandsKeepTheUsersHooks(t *testing.T) {
	args := coregit.SafeArgs("commit", "-m", "x")
	if !has(args, "core.fsmonitor=false") || !has(args, "safe.bareRepository=explicit") {
		t.Errorf("%q", args)
	}
	if strings.Contains(strings.Join(args, " "), "hooksPath") {
		t.Errorf("the user's hooks are off: %q", args)
	}
}

// git takes the arguments as built.
func TestReadArgsAreGitsOwn(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	c := NewClient(root)
	if _, err := c.GitStatus(t.Context(), GitStatusRequest{}); err != nil {
		t.Error(err)
	}
	if out, err := c.GitLog(t.Context(), GitLogRequest{}); err != nil || !strings.Contains(out.Output, "first") {
		t.Errorf("%+v %v", out, err)
	}
	if _, err := c.GitDiff(t.Context(), GitDiffRequest{Ref: "HEAD"}); err != nil {
		t.Error(err)
	}
	if out, err := c.GitBranch(t.Context(), GitBranchRequest{}); err != nil || len(out.Branches) != 1 {
		t.Errorf("%+v %v", out, err)
	}
	if clean, _, err := coregit.IsClean(root); err != nil || !clean {
		t.Errorf("clean=%v %v", clean, err)
	}
}

// gh runs git itself and gets the settings through the environment, with what
// the user already passes there and the credentials gh needs.
func TestGHGetsTheSettingsAndKeepsTheEnvironment(t *testing.T) {
	t.Setenv("GH_TOKEN", "gh-token")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "user.name")
	t.Setenv("GIT_CONFIG_VALUE_0", "me")
	env, err := coregit.SafeEnv(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	last := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		last[k] = v
	}
	for k, want := range map[string]string{
		"GH_TOKEN": "gh-token", "GIT_CONFIG_COUNT": "3", "GIT_CONFIG_KEY_0": "user.name", "GIT_CONFIG_VALUE_0": "me",
		"GIT_CONFIG_KEY_1": "core.fsmonitor", "GIT_CONFIG_VALUE_1": "false",
		"GIT_CONFIG_KEY_2": "safe.bareRepository", "GIT_CONFIG_VALUE_2": "explicit",
	} {
		if last[k] != want {
			t.Errorf("%s = %q, want %q", k, last[k], want)
		}
	}
}
