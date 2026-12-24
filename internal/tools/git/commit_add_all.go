package git

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	coregit "github.com/orchestra/orchestra/internal/git"
	"github.com/orchestra/orchestra/protocol"
)

// addAllExceptOrchestraArtifacts is git.commit's add: ["."]. A bare `git add .`
// stages whatever the project's .gitignore does not exclude, and the rule that
// keeps Orchestra's own secrets file, run logs and CKG database out of history
// lives in the block `orchestra init` writes there. In a project init never ran
// in, the model's commit put .orchestra/ckg.db, .orchestra/llm_log.jsonl and
// .orchestra.local.yml into history.
//
// So the same rule set is applied here regardless of .gitignore:
//
//  1. tracked changes — `git add -u` (ignore rules never apply to tracked files;
//     a file the user chose to track stays their choice);
//  2. untracked files that neither the user's own ignore sources
//     (--exclude-standard: .gitignore, info/exclude, core.excludesFile) nor
//     coregit.OrchestraIgnorePatterns exclude.
//
// The patterns go in through --exclude-from rather than -x because -x does not
// honour negation, and the knowledge files init keeps tracked are negations.
func (c *Client) addAllExceptOrchestraArtifacts(ctx context.Context, locks *indexLocks) error {
	if stderr, code, err := c.changeIndex(ctx, locks, "add", "-u", "--", "."); err != nil || code != 0 {
		if err != nil {
			return err
		}
		return protocol.NewError(protocol.ExecFailed, gitFailureMessage("git add", stderr),
			map[string]any{"stderr": stderr, "exit": code})
	}

	paths, err := c.untracked(ctx, ".")
	if err != nil {
		return err
	}
	return c.gitOnPaths(ctx, locks, []string{"add"}, paths)
}

// untracked is the files under the pathspecs that git does not know, without
// those the user's ignore sources or OrchestraIgnorePatterns exclude.
func (c *Client) untracked(ctx context.Context, specs ...string) ([]string, error) {
	prefix, stderr, code, err := c.readGit(ctx, 15*time.Second, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, protocol.NewError(protocol.ExecFailed, gitFailureMessage("git rev-parse", stderr), nil)
	}

	// Only ignore patterns go into this file — no project content — and it is
	// removed before returning.
	excl, err := os.CreateTemp("", "orchestra-commit-exclude-*")
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "cannot prepare commit exclusions: "+err.Error(), nil)
	}
	exclPath := excl.Name()
	defer os.Remove(exclPath)
	_, werr := excl.WriteString(coregit.AnchorIgnorePatterns(coregit.OrchestraIgnorePatterns, strings.TrimSpace(prefix)))
	cerr := excl.Close()
	if werr != nil || cerr != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "cannot prepare commit exclusions", nil)
	}

	var paths []string
	err = inChunks(specs, func(specs []string) error {
		args := []string{"ls-files", "-z", "--others", "--exclude-standard", "--exclude-from=" + exclPath, "--"}
		listed, err := c.listGit(ctx, append(args, specs...)...)
		paths = append(paths, listed...)
		return err
	})
	return paths, err
}

// gitOnPaths runs a command that changes the index on each of the files.
func (c *Client) gitOnPaths(ctx context.Context, locks *indexLocks, command, paths []string) error {
	specs := make([]string, len(paths))
	for i, p := range paths {
		specs[i] = literal(p)
	}
	return inChunks(specs, func(specs []string) error {
		args := append(append(slices.Clone(command), "--"), specs...)
		if stderr, code, err := c.changeIndex(ctx, locks, args...); err != nil || code != 0 {
			if err != nil {
				return err
			}
			return protocol.NewError(protocol.ExecFailed, gitFailureMessage("git "+command[0], stderr),
				map[string]any{"stderr": stderr, "exit": code})
		}
		return nil
	})
}

// changeIndex runs one git command that writes the index and takes its lock
// away if it is ended.
func (c *Client) changeIndex(ctx context.Context, locks *indexLocks, args ...string) (stderr string, exitCode int, err error) {
	err = locks.during(ctx, func(ctx context.Context) (err error) {
		_, stderr, exitCode, err = c.runGit(ctx, 30*time.Second, args...)
		return err
	})
	return stderr, exitCode, err
}

const literalMagic = ":(literal)"

// literal keeps a file named like a glob from matching others.
func literal(path string) string { return literalMagic + path }

// inChunks calls do with a part of the list at a time, so a large tree cannot
// exceed the Windows command-line limit (32 767 characters).
func inChunks(specs []string, do func([]string) error) error {
	const maxChunk = 8000
	for len(specs) > 0 {
		size, n := 0, 0
		for n < len(specs) && (n == 0 || size+len(specs[n])+2 < maxChunk) {
			size += len(specs[n]) + 2
			n++
		}
		if err := do(specs[:n]); err != nil {
			return err
		}
		specs = specs[n:]
	}
	return nil
}
