package exec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/execshell"
	"github.com/orchestra/orchestra/internal/subproc"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/protocol"
)

type outputCBKey struct{}

// WithOutputCallback returns a context that carries a chunk callback for exec.run streaming.
func WithOutputCallback(ctx context.Context, cb func(chunk string)) context.Context {
	return context.WithValue(ctx, outputCBKey{}, cb)
}

func outputCBFromCtx(ctx context.Context) func(string) {
	cb, _ := ctx.Value(outputCBKey{}).(func(string))
	return cb
}

// Run executes a command inside workspaceRoot with timeout and output limits.
func Run(parent context.Context, workspaceRoot string, defaultTimeout time.Duration, defaultOutputLimit int, req RunRequest) (*RunResponse, error) {
	cmdName := strings.TrimSpace(req.Command)
	if cmdName == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "command is empty", nil)
	}

	workdir := strings.TrimSpace(req.Workdir)
	absDir := workspaceRoot
	if workdir != "" {
		p, _, err := toolpath.ResolveWorkspacePath(workspaceRoot, workdir)
		if err != nil {
			return nil, err
		}
		absDir = p
	}
	if st, err := os.Stat(absDir); err != nil || !st.IsDir() {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "workdir does not exist", map[string]any{
			"workdir": workdir,
		})
	}

	timeout := defaultTimeout
	if req.TimeoutMS > 0 {
		timeout = time.Duration(req.TimeoutMS) * time.Millisecond
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if timeout > 10*time.Minute {
		timeout = 10 * time.Minute
	}

	limit := defaultOutputLimit
	if req.OutputLimitKB > 0 {
		limit = req.OutputLimitKB * 1024
	}
	if limit <= 0 {
		limit = 100 * 1024
	}

	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	start := time.Now()

	cmdName, argList, viaShell, shellErr := MaybeShellExec(cmdName, req.Args)
	if shellErr != nil {
		return nil, shellErr
	}

	cmd := exec.CommandContext(ctx, cmdName, argList...)
	cmd.Dir = absDir
	cmd.Env = commandEnv(req.Env)
	cmd.Stdin = nil
	keepShellLine(cmd, viaShell)

	streamCB := outputCBFromCtx(parent)
	lim := &outputLimiter{limit: limit}
	stdoutBuf := &limitedBuffer{lim: lim, cb: streamCB}
	stderrBuf := &limitedBuffer{lim: lim, cb: streamCB}

	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf
	tree := subproc.NewTree(cmd)
	err := tree.Run()
	if tree.LeftRunning() {
		stderrBuf.note("[orchestra] the command ended but a program it had started was still running and was stopped with it; " +
			"to keep a server running, start it with run_in_background\n")
	}
	dur := time.Since(start).Milliseconds()

	exitCode := 0
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, protocol.NewError(protocol.ExecTimeout, "command timed out", map[string]any{
				"command":   cmdName,
				"args":      req.Args,
				"workdir":   filepath.ToSlash(workdir),
				"timeoutMs": int(timeout.Milliseconds()),
				"stdout":    stdoutBuf.String(),
				"stderr":    stderrBuf.String(),
				"truncated": lim.truncated,
				"duration":  dur,
			})
		}

		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
		} else {
			return nil, protocol.NewError(protocol.ExecFailed, "failed to run command", map[string]any{
				"error":     err.Error(),
				"command":   cmdName,
				"args":      req.Args,
				"workdir":   filepath.ToSlash(workdir),
				"stdout":    stdoutBuf.String(),
				"stderr":    stderrBuf.String(),
				"truncated": lim.truncated,
				"duration":  dur,
			})
		}
	}

	return &RunResponse{
		ExitCode:   exitCode,
		Stdout:     stdoutBuf.String(),
		Stderr:     stderrBuf.String(),
		DurationMS: dur,
		Truncated:  lim.truncated,
	}, nil
}

// MaybeShellExec decides whether to dispatch the call through a shell.
func MaybeShellExec(cmdName string, args []string) (string, []string, bool, error) {
	needsShell := false
	for _, r := range cmdName {
		switch r {
		case ' ', '\t', '|', '&', ';', '<', '>', '(', ')', '*', '?', '`', '$', '"', '\'':
			needsShell = true
		}
		if needsShell {
			break
		}
	}
	if !needsShell {
		return cmdName, args, false, nil
	}
	if len(args) > 0 {
		return "", nil, true, protocol.NewError(protocol.InvalidLLMOutput,
			"command needs shell interpretation but `args` is non-empty; "+
				"put the whole shell expression in `command` and leave `args` empty "+
				"(splicing args into a shell line is unsafe)",
			map[string]any{"command": cmdName, "args": args})
	}
	// bash on Windows when Git Bash is there: the tool is called bash and the
	// model writes bash (internal/execshell).
	sh := execshell.Default()
	return sh.Path, sh.Args(cmdName), true, nil
}

type outputLimiter struct {
	mu        sync.Mutex
	limit     int
	used      int
	truncated bool
}

type limitedBuffer struct {
	lim *outputLimiter
	b   strings.Builder
	cb  func(string)
}

// note adds a line of the runner's own, whatever the output limit.
func (w *limitedBuffer) note(line string) {
	if s := w.b.String(); s != "" && !strings.HasSuffix(s, "\n") {
		w.b.WriteByte('\n')
	}
	w.b.WriteString(line)
}

func (w *limitedBuffer) Write(p []byte) (int, error) {
	if w == nil {
		return len(p), nil
	}
	if w.lim == nil {
		_, _ = w.b.Write(p)
		if w.cb != nil {
			w.cb(string(p))
		}
		return len(p), nil
	}

	w.lim.mu.Lock()
	remaining := w.lim.limit - w.lim.used
	take := len(p)
	if remaining <= 0 {
		w.lim.truncated = true
		w.lim.mu.Unlock()
		return len(p), nil
	}
	if take > remaining {
		take = remaining
		w.lim.truncated = true
	}
	w.lim.used += take
	w.lim.mu.Unlock()

	if take > 0 {
		chunk := string(p[:take])
		_, _ = w.b.WriteString(chunk)
		if w.cb != nil {
			w.cb(chunk)
		}
	}
	return len(p), nil
}

func (w *limitedBuffer) String() string {
	if w == nil {
		return ""
	}
	return w.b.String()
}

// commandEnv is env when the runner set one, else the core's environment
// without the variables that hold secrets.
func commandEnv(env []string) []string {
	if env != nil {
		return env
	}
	return execpolicy.ScrubEnv(os.Environ(), nil)
}
