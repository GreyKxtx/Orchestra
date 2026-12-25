package toolpath

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
// RealRel answers for a path a tool was given; this is for a place the program
// protects, which has to be known before there is anything in it. A link to
// what is not there yet is followed too. The function is for places asked about
// together: it looks up a directory they share once.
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
		target, err := destination(known, filepath.Join(root, filepath.FromSlash(rel)), maxLinks)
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
// included. known are the paths resolved so far.
func destination(known map[string]string, abs string, links int) (string, error) {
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
		if !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) {
			return "", err
		}
		if to, linkErr := os.Readlink(dir); linkErr == nil {
			if links == 0 {
				return "", fmt.Errorf("%s: too many links", dir)
			}
			if !filepath.IsAbs(to) {
				to = filepath.Join(filepath.Dir(dir), to)
			}
			return destination(known, filepath.Join(to, rest), links-1)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", err
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
	}
}
