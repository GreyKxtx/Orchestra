//go:build !windows

package ckg

// newNotifier is the notifier for the tree at root.
func newNotifier(root string) (notifier, error) { return perDirectory() }
