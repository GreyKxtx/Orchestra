package subproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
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
