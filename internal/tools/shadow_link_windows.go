//go:build windows

package tools

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// linkDir makes link lead to the directory target. A symlink needs a right
// most Windows accounts do not have (an administrator's, or developer mode);
// a junction needs none, and does the same for a local directory.
func linkDir(target, link string) error {
	if os.Symlink(target, link) == nil {
		return nil
	}
	return makeJunction(target, link)
}

// makeJunction makes link a junction to the directory target. The standard
// library reads junctions but does not make them.
func makeJunction(target, link string) (err error) {
	target, err = filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("junction %s: %w", link, err)
	}
	if link, err = filepath.Abs(link); err != nil {
		return fmt.Errorf("junction %s: %w", link, err)
	}
	target = strings.TrimPrefix(target, `\\?\`)
	if strings.HasPrefix(target, `\\`) {
		return fmt.Errorf("junction %s: %s is on the network, and a junction leads to local directories only", link, target)
	}
	if err := os.Mkdir(link, 0o755); err != nil {
		return fmt.Errorf("junction: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(fmt.Errorf("junction %s: %w", link, err), os.Remove(link))
		}
	}()
	// The prefix takes the path as it is, past MAX_PATH too.
	name, err := windows.UTF16PtrFromString(`\\?\` + strings.TrimPrefix(link, `\\?\`))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	data, err := junctionData(target)
	if err != nil {
		return err
	}
	var n uint32
	return windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &data[0], uint32(len(data)), nil, 0, &n, nil)
}

// junctionData is the REPARSE_DATA_BUFFER of a junction to target: a header,
// then the name the system follows and the name shown to people.
func junctionData(target string) ([]byte, error) {
	follow := utf16.Encode([]rune(`\??\` + target))
	shown := utf16.Encode([]rune(target))
	const namesHeader = 8 // four uint16: offset and length of each name
	size := namesHeader + 2*(len(follow)+1+len(shown)+1)
	if size > windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE-8 {
		return nil, fmt.Errorf("the path of %s is too long", target)
	}
	b := make([]byte, 0, 8+size)
	b = binary.LittleEndian.AppendUint32(b, windows.IO_REPARSE_TAG_MOUNT_POINT)
	b = binary.LittleEndian.AppendUint16(b, uint16(size))
	b = binary.LittleEndian.AppendUint16(b, 0)
	b = binary.LittleEndian.AppendUint16(b, 0)
	b = binary.LittleEndian.AppendUint16(b, uint16(2*len(follow)))
	b = binary.LittleEndian.AppendUint16(b, uint16(2*(len(follow)+1)))
	b = binary.LittleEndian.AppendUint16(b, uint16(2*len(shown)))
	for _, name := range [][]uint16{follow, shown} {
		for _, u := range name {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
		b = binary.LittleEndian.AppendUint16(b, 0)
	}
	return b, nil
}
