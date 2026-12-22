package exec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/execshell"
	"github.com/orchestra/orchestra/protocol"
)

// A command line whose shell starts a program of its own: the program writes a
// beat to a file and holds the shell's output open. What ends the command has to
// end the program too.
//
// The loop is a program of its own, not a part of the shell: Git Bash starts one
// outside our job object when the job lets it.
const beating = `bash -c 'for i in $(seq 600); do echo x >> beat; sleep 0.1; done'; echo end`

func needBash(t *testing.T) {
	t.Helper()
	if execshell.Default().Kind == execshell.KindCmd {
		t.Skip("needs a POSIX shell")
	}
}

func beats(root string) int64 {
	st, err := os.Stat(filepath.Join(root, "beat"))
	if err != nil {
		return 0
	}
	return st.Size()
}

func waitForBeat(t *testing.T, root string) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); beats(root) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the program the shell starts never ran")
		}
	}
}

func assertBeatStopped(t *testing.T, root string) {
	t.Helper()
	var last int64
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		last = beats(root)
		time.Sleep(700 * time.Millisecond)
		if beats(root) == last {
			return
		}
	}
	t.Fatal("the program the shell started outlived the command")
}

func inTime(t *testing.T, limit time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("still waiting after %s", limit)
	}
}

func TestRun_ATimeoutEndsWhatTheShellStarted(t *testing.T) {
	needBash(t)
	for name, ctx := range map[string]context.Context{
		"quiet":     context.Background(),
		"streaming": WithOutputCallback(context.Background(), func(string) {}),
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			var err error
			inTime(t, 20*time.Second, func() {
				_, err = Run(ctx, root, time.Minute, 1024, RunRequest{Command: beating, TimeoutMS: 2500})
			})
			var pe *protocol.Error
			if !errors.As(err, &pe) || pe.Code != protocol.ExecTimeout {
				t.Fatalf("want a timeout, got %v", err)
			}
			if beats(root) == 0 {
				t.Fatal("the program the shell starts never ran")
			}
			assertBeatStopped(t, root)
		})
	}
}

func TestRun_AStopEndsWhatTheShellStarted(t *testing.T) {
	needBash(t)
	root := t.TempDir()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	inTime(t, 25*time.Second, func() {
		go func() {
			for end := time.Now().Add(15 * time.Second); beats(root) == 0 && time.Now().Before(end); {
				time.Sleep(20 * time.Millisecond)
			}
			stop()
		}()
		_, _ = Run(ctx, root, time.Minute, 1024, RunRequest{Command: beating})
	})
	assertBeatStopped(t, root)
}

// "server &" at the end of a line: the shell is done, the server is not, and it
// holds the output. The command ends with the shell.
func TestRun_AProgramLeftInTheBackgroundDoesNotHoldTheCommand(t *testing.T) {
	needBash(t)
	root := t.TempDir()
	var resp *RunResponse
	var err error
	inTime(t, 20*time.Second, func() {
		resp, err = Run(context.Background(), root, time.Minute, 1024, RunRequest{
			Command: `(for i in $(seq 600); do echo x >> beat; sleep 0.1; done) & sleep 0.5; echo started`,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ExitCode != 0 || resp.Stdout != "started\n" {
		t.Fatalf("got exit %d, stdout %q", resp.ExitCode, resp.Stdout)
	}
	if !strings.Contains(resp.Stderr, "run_in_background") {
		t.Error("the answer does not say a program was left behind and ended")
	}
	assertBeatStopped(t, root)
}

func TestBashKill_EndsWhatTheShellStarted(t *testing.T) {
	needBash(t)
	for _, how := range []string{"kill", "stop all"} {
		t.Run(how, func(t *testing.T) {
			bg, root := newTestRegistry(t)
			resp, err := bg.SpawnBackground(context.Background(), BashBackgroundRequest{Command: beating, Workdir: root})
			if err != nil {
				t.Fatal(err)
			}
			waitForBeat(t, root)
			inTime(t, 8*time.Second, func() {
				if how == "kill" {
					_, err = bg.BashKill(BashKillRequest{BgID: resp.BgID})
				} else {
					bg.StopAll()
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			assertBeatStopped(t, root)
		})
	}
}

// In the background the server is the point: its shell being done ends nothing.
func TestBackground_AServerStartedWithAmpersandGoesOn(t *testing.T) {
	needBash(t)
	bg, root := newTestRegistry(t)
	resp, err := bg.SpawnBackground(context.Background(), BashBackgroundRequest{
		Command: `(for i in $(seq 600); do echo x >> beat; sleep 0.1; done) & echo started`, Workdir: root,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForBeat(t, root)
	time.Sleep(4 * time.Second) // longer than a foreground command waits for it
	before := beats(root)
	// A busy machine starts the loop's next sleep late.
	for deadline := time.Now().Add(15 * time.Second); beats(root) == before; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the server was ended with its shell")
		}
	}
	out, err := bg.BashOutput(BashOutputRequest{BgID: resp.BgID, Peek: true})
	if err != nil || out.Status != string(bgRunning) {
		t.Fatalf("status %+v, %v; want running", out, err)
	}
	if _, err := bg.BashKill(BashKillRequest{BgID: resp.BgID}); err != nil {
		t.Fatal(err)
	}
	assertBeatStopped(t, root)
}
