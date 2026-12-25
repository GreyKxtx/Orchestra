package lsp_test

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/lsp"
	"github.com/orchestra/orchestra/internal/subproc"
)

// The test binary plays a language server that runs a program in the project's
// folder, as gopls runs "go list", and does not end it when it goes itself.
func TestHelperServer(t *testing.T) {
	how, dir := os.Getenv("LSP_TEST_SERVER"), os.Getenv("LSP_TEST_DIR")
	switch how {
	case "":
		t.Skip("run by the tests below")
	case "helper":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	in := bufio.NewReader(os.Stdin)
	for {
		raw, err := lsp.ReadMessage(in)
		if err != nil {
			os.Exit(0)
		}
		var msg struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
		}
		_ = json.Unmarshal(raw, &msg)
		answer := map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{}}
		switch msg.Method {
		case "initialize":
			helper := exec.Command(os.Args[0], "-test.run=^TestHelperServer$")
			helper.Env = append(os.Environ(), "LSP_TEST_SERVER=helper")
			helper.Dir = dir
			if err := helper.Start(); err != nil {
				os.Exit(9)
			}
			if err := os.WriteFile(os.Getenv("LSP_TEST_PID"), []byte(strconv.Itoa(helper.Process.Pid)), 0o600); err != nil {
				os.Exit(9)
			}
			if how == "refuses" {
				delete(answer, "result")
				answer["error"] = map[string]any{"code": -32603, "message": "no"}
			}
		case "initialized":
			if how == "crashes" {
				os.Exit(1)
			}
			if how == "deaf" { // reads nothing more
				time.Sleep(time.Minute)
				os.Exit(0)
			}
		case "exit":
			os.Exit(0)
		}
		if msg.ID != nil {
			b, _ := json.Marshal(answer)
			_ = lsp.WriteMessage(os.Stdout, b)
		}
	}
}

// A folder that a program still runs in cannot be deleted or renamed on Windows:
// once the manager is closed, nothing a server started may be there any more.
func TestManager_CloseLeavesNoProgramOfAServerInTheFolder(t *testing.T) {
	for _, how := range []string{"exits", "crashes", "refuses"} {
		t.Run(how, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "project")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			pidFile := filepath.Join(t.TempDir(), "pid")
			eager := false
			m, errs := lsp.NewManager(dir, lsp.LSPConfig{LazyStart: &eager, Servers: []lsp.LSPServerConfig{{
				Language:   "fake",
				Command:    []string{os.Args[0], "-test.run=^TestHelperServer$"},
				Extensions: []string{".fake"},
				Env:        map[string]string{"LSP_TEST_SERVER": how, "LSP_TEST_DIR": dir, "LSP_TEST_PID": pidFile},
			}}})
			raw, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatalf("the server started no program: %v %v", err, errs)
			}
			pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
			t.Cleanup(func() {
				if p, err := os.FindProcess(pid); err == nil && subproc.Alive(pid) {
					_ = p.Kill()
					_, _ = p.Wait()
				}
			})
			if refused := len(errs) > 0; refused != (how == "refuses") {
				t.Fatalf("start: %v", errs)
			}
			for until := time.Now().Add(20 * time.Second); how == "crashes" && m.RuntimeStatus() == "active"; time.Sleep(5 * time.Millisecond) {
				if time.Now().After(until) {
					t.Fatal("the server is not seen to be gone")
				}
			}

			at := time.Now()
			m.Close()
			if took := time.Since(at); took > 15*time.Second {
				t.Errorf("Close took %v", took)
			}
			if subproc.Alive(pid) {
				t.Error("a program the server started is still running")
			}
			if err := os.Remove(dir); err != nil { // once: a second try would hide a late end
				t.Error(err)
			}
		})
	}
}

// A write to a server that reads nothing any more waits for as long as the
// server is there. Close must not wait for the write.
func TestClient_CloseEndsAServerThatDoesNotRead(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(t.TempDir(), "pid")
	c, err := lsp.Start(context.Background(), "fake", []string{os.Args[0], "-test.run=^TestHelperServer$"},
		map[string]string{"LSP_TEST_SERVER": "deaf", "LSP_TEST_DIR": dir, "LSP_TEST_PID": pidFile},
		lsp.PathToURI(dir), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() {
		written <- c.DidOpen(context.Background(), "file:///big.fake", "fake", strings.Repeat("x", 8<<20))
	}()
	select {
	case err := <-written:
		t.Fatalf("the write did not wait: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	closed := make(chan struct{})
	go func() { _ = c.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(15 * time.Second):
		t.Fatal("Close waits for a server that does not read")
	}
	select {
	case err := <-written:
		if err == nil {
			t.Error("the write went through")
		}
	case <-time.After(5 * time.Second):
		t.Error("the write still waits")
	}
}
