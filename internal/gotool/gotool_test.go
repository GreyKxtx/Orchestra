package gotool

import "testing"

func TestStamps(t *testing.T) {
	for version, want := range map[string]bool{
		"go version go1.17.13 linux/amd64":           false,
		"go version go1.9 darwin/amd64":              false,
		"go version go1.18 windows/amd64":            true,
		"go version go1.26.12 windows/amd64":         true,
		"go version devel +0a1b2c3d Mon linux/amd64": true,
	} {
		if got := stamps(version); got != want {
			t.Errorf("%s: %v", version, got)
		}
	}
}
