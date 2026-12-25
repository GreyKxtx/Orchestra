package fsutil

import (
	"errors"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procReplaceFile = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

const (
	replaceIgnoreMergeErrors = 0x2
	replaceIgnoreACLErrors   = 0x4
)

// swapFile leaves the displaced file at aside. ReplaceFileW gives the new file
// the access rights, attributes and streams of the old one; what of these it
// may not set is no reason to fail.
func swapFile(prepared, path, aside string) (displaced string, err error) {
	names := make([]*uint16, 3)
	for i, name := range []string{path, prepared, aside} {
		if names[i], err = windows.UTF16PtrFromString(longPath(name)); err != nil {
			return "", err
		}
	}
	rights, _ := windows.GetNamedSecurityInfo(longPath(path), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	ok, _, errno := procReplaceFile.Call(
		uintptr(unsafe.Pointer(names[0])), uintptr(unsafe.Pointer(names[1])), uintptr(unsafe.Pointer(names[2])),
		replaceIgnoreMergeErrors|replaceIgnoreACLErrors, 0, 0)
	if ok != 0 {
		giveRights(longPath(path), rights)
		return aside, nil
	}
	err = &os.LinkError{Op: "swap", Old: prepared, New: path, Err: noSwap(errno)}
	// Some failures come after the old file got its other name
	// (ERROR_UNABLE_TO_MOVE_REPLACEMENT_2). It goes back, unless its place is
	// taken by now. The caller has seen that nothing stood at aside before.
	if _, statErr := os.Lstat(aside); statErr == nil && moveNoReplace(aside, path) != nil {
		return aside, err
	}
	return "", err
}

// giveRights gives the file the access list it had. ReplaceFileW does it for
// the file's own entries, but takes the inherited ones from the folder prepared
// came from; setting the list again takes them from the folder the file is in.
// A file whose rights may not be set keeps what it got.
func giveRights(path string, rights *windows.SECURITY_DESCRIPTOR) {
	if rights == nil {
		return
	}
	dacl, _, err := rights.DACL()
	if err != nil {
		return
	}
	what := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control, _, err := rights.Control(); err != nil {
		return
	} else if control&windows.SE_DACL_PROTECTED != 0 {
		what = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	_ = windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, what, nil, nil, dacl, nil)
}

func renameNew(from, to string) error { return moveNoReplace(from, to) }

func moveNoReplace(from, to string) error {
	f, err := windows.UTF16PtrFromString(longPath(from))
	if err != nil {
		return err
	}
	t, err := windows.UTF16PtrFromString(longPath(to))
	if err != nil {
		return err
	}
	// Without MOVEFILE_REPLACE_EXISTING and MOVEFILE_COPY_ALLOWED.
	if err := windows.MoveFileEx(f, t, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &os.LinkError{Op: "move", Old: from, New: to, Err: noSwap(err)}
	}
	return nil
}

func noSwap(err error) error {
	for _, e := range []error{windows.ERROR_NOT_SAME_DEVICE, windows.ERROR_NOT_SUPPORTED, windows.ERROR_INVALID_FUNCTION, windows.ERROR_CALL_NOT_IMPLEMENTED} {
		if errors.Is(err, e) {
			return errors.Join(ErrNoSwap, err)
		}
	}
	return err
}

// longPath is a full path in the form the system takes at any length.
func longPath(path string) string {
	if len(path) < 248 || strings.HasPrefix(path, `\\?\`) {
		return path
	}
	if share, ok := strings.CutPrefix(path, `\\`); ok {
		return `\\?\UNC\` + share
	}
	return `\\?\` + path
}
