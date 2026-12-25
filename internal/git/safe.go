package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/subproc"
)

// A repository's own config names programs, and git starts some of them by
// itself: core.fsmonitor at `git status`, diff.external and textconv when it
// shows a diff, a clean or process filter when it compares a file with the
// index, gpg.program when log.showSignature is set, hooks when it refreshes the
// index, a remote's upload-pack when a partial clone lacks an object. A project
// unpacked with its .git, or a directory laid out as a bare repository, needed
// no more than being looked at.

// SafeArgs puts before a git command the settings that keep the repository
// from running a program nobody asked for. Hooks stay: what a commit or a
// push runs is part of the command the user allowed. So do its filters, which
// decide what is committed and checked out.
func SafeArgs(args ...string) []string {
	return append([]string{
		"-c", "core.fsmonitor=false",
		// A bare repository is used only when named: a folder of the project
		// laid out as one is not taken for the repository.
		"-c", "safe.bareRepository=explicit",
	}, args...)
}

// ReadArgs is SafeArgs for a command that only reads: no hooks, no locks
// taken on the way, no pager, no signature check, no diff program. The
// repository's filters have names only its config knows: ReadCommand turns
// those off.
func ReadArgs(args ...string) []string {
	out := SafeArgs(
		"-c", "core.hooksPath=/dev/null",
		"-c", "log.showSignature=false",
		"--no-pager", "--no-optional-locks",
	)
	if len(args) > 0 {
		var flags []string
		switch args[0] {
		case "diff":
			flags = []string{"--no-ext-diff", "--no-textconv", ignoreInSubmodules}
		case "log":
			flags = []string{"--no-ext-diff", "--no-textconv"}
		case "status":
			flags = []string{ignoreInSubmodules}
		}
		out = append(append(out, args[0]), flags...)
		args = args[1:]
	}
	return append(out, args...)
}

// ignoreInSubmodules has git compare a submodule by its commit alone. To see
// whether files in it changed, git runs itself there, by the submodule's own
// config and its filters.
const ignoreInSubmodules = "--ignore-submodules=dirty"

// ReadCommand is a git command in dir that only reads, and starts no program
// the repository there names. Every such command is made here.
func ReadCommand(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	off, err := repositoryFilters(ctx, dir)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "git", ReadArgs(args...)...)
	cmd.Dir = dir
	cmd.Env = append(withConfig(os.Environ(), off), noLazyFetch)
	return cmd, nil
}

// noLazyFetch keeps git from fetching an object a partial clone lacks: the
// fetch goes by the repository's remote.*.uploadpack and core.sshCommand. The
// command fails instead, and says so.
const noLazyFetch = "GIT_NO_LAZY_FETCH=1"

// SafeEnv is the environment for a program that runs git itself in dir (gh),
// with SafeArgs in it and the repository's filters off. Settings the user
// passes the same way stay.
func SafeEnv(ctx context.Context, dir string) ([]string, error) {
	return SafeEnvOver(ctx, dir, os.Environ())
}

// Why the repository's filters may be unknown: see SafeEnvOver.
var (
	// ErrConfigUnreadable: git cannot read its config in this folder. It reads
	// the same config before anything it does, so no git command works there.
	ErrConfigUnreadable = errors.New("git cannot read its config here")
	// ErrFiltersUnknown: git did not say, in time or at all, and may well run.
	ErrFiltersUnknown = errors.New("git did not say which settings are the project's own")
)

// SafeEnvOver is SafeEnv over an environment of the caller's. With
// ErrConfigUnreadable or ErrFiltersUnknown it still returns the environment,
// with every setting but those for the filters: whether that will do is the
// caller's to say.
func SafeEnvOver(ctx context.Context, dir string, env []string) ([]string, error) {
	off, err := repositoryFilters(ctx, dir)
	if errors.Is(err, exec.ErrNotFound) {
		err = nil
	}
	settings := append([]setting{
		{"core.fsmonitor", "false"},
		{"safe.bareRepository", "explicit"},
	}, off...)
	return append(withConfig(env, settings), noLazyFetch), err
}

type setting struct{ key, value string }

// withConfig adds settings to env the way git reads them there. "-c" would
// take a key with a "=" in it apart in the wrong place.
func withConfig(env []string, settings []setting) []string {
	if len(settings) == 0 {
		return env
	}
	n := 0
	for _, kv := range env {
		if count, ok := strings.CutPrefix(kv, "GIT_CONFIG_COUNT="); ok {
			n, _ = strconv.Atoi(count) // the last one counts
		}
	}
	for i, s := range settings {
		env = append(env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n+i, s.key),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n+i, s.value))
	}
	return append(env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", n+len(settings)))
}

// asked is a setting that goes with the question about the filters, the way all
// of them are passed. An answer without it is none: it comes from a git that
// does not take settings that way (before 2.31), or was cut short.
var asked = setting{"filter.orchestra-asked.known", "1"}

// filtersTimeout is how long git may take to answer. A variable so a test can
// lower it.
var filtersTimeout = 15 * time.Second

// repositoryFilters is the settings that undo what the repository at dir says
// about filters. It asks git, which knows the files its config includes, the
// one of a linked worktree, and whose each setting is; reading the config
// starts nothing.
func repositoryFilters(ctx context.Context, dir string) ([]setting, error) {
	ctx, cancel := context.WithTimeout(ctx, filtersTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", SafeArgs("--no-pager", "config", "--null", "--show-scope", "--get-regexp", `^filter\.`)...)
	cmd.Dir, cmd.Env = dir, withConfig(os.Environ(), []setting{asked})
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	tree := subproc.NewTree(cmd)
	tree.OnTerminal = true
	if err := tree.Run(); err != nil {
		if ctx.Err() != nil {
			// First: a git that was stopped has an exit code too.
			return nil, fmt.Errorf("%w: git config: %w", ErrFiltersUnknown, ctx.Err())
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && (exit.ExitCode() == 1 || exit.ExitCode() == 129) {
			// It found not even our setting, or does not know the question.
			return nil, noAnswer(ctx, dir)
		}
		why := ErrFiltersUnknown
		// 128 is git giving up, 3 its word for an invalid config.
		if errors.As(err, &exit) && (exit.ExitCode() == 128 || exit.ExitCode() == 3) {
			why = ErrConfigUnreadable
		}
		said, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n") // the usage follows
		return nil, fmt.Errorf("%w: git config: %w: %s", why, err, said)
	}
	if !strings.Contains("\x00"+out.String(), "\x00command\x00"+asked.key+"\n"+asked.value+"\x00") {
		return nil, noAnswer(ctx, dir)
	}
	return undoFilters(out.String()), nil
}

// noAnswer is ErrFiltersUnknown with the likely cause: git's age, or what the
// environment tells it.
func noAnswer(ctx context.Context, dir string) error {
	cmd := exec.CommandContext(ctx, "git", "version")
	cmd.Dir = dir
	out, _ := cmd.Output()
	var major, minor int
	if n, _ := fmt.Sscanf(string(out), "git version %d.%d", &major, &minor); n == 2 && (major < 2 || major == 2 && minor < 31) {
		return fmt.Errorf("%w: git %d.%d is too old, 2.31 or later is needed", ErrFiltersUnknown, major, minor)
	}
	return fmt.Errorf("%w: it did not take a setting given to it in the environment (are GIT_CONFIG or GIT_CONFIG_COUNT set there?)", ErrFiltersUnknown)
}

// undoFilters reads `git config --null --show-scope` and gives every filter
// setting the repository made the value the user's own config has for it, or
// none: an empty command is not run. A filter without its command must not be
// required, or git fails for the lack of it.
func undoFilters(config string) []setting {
	users := map[string]string{}
	var repos []string // keys the repository set, in the order they came
	seen := map[string]bool{}
	fields := strings.Split(config, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		key, value, _ := strings.Cut(fields[i+1], "\n")
		switch fields[i] {
		case "system", "global", "command":
			users[key] = value
		default:
			if !seen[key] {
				seen[key] = true
				repos = append(repos, key)
			}
		}
	}
	var out []setting
	for _, key := range repos {
		dot := strings.LastIndexByte(key, '.')
		switch key[dot+1:] {
		case "clean", "smudge", "process":
			value, own := users[key]
			out = append(out, setting{key, value})
			required := key[:dot] + ".required"
			if _, usersSays := users[required]; !own && !usersSays && !seen[required] {
				seen[required] = true
				out = append(out, setting{required, "false"})
			}
		case "required":
			value, own := users[key]
			if !own {
				value = "false"
			}
			out = append(out, setting{key, value})
		}
	}
	return out
}
