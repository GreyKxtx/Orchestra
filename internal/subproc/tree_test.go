package subproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The test binary plays the command: "parent" starts "child", which holds the
// output it inherited, and exits with 3.
func TestMain(m *testing.M) {
	switch os.Getenv("SUBPROC_TEST_ROLE") {
	case "parent":
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "SUBPROC_TEST_ROLE=child")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			fmt.Println(err)
			os.Exit(9)
		}
		fmt.Println("parent out")
		fmt.Fprintln(os.Stderr, "parent err")
		os.Exit(3)
	case "leaver":
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "SUBPROC_TEST_ROLE=chatty")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(9)
		}
		os.Exit(0)
	case "chatty":
		for range 80 {
			fmt.Println("x")
			f, err := os.OpenFile(os.Getenv("SUBPROC_TEST_BEAT"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err == nil {
				_, _ = f.WriteString("x")
				_ = f.Close()
			}
			time.Sleep(100 * time.Millisecond)
		}
		os.Exit(0)
	case "owner":
		if err := NewTree(role(context.Background(), "beating")).Start(); err != nil {
			os.Exit(9)
		}
		time.Sleep(time.Minute)
		os.Exit(0)
	case "beating":
		for range 600 {
			f, err := os.OpenFile(os.Getenv("SUBPROC_TEST_BEAT"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err == nil {
				_, _ = f.WriteString("x")
				_ = f.Close()
			}
			time.Sleep(100 * time.Millisecond)
		}
		os.Exit(0)
	case "child":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func role(ctx context.Context, name string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "SUBPROC_TEST_ROLE="+name)
	return cmd
}

func TestTree_TheExitCodeIsTheCommandsOwn(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		var out bytes.Buffer
		cmd := role(context.Background(), "parent")
		cmd.Stdout, cmd.Stderr = &out, &out
		tree := NewTree(cmd)
		tree.OnTerminal = terminal
		start := time.Now()
		err := tree.Run()
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 3 {
			t.Errorf("terminal=%v: got %v, want exit 3", terminal, err)
		}
		if took := time.Since(start); took > 20*time.Second {
			t.Errorf("terminal=%v: waited %s for what the command left behind", terminal, took)
		}
		if !tree.LeftRunning() {
			t.Errorf("terminal=%v: a program was left running and nobody says so", terminal)
		}
		if s := out.String(); !strings.Contains(s, "parent out") || !strings.Contains(s, "parent err") {
			t.Errorf("terminal=%v: output %q", terminal, s)
		}
	}
}

// A git commit is made, and the server its hook started is the user's own.
func TestTree_KeepLeft(t *testing.T) {
	for _, keep := range []bool{false, true} {
		beat := filepath.Join(t.TempDir(), "beat")
		var out bytes.Buffer
		cmd := role(context.Background(), "leaver")
		cmd.Env = append(cmd.Env, "SUBPROC_TEST_BEAT="+beat)
		cmd.Stdout, cmd.Stderr = &out, &out
		tree := NewTree(cmd)
		tree.KeepLeft = keep
		if err := tree.Run(); err != nil {
			t.Fatal(err)
		}
		if !tree.LeftRunning() {
			t.Error("a program was left running and nobody says so")
		}
		size := func() int64 {
			st, err := os.Stat(beat)
			if err != nil {
				t.Fatal(err)
			}
			return st.Size()
		}
		time.Sleep(300 * time.Millisecond)
		wrote, before := out.Len(), size()
		time.Sleep(time.Second)
		if on := size() != before; on != keep {
			t.Errorf("KeepLeft=%v: goes on: %v", keep, on)
		}
		if out.Len() != wrote {
			t.Error("the output grew after Wait")
		}
	}
}

func TestTree_AContextThatIsOverEndsTheCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	out, err := NewTree(role(ctx, "child")).CombinedOutput()
	if err == nil {
		t.Fatalf("no error; output %q", out)
	}
	if took := time.Since(start); took > 15*time.Second {
		t.Errorf("took %s", took)
	}
}

func TestTree_ACommandThatCannotStart(t *testing.T) {
	var out bytes.Buffer
	cmd := exec.Command("no-such-program-anywhere")
	cmd.Stdout = &out
	if err := NewTree(cmd).Run(); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

// The core is killed (the desktop app does that, and so does a crash): a dev
// server it had started must not go on without anybody to stop it. Only Windows
// ties the two together; elsewhere it takes a core that ends in order.
func TestTree_TheCommandEndsWithAKilledCore(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows' job objects")
	}
	beat := filepath.Join(t.TempDir(), "beat")
	size := func() int64 {
		st, err := os.Stat(beat)
		if err != nil {
			return 0
		}
		return st.Size()
	}
	owner := role(context.Background(), "owner")
	owner.Env = append(owner.Env, "SUBPROC_TEST_BEAT="+beat)
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Process.Kill(); _ = owner.Wait() }()
	for end := time.Now().Add(20 * time.Second); size() == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the command never ran")
		}
	}
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = owner.Wait()
	time.Sleep(300 * time.Millisecond)
	before := size()
	time.Sleep(800 * time.Millisecond)
	if size() != before {
		t.Fatal("the command outlived the process that ran it")
	}
}

func TestGroup_CloseEndsWhatTheServerLeftRunning(t *testing.T) {
	beat := filepath.Join(t.TempDir(), "beat")
	cmd := role(context.Background(), "leaver") // over at once; what it started is not
	cmd.Env = append(cmd.Env, "SUBPROC_TEST_BEAT="+beat)
	g, err := StartGroup(cmd)
	if err != nil {
		t.Fatal(err)
	}
	size := func() int64 {
		info, err := os.Stat(beat)
		if err != nil {
			return 0
		}
		return info.Size()
	}
	for until := time.Now().Add(20 * time.Second); size() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("the program did not start")
		}
	}
	g.Close(20 * time.Second)
	at := size()
	time.Sleep(400 * time.Millisecond) // it wrote every 100
	if now := size(); now != at {
		t.Errorf("it is still writing after Close: %d, then %d", at, now)
	}
}

func TestGroup_CloseEndsAServerThatDoesNotGo(t *testing.T) {
	cmd := role(context.Background(), "child")
	g, err := StartGroup(cmd)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	g.Close(50 * time.Millisecond)
	if took := time.Since(at); took > 50*time.Millisecond+2*endFor+5*time.Second {
		t.Errorf("Close took %v", took)
	}
	if Alive(cmd.Process.Pid) {
		t.Error("the server is still running")
	}
	g.Close(time.Minute) // nothing left to wait for
}
