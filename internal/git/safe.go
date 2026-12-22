package git

import (
	"fmt"
	"os"
	"strconv"
)

// A repository's own config names programs, and git starts some of them by
// itself: core.fsmonitor at `git status`, diff.external and textconv when it
// shows a diff, gpg.program when log.showSignature is set, hooks when it
// refreshes the index. A project unpacked with its .git, or a directory laid
// out as a bare repository, needed no more than being looked at.

// SafeArgs puts before a git command the settings that keep the repository
// from running a program nobody asked for. Hooks stay: what a commit or a
// push runs is part of the command the user allowed.
func SafeArgs(args ...string) []string {
	return append([]string{
		"-c", "core.fsmonitor=false",
		// A bare repository is used only when named: a folder of the project
		// laid out as one is not taken for the repository.
		"-c", "safe.bareRepository=explicit",
	}, args...)
}

// ReadArgs is SafeArgs for a command that only reads: no hooks, no locks
// taken on the way, no pager, no signature check, no diff program.
func ReadArgs(args ...string) []string {
	out := SafeArgs(
		"-c", "core.hooksPath=/dev/null",
		"-c", "log.showSignature=false",
		"--no-pager", "--no-optional-locks",
	)
	if len(args) > 0 && (args[0] == "diff" || args[0] == "log") {
		out = append(out, args[0], "--no-ext-diff", "--no-textconv")
		args = args[1:]
	}
	return append(out, args...)
}

// SafeEnv is the environment with SafeArgs in it, for a program that runs git
// itself (gh). Settings the user passes the same way stay.
func SafeEnv() []string {
	n, _ := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT"))
	return append(os.Environ(),
		fmt.Sprintf("GIT_CONFIG_COUNT=%d", n+2),
		fmt.Sprintf("GIT_CONFIG_KEY_%d=core.fsmonitor", n), fmt.Sprintf("GIT_CONFIG_VALUE_%d=false", n),
		fmt.Sprintf("GIT_CONFIG_KEY_%d=safe.bareRepository", n+1), fmt.Sprintf("GIT_CONFIG_VALUE_%d=explicit", n+1),
	)
}
