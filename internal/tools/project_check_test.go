package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck"
)

func TestProjectCheck_TheModelGetsTheCircleAndTheImportToBreak(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"package.json": `{"name":"x"}`,
		"src/a.ts":     "import { b } from './b';\nexport const a = () => b;\n",
		"src/b.ts":     "import { a } from './a';\nexport const b = () => a;\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := NewRunner(root, RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	raw, err := r.Call(context.Background(), "project_check", json.RawMessage(`{"criterion":"arch"}`))
	if err != nil {
		t.Fatal(err)
	}
	var b projectcheck.Brief
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Findings) != 1 || !strings.Contains(b.Findings[0].What, "circle of 2") || len(b.Findings[0].Advice) == 0 {
		t.Fatalf("findings = %+v, want the one circle with what to break", b.Findings)
	}

	if _, err := r.Call(context.Background(), "project_check", json.RawMessage(`{"criterion":"beauty"}`)); err == nil || !strings.Contains(err.Error(), "arch, logic") {
		t.Errorf("unknown criterion: err = %v, want the names that are known", err)
	}
}
