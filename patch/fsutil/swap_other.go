//go:build !windows && !linux && !darwin

package fsutil

func exchange(_, _ string) error { return ErrNoSwap }

func renameNoReplace(_, _ string) error { return ErrNoSwap }
