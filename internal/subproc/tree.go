package subproc

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"reflect"
	"sync"
	"time"
)

// leftFor is how long a program the command left behind may go on holding the
// command's output once the command itself is done.
const leftFor = 3 * time.Second

// Tree is a command with everything it starts. Ending a shell does not end the
// server or the test run it started, and those hold the shell's output open, so
// waiting for the command waited for them: a timeout or a stop had no effect. A
// Tree ends whole, and its Wait returns when the command is over.
//
// Set the command up, make the Tree, then use the Tree's Start, Wait and Run in
// place of the command's. A command made with a context ends with it.
type Tree struct {
	// Background is a command that goes on for as long as anything it started
	// holds its output ("server &"), until it is killed.
	Background bool
	// OnTerminal is a command that may ask its user on the terminal (ssh its
	// passphrase). A process group of its own could not, so off Windows only the
	// command itself is ended, and it is left to end what it started.
	OnTerminal bool
	// KeepLeft is a command whose success is the end of it: a program it left
	// running then goes on, and what it still writes is read and dropped.
	KeepLeft bool

	cmd   *exec.Cmd
	group group

	out     []*os.File // our ends of the output pipes
	copied  chan struct{}
	gate    *gate
	killed  chan struct{}
	killOne sync.Once
	left    bool
}

// NewTree is cmd, not started yet, with everything it is going to start.
func NewTree(cmd *exec.Cmd) *Tree {
	return &Tree{cmd: cmd, gate: &gate{}, killed: make(chan struct{})}
}

// Run starts the command and waits for it.
func (t *Tree) Run() error {
	if err := t.Start(); err != nil {
		return err
	}
	return t.Wait()
}

// CombinedOutput runs the command and returns what it wrote.
func (t *Tree) CombinedOutput() ([]byte, error) {
	var out bytes.Buffer
	t.cmd.Stdout, t.cmd.Stderr = &out, &out
	err := t.Run()
	return out.Bytes(), err
}

// Start starts the command.
func (t *Tree) Start() error {
	if !t.OnTerminal {
		SetProcessGroup(t.cmd)
	}
	if t.cmd.Cancel != nil { // made with a context
		t.cmd.Cancel = func() error { t.Kill(); return nil }
	}
	// Bounds what os/exec waits for itself: a command that outlives the kill,
	// and its reading of our stdin.
	t.cmd.WaitDelay = leftFor

	theirs, copies, err := t.pipes()
	if err == nil {
		err = t.cmd.Start()
	}
	for _, f := range theirs {
		_ = f.Close()
	}
	if err != nil {
		for _, f := range t.out {
			_ = f.Close()
		}
		return err
	}
	t.group.started(t.cmd)
	select {
	case <-t.killed: // before there was a group to end
		t.group.kill(t.cmd)
	default:
	}

	t.copied = make(chan struct{})
	var wg sync.WaitGroup
	for _, c := range copies {
		wg.Go(c)
	}
	go func() { wg.Wait(); close(t.copied) }()
	return nil
}

// pipes puts a pipe in front of each writer the command writes to, and returns
// the command's ends and the copying to do. os/exec would do the same, but it
// does not say that the command is over while its output is still held.
func (t *Tree) pipes() (theirs []*os.File, copies []func(), err error) {
	pipe := func(w io.Writer) (io.Writer, error) {
		if _, isFile := w.(*os.File); w == nil || isFile {
			return w, nil
		}
		r, pw, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		t.out = append(t.out, r)
		theirs = append(theirs, pw)
		copies = append(copies, func() {
			_, _ = io.Copy(gated{t.gate, w}, r)
			_ = r.Close()
		})
		return pw, nil
	}
	stdout, stderr := t.cmd.Stdout, t.cmd.Stderr
	if t.cmd.Stdout, err = pipe(stdout); err != nil {
		return theirs, nil, err
	}
	if sameWriter(stdout, stderr) {
		t.cmd.Stderr = t.cmd.Stdout
		return theirs, copies, nil
	}
	t.cmd.Stderr, err = pipe(stderr)
	return theirs, copies, err
}

// Wait waits for the command, as exec.Cmd.Wait does. A program the command left
// running with the command's output in its hands is ended, unless Background
// says to wait for it or KeepLeft to let it go on (LeftRunning). Nothing is written to the command's
// writers once Wait has returned.
func (t *Tree) Wait() error {
	err := t.cmd.Wait()
	if !t.drained() {
		keep := false
		select {
		case <-t.killed:
		default:
			t.left = true
			if keep = err == nil && t.KeepLeft; !keep {
				t.Kill()
			}
		}
		if keep {
			t.gate.drop()
		} else if !t.drained() {
			// Out of reach: it left the tree. Its output is not awaited.
			go func() {
				for _, f := range t.out {
					_ = f.Close()
				}
			}()
		}
	}
	t.gate.shut()
	t.group.release()
	return err
}

// drained waits for the output's end and says whether it came in time. A
// background command has all the time there is until it is killed.
func (t *Tree) drained() bool {
	if t.Background {
		select {
		case <-t.copied:
			return true
		case <-t.killed:
		}
	}
	select {
	case <-t.copied:
		return true
	case <-time.After(leftFor):
		return false
	}
}

// LeftRunning says, after Wait, that the command was over while a program it had
// started went on; the program was ended, unless KeepLeft let it be.
func (t *Tree) LeftRunning() bool { return t.left }

// Kill ends the command and everything it started. It does not wait for the end.
func (t *Tree) Kill() {
	t.killOne.Do(func() {
		close(t.killed)
		t.group.kill(t.cmd)
	})
}

// gate lets the output through until the command has been waited for.
type gate struct {
	mu   sync.Mutex
	over bool
	lost bool // what comes once it is over is dropped, not refused
}

func (g *gate) drop() {
	g.mu.Lock()
	g.lost = true
	g.mu.Unlock()
}

func (g *gate) shut() {
	g.mu.Lock()
	g.over = true
	g.mu.Unlock()
}

type gated struct {
	g *gate
	w io.Writer
}

func (w gated) Write(p []byte) (int, error) {
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	if w.g.over && w.g.lost {
		return len(p), nil
	}
	if w.g.over {
		return 0, io.ErrClosedPipe
	}
	return w.w.Write(p)
}

func sameWriter(a, b io.Writer) bool {
	if a == nil || b == nil || reflect.TypeOf(a) != reflect.TypeOf(b) || !reflect.TypeOf(a).Comparable() {
		return false
	}
	return a == b
}
