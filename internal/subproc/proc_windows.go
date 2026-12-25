//go:build windows

package subproc

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// killFor is how long taskkill may take.
const killFor = 5 * time.Second

// SetProcessGroup is a no-op on Windows. Tree cleanup is done in
// KillProcessTree via `taskkill /T`, which walks the child-process
// snapshot the OS already keeps. Consolidated here in S2 (audit
// ledger, Sprint 6).
func SetProcessGroup(_ *exec.Cmd) {}

// KillProcessTree terminates the leader and every descendant via
// `taskkill /F /T /PID <pid>`. Without `/T`, helpers spawned by the
// subprocess (npx → node, gopls → builder, etc.) leak as orphans.
//
// It is given killFor; the leader is ended by itself if that fails.
//
// It finds the descendants through their parents, so it has to come while the
// leader is alive, and misses what a shell started through a process that has
// already ended. A command line goes through a Tree instead.
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), killFor)
	defer cancel()
	pid := strconv.Itoa(cmd.Process.Pid)
	if exec.CommandContext(ctx, "taskkill", "/F", "/T", "/PID", pid).Run() != nil {
		_ = cmd.Process.Kill()
	}
}

// group is the job object a Tree's processes are in. What a member starts is a
// member, whichever of its parents are still there.
type group struct {
	mu  sync.Mutex
	job windows.Handle
}

// started takes the command into a job. The command runs already; a program it
// started before it was taken in would stay outside, but it takes longer to load
// than to be taken in, and that has not been seen. Without a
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
	info := &windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: flags,
		},
	}
	var held runtime.Pinner // see members
	held.Pin(info)
	defer held.Unpin()
	_, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(info)), uint32(unsafe.Sizeof(*info)))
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

// end ends what is in the job and waits, no longer than limit, until it is gone.
// Asking for the end is not enough: a program lets go of its folder only as it
// goes. exited says that the command itself is over and waited for.
func (g *group) end(cmd *exec.Cmd, exited bool, limit time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.job == 0 {
		if !exited { // its pid may be another program's by now
			KillProcessTree(cmd)
		}
		return
	}
	for until := time.Now().Add(limit); ; time.Sleep(5 * time.Millisecond) {
		members, some := g.members()
		_ = windows.TerminateJobObject(g.job, 1)
		for _, m := range members {
			left := max(time.Until(until), 0)
			_, _ = windows.WaitForSingleObject(m, uint32(left.Milliseconds()))
			_ = windows.CloseHandle(m)
		}
		if !some || !time.Now().Before(until) {
			return
		}
	}
}

// members are handles to wait on, of the processes in the job; some says whether
// there are any at all. One that cannot be opened is on its way out.
// The pid of one that has just gone may be a stranger's by the time it is opened:
// such a handle can only be waited on, so the stranger costs time, up to the limit.
func (g *group) members() (handles []windows.Handle, some bool) {
	// JOBOBJECT_BASIC_PROCESS_ID_LIST. What does not fit is taken the next time.
	type pidList struct {
		assigned, listed uint32
		pids             [256]uintptr
	}
	// The call takes the address as a number, so a list on the stack would be
	// filled in where the stack was before it grew.
	list := new(pidList)
	var held runtime.Pinner
	held.Pin(list)
	defer held.Unpin()
	err := windows.QueryInformationJobObject(g.job, windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(list)), uint32(unsafe.Sizeof(*list)), nil)
	if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return nil, false
	}
	for _, pid := range list.pids[:list.listed] {
		if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)); err == nil {
			handles = append(handles, h)
		}
	}
	return handles, list.listed > 0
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
