package provision

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/git"
	"github.com/orchestra/orchestra/internal/gotool"
)

// CommandEnv is the environment of a language server that works in dir, and of
// what installs one. A server starts go and git by itself, with nobody asked:
// gopls has go stamp what it lists, go asks git for the stamp, and git runs
// what the project's own .git/config names. So go is told to leave the stamp
// out and git gets its safe settings. own is what the user set for the server
// (lsp.servers); a GOFLAGS there is taken as it is.
//
// When git cannot say which filters the project names, a program that runs git
// (runsGit) gets no environment, and any other gets what is known. A config
// git cannot read stops git itself, so it keeps nobody from starting.
func CommandEnv(ctx context.Context, dir string, own map[string]string, runsGit bool) ([]string, error) {
	env := os.Environ()
	ownFlags := false
	for name, value := range own {
		env = append(env, name+"="+value)
		ownFlags = ownFlags || sameName(name, "GOFLAGS")
	}
	if !ownFlags {
		env = append(env, "GOFLAGS="+strings.TrimSpace(userGoFlags(ctx)+" "+strings.Join(gotool.NoStamp(), " ")))
	}
	env, err := git.SafeEnvOver(ctx, dir, env)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && runsGit && !errors.Is(err, git.ErrConfigUnreadable) {
		return nil, fmt.Errorf("it runs git by itself, and could start programs the project's .git/config names: %w", err)
	}
	return env, nil
}

// RunsGit reports a language server that starts git by itself: gopls, through
// go. A server for Go under another name is taken for it.
func RunsGit(language string, command []string) bool {
	return strings.EqualFold(language, "go") ||
		len(command) > 0 && strings.HasPrefix(strings.ToLower(filepath.Base(command[0])), "gopls")
}

// userGoFlags is the GOFLAGS go would use: the variable, or what `go env -w`
// saved, which a variable of ours would otherwise hide.
func userGoFlags(ctx context.Context) string {
	if flags := os.Getenv("GOFLAGS"); flags != "" {
		return flags
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "env", "GOFLAGS")
	// Away from the project: its go.mod may ask for another toolchain.
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), "GO111MODULE=off", "GOTOOLCHAIN=local")
	out, err := cmd.Output()
	if err != nil {
		return "" // no go, so nothing of its to keep
	}
	return strings.TrimSpace(string(out))
}

func sameName(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
