//go:build !windows

package fsutil

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func lockOS(f *os.File) error { return unix.Flock(int(f.Fd()), unix.LOCK_EX) }

func tryLockOS(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrLocked
	}
	return err
}

func unlockOS(f *os.File) { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN) }
