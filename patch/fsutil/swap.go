package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNoSwap: this file system, or these two folders of it, cannot do the step
// in one piece. Nothing was changed.
var ErrNoSwap = errors.New("the file system cannot swap files")

// NewFile writes data, synced, to a file that must not be there yet.
func NewFile(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(path, perm)
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// SwapFileIf puts the file prepared in the place of the one at path, in one
// step, and keeps the one that was there, whatever it had become by then:
// displaced is where it is now, prepared or aside as the system does it. check
// is called immediately before every attempt, and its error, returned as it is,
// ends it. All three names must be on one volume. A file that stands at aside
// is left alone, and the error is fs.ErrExist; Windows cannot be asked to refuse
// it in the step itself, so aside should be a name nobody else would choose.
//
// The caller looks at what was displaced, and that closes what
// AtomicWriteFileIf leaves open: a save between the check and the swap is in
// the displaced file. What remains is a program that still has that file open
// and writes to it after the caller has looked.
//
// displaced with an error: the file was taken from path and prepared did not
// get there. It is where displaced says, and prepared is where it was.
//
// On Windows the file at path keeps its access rights, attributes and streams;
// elsewhere it has those of prepared.
func SwapFileIf(prepared, path, aside string, check func() error) (displaced string, err error) {
	err = tryIf(check, func() error {
		if err := free(aside); err != nil {
			return final{err}
		}
		var err error
		displaced, err = swapFile(prepared, path, aside)
		if err != nil && (displaced != "" || errors.Is(err, ErrNoSwap)) {
			return final{err}
		}
		return err
	})
	if displaced != "" {
		syncDir(filepath.Dir(path))
		syncDir(filepath.Dir(displaced))
	}
	return displaced, err
}

// MoveFileIf gives a file another name on its volume, and never replaces what
// has that name: then the error is fs.ErrExist. check is called immediately
// before every attempt, as in SwapFileIf.
//
// from is to be a name only the caller writes to: where the system has no such
// step it is made of two, and what another program puts at from between them is
// deleted. To take away a file that others write to there is TakeFileIf.
func MoveFileIf(from, to string, check func() error) error {
	return move(from, to, check, moveNoReplace)
}

// TakeFileIf moves a file others may write to, in one step on every system:
// what a program saved there a moment before is what is at to afterwards. to is
// to be a name nobody else would choose. Something that stands there is left
// alone, and the error is fs.ErrExist; but where the system has no step that
// refuses to replace, only a look right before it sees that.
func TakeFileIf(from, to string, check func() error) error {
	return move(from, to, check, func(from, to string) error { return take(from, to, renameNew) })
}

// take renames with refusing, which does not replace, or plainly where the
// system cannot do that.
func take(from, to string, refusing func(from, to string) error) error {
	err := refusing(from, to)
	if !errors.Is(err, ErrNoSwap) {
		return err
	}
	if err := free(to); err != nil {
		return err
	}
	return noSwap(os.Rename(from, to))
}

// free: nothing has this name.
func free(path string) error {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = &fs.PathError{Op: "take the name", Path: path, Err: fs.ErrExist}
	}
	return err
}

func move(from, to string, check func() error, step func(from, to string) error) error {
	err := tryIf(check, func() error {
		err := step(from, to)
		if errors.Is(err, fs.ErrExist) || errors.Is(err, ErrNoSwap) {
			return final{err}
		}
		return err
	})
	if err != nil {
		return err
	}
	syncDir(filepath.Dir(from))
	syncDir(filepath.Dir(to))
	return nil
}
