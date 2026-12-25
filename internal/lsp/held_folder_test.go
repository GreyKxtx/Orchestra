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
			if how == "silent" {
				startLSPHelper(dir)
				time.Sleep(time.Minute)
				os.Exit(0)
			}
			startLSPHelper(dir)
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
		case "shutdown":
			if how == "slow" { // never answers, and goes when its input ends
				continue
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

func startLSPHelper(dir string) {
	helper := exec.Command(os.Args[0], "-test.run=^TestHelperServer$")
	helper.Env = append(os.Environ(), "LSP_TEST_SERVER=helper")
	helper.Dir = dir
	if err := helper.Start(); err != nil {
		os.Exit(9)
	}
	if err := os.WriteFile(os.Getenv("LSP_TEST_PID"), []byte(strconv.Itoa(helper.Process.Pid)), 0o600); err != nil {
		os.Exit(9)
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
			if how == "crashes" { // what it left goes then, not at the next request
				if !gone(pid) {
					t.Error("the program is still there after the crash")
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

func gone(pid int) bool {
	for until := time.Now().Add(20 * time.Second); subproc.Alive(pid); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(until) {
			return false
		}
	}
	return true
}

func fakeServer(how, language, dir, pidFile string) lsp.LSPServerConfig {
	return lsp.LSPServerConfig{
		Language:   language,
		Command:    []string{os.Args[0], "-test.run=^TestHelperServer$"},
		Extensions: []string{"." + language},
		Env:        map[string]string{"LSP_TEST_SERVER": how, "LSP_TEST_DIR": dir, "LSP_TEST_PID": pidFile},
	}
}

// A server that does not answer keeps its start waiting for half a minute. The
// status is told meanwhile, and Close ends the start and the server.
func TestManager_AServerThatIsStartingIsNotWaitedFor(t *testing.T) {
	dir, pidFile := t.TempDir(), filepath.Join(t.TempDir(), "pid")
	m, _ := lsp.NewManager(dir, lsp.LSPConfig{Servers: []lsp.LSPServerConfig{fakeServer("silent", "fake", dir, pidFile)}})
	m.SetLazyStartForTest(false)
	go m.WarmupStart(context.Background())
	pid := 0
	for until := time.Now().Add(20 * time.Second); pid == 0; time.Sleep(10 * time.Millisecond) {
		raw, _ := os.ReadFile(pidFile)
		pid, _ = strconv.Atoi(string(raw))
		if time.Now().After(until) {
			t.Fatal("the server was not started")
		}
	}

	at := time.Now()
	if status := m.RuntimeStatus(); status != "idle" {
		t.Errorf("status %q", status)
	}
	if took := time.Since(at); took > 5*time.Second {
		t.Errorf("the status took %v", took)
	}
	at = time.Now()
	m.Close()
	if took := time.Since(at); took > 12*time.Second {
		t.Errorf("Close took %v", took)
	}
	if subproc.Alive(pid) {
		t.Error("a program the server started is still running")
	}
}

// Each of these takes three seconds, as it does not answer the farewell: one after
// another they would use up the limit of the whole. A busy computer takes seconds
// more to end a program.
func TestManager_ServersAreClosedSideBySide(t *testing.T) {
	dir, eager := t.TempDir(), false
	cfg := lsp.LSPConfig{LazyStart: &eager}
	for _, language := range []string{"a", "b", "c", "d", "e", "f"} {
		cfg.Servers = append(cfg.Servers, fakeServer("slow", language, dir, filepath.Join(t.TempDir(), "pid")))
	}
	m, errs := lsp.NewManager(dir, cfg)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	at := time.Now()
	m.Close()
	if took := time.Since(at); took > 14*time.Second {
		t.Errorf("Close took %v", took)
	}
}

// The test binary knows no -remote and would not start with it.
func TestStart_AGoServerGetsNoSharedDaemon(t *testing.T) {
	dir := t.TempDir()
	s := fakeServer("exits", "go", dir, filepath.Join(t.TempDir(), "pid"))
	c, err := lsp.Start(context.Background(), "go", append(s.Command, "-remote=auto", "-remote.debug", ":0"), s.Env, lsp.PathToURI(dir), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
}
