//go:build windows

package subproc

import (
	"os/exec"
	"strconv"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SetProcessGroup is a no-op on Windows. Tree cleanup is done in
// KillProcessTree via `taskkill /T`, which walks the child-process
// snapshot the OS already keeps. Consolidated here in S2 (audit
// ledger, Sprint 6).
func SetProcessGroup(_ *exec.Cmd) {}

// KillProcessTree terminates the leader and every descendant via
// `taskkill /F /T /PID <pid>`. Without `/T`, helpers spawned by the
// subprocess (npx → node, gopls → builder, etc.) leak as orphans.
//
// It finds the descendants through their parents, so it has to come while the
// leader is alive, and misses what a shell started through a process that has
// already ended. A command line goes through a Tree instead.
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pid := strconv.Itoa(cmd.Process.Pid)
	_ = exec.Command("taskkill", "/F", "/T", "/PID", pid).Run()
}

// group is the job object a Tree's processes are in. What a member starts is a
// member, whichever of its parents are still there.
type group struct {
	mu  sync.Mutex
	job windows.Handle
}

// started takes the command into a job. The command runs already, but it takes
// longer to load than to be taken in, and starts nothing before that. Without a
// job (none could be made) kill falls back to taskkill.
func (g *group) started(cmd *exec.Cmd) {
	g.mu.Lock()
	defer g.mu.Unlock()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	// The handle is closed for us if this process dies: the command then ends
	// too, instead of a server nobody knows of holding its port.
	if err = limitJob(job, windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE); err == nil {
		if herr := cmd.Process.WithHandle(func(h uintptr) {
			err = windows.AssignProcessToJobObject(job, windows.Handle(h))
		}); herr != nil {
			err = herr
		}
	}
	if err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	g.job = job
}

// limitJob sets the job's limits. JOB_OBJECT_LIMIT_BREAKAWAY_OK is not among
// them: Git Bash starts every program outside a job that allows it, so a stop
// ended the shell and left what it was running. A program that insists on
// leaving is refused by Windows and does not start.
func limitJob(job windows.Handle, flags uint32) error {
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: flags,
		},
	}
	_, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return err
}

func (g *group) kill(cmd *exec.Cmd) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job == 0 {
		KillProcessTree(cmd)
		return
	}
	_ = windows.TerminateJobObject(g.job, 1)
}

// release lets go of the job. What is still in it runs on.
func (g *group) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job != 0 {
		_ = limitJob(g.job, 0)
		_ = windows.CloseHandle(g.job)
		g.job = 0
	}
}
