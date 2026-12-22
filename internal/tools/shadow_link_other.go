//go:build !windows

package tools

import "os"

// linkDir makes link lead to the directory target.
func linkDir(target, link string) error { return os.Symlink(target, link) }
