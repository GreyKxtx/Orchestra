//go:build !windows

package fsutil

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// swapFile leaves the displaced file at prepared: the two change places.
func swapFile(prepared, path, _ string) (displaced string, err error) {
	if err := exchange(prepared, path); err != nil {
		return "", &os.LinkError{Op: "swap", Old: prepared, New: path, Err: noSwap(err)}
	}
	return prepared, nil
}

func moveNoReplace(from, to string) error {
	err := renameNew(from, to)
	if errors.Is(err, ErrNoSwap) {
		// A link is not made over a file either. A stop between the two steps
		// leaves both names. What another program puts at from between them is
		// deleted: see MoveFileIf.
		if err := os.Link(from, to); err != nil {
			if errors.Is(err, unix.EEXIST) {
				return err
			}
			return errors.Join(ErrNoSwap, err)
		}
		return os.Remove(from)
	}
	return err
}

func renameNew(from, to string) error {
	if err := renameNoReplace(from, to); err != nil {
		return &os.LinkError{Op: "move", Old: from, New: to, Err: noSwap(err)}
	}
	return nil
}

func noSwap(err error) error {
	for _, e := range []error{unix.EXDEV, unix.EINVAL, unix.ENOSYS, unix.ENOTSUP, unix.EOPNOTSUPP} {
		if errors.Is(err, e) {
			return errors.Join(ErrNoSwap, err)
		}
	}
	return err
}
