package toolpath

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// maxLinks bounds a chain of links that end nowhere; one that ends is followed
// by the system, with its own bound.
const maxLinks = 40

// Places returns what tells where a workspace-relative path leads now: the
// relative path of the file or directory it is, through links, or would be once
// it is made. inside is false for one that leads out of the workspace, where no
// tool writes.
//
// RealRel answers the same for a path a tool was given. The function is for
// places asked about together: it looks up a directory they share once.
func Places(workspaceRoot string) (func(rel string) (place string, inside bool, err error), error) {
	root, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("workspace root: %w", err)
	}
	rootReal, err := fsutil.RealPath(root)
	if err != nil {
		return nil, fmt.Errorf("workspace root: %w", err)
	}
	known := map[string]string{}
	return func(rel string) (string, bool, error) {
		links := maxLinks
		target, err := destination(known, filepath.Join(root, filepath.FromSlash(rel)), &links)
		if err != nil {
			return "", false, fmt.Errorf("cannot tell where %s leads: %w", rel, err)
		}
		if !IsWithinRoot(rootReal, target) {
			return "", false, nil
		}
		// IsWithinRoot compares without case where the system does, so the
		// prefix is cut by its length.
		place := strings.Trim(filepath.ToSlash(target[min(len(rootReal), len(target)):]), "/")
		if place == "" {
			place = "."
		}
		return place, true, nil
	}, nil
}

// destination is abs with its links resolved, those that lead to nothing yet
// included. known are the paths resolved so far, links how many of the latter
// may still be followed.
func destination(known map[string]string, abs string, links *int) (string, error) {
	rest := ""
	for dir := abs; ; {
		real, ok := known[dir]
		var err error
		if !ok {
			if real, err = fsutil.RealPath(dir); err == nil {
				known[dir] = real
			}
		}
		if err == nil {
			return filepath.Join(real, rest), nil
		}
		// A file in the middle of the path is as good as a missing one: what
		// is under it does not exist.
		if !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) {
			return "", err
		}
		if to, linkErr := os.Readlink(dir); linkErr == nil {
			if *links--; *links < 0 {
				return "", fmt.Errorf("%s: too many links", dir)
			}
			target, err := follow(known, filepath.Dir(dir), to, links)
			if err != nil {
				return "", err
			}
			known[dir] = target
			return filepath.Join(target, rest), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", err
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
	}
}

// follow is where a link in dir with the target to leads. A relative target
// counts from the folder dir really is. In it Windows takes ".." off the name
// before it; elsewhere that is the folder above what the name leads to.
func follow(known map[string]string, dir, to string, links *int) (string, error) {
	at := filepath.VolumeName(to) + string(os.PathSeparator)
	if !filepath.IsAbs(to) {
		var err error
		if at, err = destination(known, dir, links); err != nil {
			return "", err
		}
	}
	if runtime.GOOS == "windows" {
		if !filepath.IsAbs(to) {
			// One that begins at the root of a drive it does not name means
			// the drive the link is on.
			if to != "" && os.IsPathSeparator(to[0]) {
				at = filepath.VolumeName(at) + string(os.PathSeparator)
			}
			to = filepath.Join(at, to)
		}
		return destination(known, filepath.Clean(to), links)
	}
	for name := range strings.SplitSeq(to, "/") {
		switch name {
		case "", ".":
		case "..":
			at = filepath.Dir(at)
		default:
			var err error
			if at, err = destination(known, filepath.Join(at, name), links); err != nil {
				return "", err
			}
		}
	}
	return at, nil
}
