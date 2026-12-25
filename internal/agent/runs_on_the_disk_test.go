package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// The linter of a contract is a program in the workspace itself, and it reads
// the project's own rules: the turn says that one ran.
func TestSpectralLint_TheTurnSaysThatItRan(t *testing.T) {
	bin := t.TempDir()
	name, script := "npx", "#!/bin/sh\necho finding\nexit 1\n"
	if runtime.GOOS == "windows" {
		name, script = "npx.cmd", "@echo finding\r\n@exit /b 1\r\n"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root, tr := projectWith(t, nil)
	turn := tr.NewTurn(tools.TurnOptions{DryRun: true})
	defer turn.Close()
	if got := spectralLint(tools.WithTurn(context.Background(), turn), root, []byte("openapi: 3.0.0\n")); got != "finding" {
		t.Fatalf("the linter said %q", got)
	}
	if !turn.Changes().CommandsOnDisk {
		t.Error("CommandsOnDisk = false")
	}
}
