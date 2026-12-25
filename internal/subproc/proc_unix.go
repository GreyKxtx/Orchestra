//go:build !windows

package subproc

import (
	"os/exec"
	"syscall"
	"time"
)

// termFor is how long a program asked to end has before it is made to.
const termFor = 2 * time.Second

// SetProcessGroup puts cmd in its own process group so KillProcessTree
// can signal every descendant at once via syscall.Kill(-pgid). Without
// this, `npx → node` style chains (MCP servers) and `gopls → builder`
// chains (LSP servers) leak the grandchildren when we kill the leader.
//
// Call BEFORE cmd.Start. Originally H13 / N5 in the audit ledger;
// consolidated here in S2 (Sprint 6).
func SetProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// KillProcessTree ends the entire process group: SIGTERM, then SIGKILL for what
// is still there. Only the leader is killed if the group isn't its own
// (SetProcessGroup wasn't called before Start).
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		_ = cmd.Process.Kill()
		return
	}
	// The group goes by the leader's pid, also when the leader is gone and
	// the programs it started are not.
	end(-cmd.Process.Pid)
}

// end asks the process, or the group when pid is negative, to end, and kills it
// if it is still there after termFor.
func end(pid int) {
	if syscall.Kill(pid, syscall.SIGTERM) != nil {
		return
	}
	// A stopped process acts on the signal once it runs again.
	_ = syscall.Kill(pid, syscall.SIGCONT)
	go func() {
		for until := time.Now().Add(termFor); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
			if syscall.Kill(pid, 0) != nil {
				return
			}
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}()
}

// group is what a Tree ends: the command's process group, or the command alone.
type group struct{}

func (*group) started(*exec.Cmd) {}

func (*group) kill(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.Setpgid {
		end(-cmd.Process.Pid)
		return
	}
	// Through os.Process, which knows whether the pid is still the command's;
	// a command that does not listen is killed by os/exec after WaitDelay.
	_ = cmd.Process.Signal(syscall.SIGTERM)
}

// end ends the group and waits, no longer than limit, until nothing is in it.
func (*group) end(cmd *exec.Cmd, _ bool, limit time.Duration) {
	KillProcessTree(cmd)
	for until := time.Now().Add(limit); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		if syscall.Kill(-cmd.Process.Pid, 0) != nil {
			return
		}
	}
}

func (*group) release() {}
