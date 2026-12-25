package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// formatter is a post_tool hook of one tool that closes up the double spaces of
// one file.
type formatter struct {
	lifecycleRecorder
	tool, path string
}

func (f *formatter) RunPostTool(_ context.Context, tool string, _ json.RawMessage) {
	if text, err := os.ReadFile(f.path); err == nil && tool == f.tool {
		_ = os.WriteFile(f.path, []byte(strings.ReplaceAll(string(text), "  ", " ")), 0o644)
	}
}

// What a post_tool hook makes of the file the tool has just written to the disk
// is the turn's own, so the file's texts are told. What it does to another file
// is somebody else's work.
func TestAgent_AFormattersWorkOnTheWrittenFileIsTheTurns(t *testing.T) {
	for name, tc := range map[string]struct {
		tool  string
		after string
		known bool
	}{
		"after the tool that wrote it": {"edit", "1 1 2 2\n", true},
		"after another tool's file":    {"write", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			root, tr := projectWith(t, map[string]string{"a.txt": "one two\n"})
			turn := tr.NewTurn(tools.TurnOptions{Apply: true})
			defer turn.Close()
			hook := &formatter{tool: tc.tool, path: filepath.Join(root, "a.txt")}
			runSteps(t, tools.WithTurn(context.Background(), turn), tr, Options{Mode: ModeBuild, Apply: true, HooksRunner: hook},
				step(toolCall("1", "edit", `{"path":"a.txt","search":"one","replace":"1  1"}`)),
				step(toolCall("2", "write", `{"path":"new.txt","content":"new\n","must_not_exist":true}`)),
				step(toolCall("3", "edit", `{"path":"a.txt","search":"two","replace":"2  2"}`)))
			files := turn.Changes().Files
			if len(files) != 2 || files[0].Path != "a.txt" || !files[1].Known {
				t.Fatalf("the turn changed %+v", files)
			}
			if files[0].Known != tc.known || files[0].After != tc.after {
				t.Errorf("a.txt: known %v, after %q; want %v, %q", files[0].Known, files[0].After, tc.known, tc.after)
			}
		})
	}
}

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
