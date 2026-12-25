package mcp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/subproc"
)

// startHelper has the fake server start a program in its folder that it does not
// end when it goes itself; the program may hold the server's output.
func startHelper(holds bool) {
	helper := exec.Command(os.Args[0])
	helper.Env = append(os.Environ(), "ORCH_TEST_MCP_HELPER=run")
	if holds {
		helper.Stdout, helper.Stderr = os.Stdout, os.Stderr
	}
	if err := helper.Start(); err != nil {
		os.Exit(9)
	}
	if err := os.WriteFile(os.Getenv("ORCH_TEST_MCP_PID"), []byte(strconv.Itoa(helper.Process.Pid)), 0o600); err != nil {
		os.Exit(9)
	}
}

// Once a server is closed, has crashed or did not start, nothing it started is
// there any more, and the folder is free (on Windows a program holds the one it
// runs in). Nobody waits longer than the limits say.
func TestClient_NothingOfAServerIsLeft(t *testing.T) {
	for _, helper := range []string{"quiet", "holds the output"} {
		for _, how := range []string{"closed", "crashed", "not started"} {
			t.Run(how+", "+helper, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "project")
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				pidFile := filepath.Join(t.TempDir(), "pid")
				env := map[string]string{"ORCH_TEST_MCP_SERVER": "1", "ORCH_TEST_MCP_HELPER": helper, "ORCH_TEST_MCP_PID": pidFile}
				if how == "not started" {
					env["ORCH_TEST_MCP_SAYS"] = "no key"
				}
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				if how == "not started" && helper == "holds the output" {
					// The end of the server is not to be seen while the output is held.
					cancel()
					ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
				}
				defer cancel()

				at := time.Now()
				type started struct {
					c   *Client
					err error
				}
				starts := make(chan started, 1)
				go func() {
					c, err := Start(ctx, "x", []string{os.Args[0]}, env, StartOptions{WorkDir: dir})
					starts <- started{c, err}
				}()
				var s started
				select {
				case s = <-starts:
				case <-time.After(30 * time.Second):
				}
				raw, err := os.ReadFile(pidFile)
				if err != nil {
					t.Fatalf("the server started no program: %v %v", err, s.err)
				}
				pid, _ := strconv.Atoi(string(raw))
				end := func() {
					if p, err := os.FindProcess(pid); err == nil && subproc.Alive(pid) {
						_ = p.Kill()
						_, _ = p.Wait()
					}
				}
				t.Cleanup(end)

				switch how {
				case "not started":
					if s.err == nil || !strings.Contains(s.err.Error(), "it printed: ") {
						t.Fatalf("start: %v after %v", s.err, time.Since(at))
					}
				case "crashed":
					if s.err != nil {
						t.Fatal(s.err)
					}
					callCtx, cancel := context.WithTimeout(context.Background(), time.Second)
					defer cancel()
					_, _ = s.c.Call(callCtx, "exit", []byte("{}"))
					if helper == "quiet" {
						// By itself: nobody has to ask for the server again.
						for until := time.Now().Add(20 * time.Second); subproc.Alive(pid) && time.Now().Before(until); {
							time.Sleep(10 * time.Millisecond)
						}
						if subproc.Alive(pid) {
							t.Error("the program is still there after the crash")
						}
					}
					fallthrough
				case "closed":
					if s.err != nil {
						t.Fatal(s.err)
					}
					closed := make(chan error, 1)
					go func() { closed <- s.c.Close() }()
					select {
					case <-closed:
					case <-time.After(15 * time.Second):
						t.Fatal("Close waits for a program the server started")
					}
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
}

func TestClient_CloseSaysHowTheServerEnded(t *testing.T) {
	for code, want := range map[string]string{"0": "", "3": "exit status 3"} {
		c, err := Start(context.Background(), "x", []string{os.Args[0]},
			map[string]string{"ORCH_TEST_MCP_SERVER": "1", "ORCH_TEST_MCP_EXIT": code})
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			said := ""
			if err := c.Close(); err != nil {
				said = err.Error()
			}
			if said != want {
				t.Errorf("exit %s: %q, want %q", code, said, want)
			}
		}
	}
}
