package subproc

import (
	"os/exec"
	"sync"
	"time"
)

// endFor bounds the wait for programs that were made to end. It is longer than
// what they are given to end by themselves off Windows.
const endFor = 3 * time.Second

// Group is a server with everything it starts, for a caller that talks to it over
// pipes of its own (cmd.StdinPipe and the like). A server that ends as it was
// asked to does not end the programs it started, and on Windows one of those keeps
// the folder it runs in from being deleted or renamed: gopls runs "go list" in the
// project's. So Close ends them too, however the server itself went.
type Group struct {
	cmd    *exec.Cmd
	group  group
	closed sync.Once
}

// StartGroup starts cmd. The caller reads its pipes and calls Close, not Wait.
func StartGroup(cmd *exec.Cmd) (*Group, error) {
	SetProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	g := &Group{cmd: cmd}
	g.group.started(cmd)
	return g, nil
}

// Close gives the server grace to exit, ends what is left of it and of what it
// started, and returns when they are gone. No wait is without a bound: the whole
// takes no longer than grace and twice endFor. A second call waits for the first.
func (g *Group) Close(grace time.Duration) {
	g.closed.Do(func() {
		over := make(chan struct{})
		go func() { _ = g.cmd.Wait(); close(over) }()
		exited := within(over, grace)
		g.group.end(g.cmd, exited, endFor)
		if !exited {
			within(over, endFor)
		}
		g.group.release()
	})
}

func within(over <-chan struct{}, limit time.Duration) bool {
	select {
	case <-over:
		return true
	case <-time.After(limit):
		return false
	}
}
