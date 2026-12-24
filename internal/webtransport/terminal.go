package webtransport

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	pty "github.com/aymanbagabas/go-pty"
	"github.com/coder/websocket"
)

// Terminal input is never routed through the agent or its tool channel.
// Binary frames carry raw PTY bytes. Only resize messages use text frames.
func serveTerminal(parent context.Context, w http.ResponseWriter, r *http.Request, root string, disconnected <-chan struct{}) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	terminal, err := pty.New()
	if err != nil {
		_ = ws.Close(websocket.StatusInternalError, "terminal unavailable")
		return
	}
	defer terminal.Close()
	_ = terminal.Resize(100, 24)
	var shell *pty.Cmd
	if runtime.GOOS == "windows" {
		exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		shell = terminal.Command(exe, "-NoLogo", "-NoProfile")
	} else {
		exe := os.Getenv("SHELL")
		if !filepath.IsAbs(exe) {
			exe = "/bin/sh"
		}
		shell = terminal.Command(exe, "-i")
		shell.Env = append(os.Environ(), "TERM=xterm-256color")
	}
	shell.Dir = root
	if err = shell.Start(); err != nil {
		_ = ws.Close(websocket.StatusInternalError, "shell failed to start")
		return
	}
	exited := make(chan struct{})
	go func() { _ = shell.Wait(); close(exited) }()
	go func() {
		defer cancel()
		buf := make([]byte, 16384)
		for {
			n, err := terminal.Read(buf)
			if n > 0 && ctx.Err() == nil {
				deadline, stop := context.WithTimeout(ctx, 10*time.Second)
				e := ws.Write(deadline, websocket.MessageBinary, buf[:n])
				stop()
				if e != nil {
					cancel()
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer cancel()
		for {
			kind, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				if _, err = terminal.Write(data); err != nil {
					return
				}
			} else {
				var size struct{ Cols, Rows int }
				if json.Unmarshal(data, &size) == nil && size.Cols >= 2 && size.Cols <= 500 && size.Rows >= 1 && size.Rows <= 250 {
					_ = terminal.Resize(size.Cols, size.Rows)
				}
			}
		}
	}()
	select {
	case <-disconnected:
	case <-ctx.Done():
	case <-exited:
	}
	cancel()
	_ = shell.Process.Kill()
	<-exited
}
