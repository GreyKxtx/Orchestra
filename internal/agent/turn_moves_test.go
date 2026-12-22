package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/protocol/schema"
)

// A turn that deleted a build artifact or a media file carried its whole
// content in the result, twice for a rename: the frame went over what the
// client reads, and the TUI lost its core. The result says what such a file
// was; its text is nobody's diff.
func TestRun_ApplySummarizesLargeAndBinaryMoves(t *testing.T) {
	root := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("dump.sql", []byte(strings.Repeat("insert into t values (1);\n", 120_000)))
	write("bundle.js", []byte(strings.Repeat("var a = 1;\n", 100_000)))
	write("logo.png", append([]byte("\x89PNG\r\n\x1a\n\x00\x00"), 0xff, 0xfe, 0x00))
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tr.Close() })
	client := &recordingLLM{steps: []string{
		`{"type":"tool_call","tool":{"name":"fs.delete","input":{"path":"dump.sql"}}}`,
		`{"type":"tool_call","tool":{"name":"fs.delete","input":{"path":"logo.png"}}}`,
		`{"type":"tool_call","tool":{"name":"fs.rename","input":{"path":"bundle.js","new_path":"old-bundle.js"}}}`,
		`{"type":"final","final":{"patches":[]}}`,
	}}
	ag, err := New(client, v, tr, Options{MaxSteps: 10, Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	turn := tr.NewTurn(tools.TurnOptions{DryRun: true, Apply: true})
	defer turn.Close()
	_, res, err := ag.Run(tools.WithTurn(context.Background(), turn), nil, "delete dump.sql and logo.png, rename bundle.js")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res == nil || res.ApplyResponse == nil {
		t.Fatalf("no apply response:\n%s", recordedToolMessages(client))
	}
	b, err := json.Marshal(res.ApplyResponse)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > 4096 {
		t.Fatalf("the result is %d bytes, want the files named, not carried", len(b))
	}
	got := map[string]applier.FileDiff{}
	for _, d := range res.ApplyResponse.Diffs {
		got[d.Path] = d
	}
	if d := got["dump.sql"]; !strings.Contains(d.Before, "3.0 MB") || d.After != "" {
		t.Errorf("dump.sql diff = %+v, want its size", d)
	}
	if d := got["logo.png"]; !strings.Contains(d.Before, "binary") || d.After != "" {
		t.Errorf("logo.png diff = %+v, want it named as binary", d)
	}
	if d := got["old-bundle.js"]; d.Before != "" || !strings.Contains(d.After, "1.0 MB") {
		t.Errorf("old-bundle.js diff = %+v", d)
	}
	if len(res.ApplyResponse.ChangedFiles) != 4 {
		t.Errorf("ChangedFiles = %v, want all four paths", res.ApplyResponse.ChangedFiles)
	}
}
