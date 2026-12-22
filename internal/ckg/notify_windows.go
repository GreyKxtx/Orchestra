//go:build windows

package ckg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/windows"
)

// newNotifier is the notifier for the tree at root. A handle on every
// directory, which is what fsnotify takes, keeps the user from renaming any
// directory that has another in it; one on the root sees the whole tree. A
// volume that cannot do that (some network shares) is followed per directory.
func newNotifier(root string) (notifier, error) {
	if t, err := followTree(root); err == nil {
		return notifier{events: t.events, errs: t.errs, add: func(string) error { return nil }, close: t.Close}, nil
	}
	return perDirectory()
}

const (
	// treeBuffer holds the changes the system notes between two reads; past
	// it they are dropped and a walk is owed. A network share takes no more
	// than smallTreeBuffer.
	treeBuffer      = 1 << 20
	smallTreeBuffer = 64 << 10

	treeChanges = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
)

// treeNotifier follows a directory and everything under it through one handle.
type treeNotifier struct {
	root   string
	events chan fsnotify.Event
	errs   chan error

	dir  windows.Handle
	stop windows.Handle // an event: Close was called
	once sync.Once
	done chan struct{}

	// The system writes to these while a read is in flight, so they live here,
	// on the heap, and not on a stack that may move.
	io  windows.Overlapped
	buf []byte
}

// followTree returns once the first read is in flight: what changes after
// that is not missed.
func followTree(root string) (*treeNotifier, error) {
	name, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return nil, err
	}
	t := &treeNotifier{
		root:   root,
		events: make(chan fsnotify.Event, 64),
		errs:   make(chan error, 1),
		done:   make(chan struct{}),
		buf:    make([]byte, treeBuffer),
	}
	t.dir, err = windows.CreateFile(name, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, &os.PathError{Op: "watch", Path: root, Err: err}
	}
	if t.stop, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		return nil, errors.Join(err, windows.CloseHandle(t.dir))
	}
	if t.io.HEvent, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		return nil, errors.Join(err, windows.CloseHandle(t.stop), windows.CloseHandle(t.dir))
	}
	started := make(chan error)
	go t.run(started)
	if err := <-started; err != nil {
		return nil, errors.Join(fmt.Errorf("watch %s: %w", root, err), t.Close())
	}
	return t, nil
}

// Close ends the notifications and closes both channels.
func (t *treeNotifier) Close() error {
	var err error
	t.once.Do(func() {
		err = windows.SetEvent(t.stop)
		<-t.done
		err = errors.Join(err, windows.CloseHandle(t.stop))
	})
	return err
}

func (t *treeNotifier) run(started chan<- error) {
	// A read belongs to the thread that asked for it, and ends with it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	defer close(t.events)
	defer close(t.errs)
	defer func() {
		// stop is Close's to close: it may be about to signal it.
		_ = windows.CloseHandle(t.io.HEvent)
		_ = windows.CloseHandle(t.dir)
	}()

	err := t.read()
	started <- err
	if err != nil {
		return
	}
	for {
		signalled, err := windows.WaitForMultipleObjects([]windows.Handle{t.stop, t.io.HEvent}, false, windows.INFINITE)
		if err != nil || signalled == windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(t.dir, &t.io)
			var n uint32
			_ = windows.GetOverlappedResult(t.dir, &t.io, &n, true) // the buffer is ours again
			if err != nil {
				t.errs <- fmt.Errorf("%w: %w", errNotifierEnded, err)
			}
			return
		}
		var n uint32
		err = windows.GetOverlappedResult(t.dir, &t.io, &n, false)
		switch {
		case errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR), err == nil && n == 0:
			t.errs <- fsnotify.ErrEventOverflow
		case err != nil: // the root is gone, or its volume
			t.errs <- fmt.Errorf("%w: %w", errNotifierEnded, err)
			return
		default:
			for _, ev := range changesIn(t.root, t.buf[:n]) {
				t.events <- ev
			}
		}
		if err := t.read(); err != nil {
			t.errs <- fmt.Errorf("%w: %w", errNotifierEnded, err)
			return
		}
	}
}

// read asks for the next changes. What happens between two reads the system
// keeps, as much as fits the buffer.
func (t *treeNotifier) read() error {
	for {
		if err := windows.ResetEvent(t.io.HEvent); err != nil {
			return err
		}
		err := windows.ReadDirectoryChanges(t.dir, &t.buf[0], uint32(len(t.buf)), true, treeChanges, nil, &t.io, 0)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) && len(t.buf) > smallTreeBuffer {
			t.buf = t.buf[:smallTreeBuffer]
			continue
		}
		if errors.Is(err, windows.ERROR_IO_PENDING) {
			return nil
		}
		return err
	}
}

// changesIn reads the FILE_NOTIFY_INFORMATION records of one answer.
func changesIn(root string, buf []byte) []fsnotify.Event {
	var out []fsnotify.Event
	const header = int(unsafe.Offsetof(windows.FileNotifyInformation{}.FileName))
	for at := 0; at+header <= len(buf); {
		rec := (*windows.FileNotifyInformation)(unsafe.Pointer(&buf[at]))
		if at+header+int(rec.FileNameLength) > len(buf) {
			break
		}
		name := windows.UTF16ToString(unsafe.Slice(&rec.FileName, rec.FileNameLength/2))
		var op fsnotify.Op
		switch rec.Action {
		case windows.FILE_ACTION_ADDED, windows.FILE_ACTION_RENAMED_NEW_NAME:
			op = fsnotify.Create
		case windows.FILE_ACTION_REMOVED:
			op = fsnotify.Remove
		case windows.FILE_ACTION_RENAMED_OLD_NAME:
			op = fsnotify.Rename
		case windows.FILE_ACTION_MODIFIED:
			op = fsnotify.Write
		}
		if op != 0 {
			out = append(out, fsnotify.Event{Name: filepath.Join(root, name), Op: op})
		}
		if rec.NextEntryOffset == 0 {
			break
		}
		at += int(rec.NextEntryOffset)
	}
	return out
}
