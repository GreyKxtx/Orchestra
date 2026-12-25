package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestMain points the workspace trust store at a temporary file: a test that
// saves a trusted config records it there, never in the developer's
// ~/.orchestra. The home directory goes there too: the developer's own
// ~/.orchestra/skills made a test of a workspace with no skills fail. And gh is
// a stand-in that lists one issue: no test reaches GitHub under the developer's
// name.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "orchestra-trust-")
	if err != nil {
		panic(err)
	}
	os.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(dir, "trusted-workspaces.json"))
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	name, script := "gh", "#!/bin/sh\necho '[{\"title\":\"run it\"}]'\n"
	if runtime.GOOS == "windows" {
		name, script = "gh.bat", "@echo [{\"title\":\"run it\"}]\r\n"
	}
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		panic(err)
	}
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
