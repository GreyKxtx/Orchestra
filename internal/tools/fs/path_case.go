package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"
)

// PathKey is what relSlash is compared by under root: the path itself where
// case tells files apart, its lower case where src/App.tsx and src/app.tsx are
// one file.
func PathKey(root, relSlash string) string {
	if foldsCase(root) {
		return strings.ToLower(relSlash)
	}
	return relSlash
}

var foldsCaseByRoot sync.Map // root → bool

// foldsCase asks the file system rather than runtime.GOOS: a Windows directory
// can be case-sensitive (a WSL checkout), and a Mac volume or a mounted share
// can be either.
func foldsCase(root string) bool {
	if v, ok := foldsCaseByRoot.Load(root); ok {
		return v.(bool)
	}
	v := probeFoldsCase(root)
	foldsCaseByRoot.Store(root, v)
	return v
}

func probeFoldsCase(root string) bool {
	// An entry of the root itself says it best; the root's own name is the
	// next one to ask.
	if names, err := dirNames(root); err == nil {
		for _, name := range names {
			if same, ok := sameUnderOtherCase(root, name); ok {
				return same
			}
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		if same, ok := sameUnderOtherCase(filepath.Dir(abs), filepath.Base(abs)); ok {
			return same
		}
	}
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

// sameUnderOtherCase looks name up in dir with its case swapped. ok is false
// when that tells nothing: a name without letters, or a file that went away.
func sameUnderOtherCase(dir, name string) (same, ok bool) {
	swapped := strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}, name)
	if swapped == name {
		return false, false
	}
	st, err := os.Lstat(filepath.Join(dir, name))
	if err != nil {
		return false, false
	}
	other, err := os.Lstat(filepath.Join(dir, swapped))
	if err != nil {
		return false, os.IsNotExist(err)
	}
	return os.SameFile(st, other), true
}

// diskSpelling is relSlash with every part that is on disk spelled as it is
// there. What does not exist yet keeps the caller's spelling.
func diskSpelling(root, relSlash string) string {
	parts := strings.Split(relSlash, "/")
	dir := root
	for i, part := range parts {
		names, err := dirNames(dir)
		if err != nil {
			break
		}
		found := ""
		for _, name := range names {
			if name == part {
				found = name
				break
			}
			if strings.EqualFold(name, part) {
				found = name
			}
		}
		if found == "" {
			break
		}
		parts[i] = found
		dir = filepath.Join(dir, found)
	}
	return strings.Join(parts, "/")
}

func dirNames(dir string) ([]string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Readdirnames(-1)
}
