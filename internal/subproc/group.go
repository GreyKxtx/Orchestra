package subproc

import (
	"errors"
	"os/exec"
	"sync"
	"time"
)

// endFor bounds the wait for programs that were made to end. It is longer than
// what they are given to end by themselves off Windows.
const endFor = 3 * time.Second

// errStillThere is a server that was made to end and is still there.
var errStillThere = errors.New("it did not end in time")

// Group is a server with everything it starts, for a caller that talks to it over
// pipes of its own (cmd.StdinPipe and the like). A server that ends as it was
// asked to does not end the programs it started, and on Windows one of those keeps
// the folder it runs in from being deleted or renamed: gopls runs "go list" in the
// project's. So Close ends them too, however the server itself went.
type Group struct {
	cmd    *exec.Cmd
	group  group
	closed sync.Once
	err    error // how the server ended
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
// started, returns when they are gone, and says how the server ended, as
// exec.Cmd.Wait does. What the server wrote and nobody has read is lost.
//
// It takes no longer than grace and twice endFor. Where Windows refuses a job
// object, taskkill's limit takes the place of one endFor, what the server started
// is not waited for, and it is left running if the server had already exited.
//
// A second call waits for the first and gives the same answer.
func (g *Group) Close(grace time.Duration) error {
	g.closed.Do(func() {
		over := make(chan error, 1)
		go func() { over <- g.cmd.Wait() }()
		exited := false
		wait := func(limit time.Duration) {
			select {
			case g.err = <-over:
				exited = true
			case <-time.After(limit):
			}
		}
		wait(grace)
		g.group.end(g.cmd, exited, endFor)
		if !exited {
			g.err = errStillThere
			wait(endFor)
		}
		g.group.release()
	})
	return g.err
}
