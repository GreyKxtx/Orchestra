//go:build !windows

package fsutil

import "path/filepath"

// RealPath is path, which must exist, with every link on the way resolved.
func RealPath(path string) (string, error) { return filepath.EvalSymlinks(path) }
