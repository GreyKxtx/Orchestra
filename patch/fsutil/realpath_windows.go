//go:build windows

package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// RealPath is path, which must exist, with every link on the way resolved.
//
// On Windows filepath.EvalSymlinks leaves junctions alone (since Go 1.23), so
// a containment check built on it took a junction out of the workspace for a
// directory inside. The system is asked for the name of what the path opens
// instead, which also expands 8.3 short names.
func RealPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	name, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return "", &os.PathError{Op: "realpath", Path: path, Err: err}
	}
	// Access 0 asks for no right to the content; BACKUP_SEMANTICS opens
	// directories too.
	h, err := windows.CreateFile(name, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", &os.PathError{Op: "realpath", Path: path, Err: err}
	}
	defer func() { _ = windows.CloseHandle(h) }()

	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return realPathWithoutJunctions(abs)
		}
		if int(n) < len(buf) {
			real := windows.UTF16ToString(buf[:n])
			if share, ok := strings.CutPrefix(real, `\\?\UNC\`); ok {
				return `\\` + share, nil
			}
			return strings.TrimPrefix(real, `\\?\`), nil
		}
		buf = make([]uint16, n+1)
	}
}

// realPathWithoutJunctions serves the volumes that cannot name an open file
// (some RAM disks). A junction there cannot be followed, so it is an error.
func realPathWithoutJunctions(abs string) (string, error) {
	for d := abs; ; d = filepath.Dir(d) {
		if fi, err := os.Lstat(d); err == nil && fi.Mode()&os.ModeIrregular != 0 {
			return "", fmt.Errorf("realpath %s: cannot resolve the junction %s", abs, d)
		}
		if filepath.Dir(d) == d {
			return filepath.EvalSymlinks(abs)
		}
	}
}
