package config

import "testing"

// HoldAllCredentials makes a workspace that would get a credential of the
// user's lose all of them at once, as when isolating block by block does not end.
func HoldAllCredentials(t *testing.T) {
	was := isolateTries
	isolateTries = func(int) int { return -1 }
	t.Cleanup(func() { isolateTries = was })
}
