package provision

import (
	"context"
	"os"
	"os/exec"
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
func CommandEnv(ctx context.Context, dir string, own map[string]string) ([]string, error) {
	env := os.Environ()
	ownFlags := false
	for name, value := range own {
		env = append(env, name+"="+value)
		ownFlags = ownFlags || sameName(name, "GOFLAGS")
	}
	if !ownFlags {
		env = append(env, "GOFLAGS="+strings.TrimSpace(userGoFlags(ctx)+" "+strings.Join(gotool.NoStamp(), " ")))
	}
	return git.SafeEnvOver(ctx, dir, env)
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
