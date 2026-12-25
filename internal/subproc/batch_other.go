//go:build !windows

package subproc

import "os/exec"

// KeepArguments does nothing here: a program is handed its arguments one by one.
func KeepArguments(*exec.Cmd) error { return nil }
