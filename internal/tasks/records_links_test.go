package tasks

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// linkOut makes link lead to the folder target; a junction on Windows, which
// needs no right to make.
func linkOut(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
}

// What a child is told from .orchestra records comes from the project only,
// and the inbox and threads are not written outside it either.
func TestAgencyRecordsOutsideTheProject(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	files := map[string]string{
		"depts/backend.md":                  "SECRET",
		"docs/MANIFEST.md":                  "| `SECRET.md` | x | `src/*` |\n",
		"agency/inbox/backend.json":         `{"messages":[{"from":"x","message":"SECRET"}]}`,
		"agency/threads/lead__backend.json": `{"messages":[{"role":"user","content":"SECRET"}]}`,
	}
	for name, body := range files {
		writeFileT(t, outside, name, body)
	}
	linkOut(t, outside, filepath.Join(root, ".orchestra"))
	tr, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	r := &TaskRunner{toolRunner: tr, turnMessages: &turnMessages{}}
	r.child.Agency.Enabled = true

	if got := loadDeptScratchpadForLead(root, "backend"); strings.Contains(got, "SECRET") {
		t.Errorf("scratchpad: %q", got)
	}
	if rows := loadDocsManifest(root); len(rows) != 0 {
		t.Errorf("manifest read: %+v", rows)
	}
	if msgs, _ := r.loadThread("lead", "backend"); len(msgs) != 0 {
		t.Errorf("thread read: %+v", msgs)
	}
	if notes := r.takeInbox("backend"); len(notes) != 0 {
		t.Errorf("inbox read: %+v", notes)
	}
	if err := r.saveThread("lead", "backend", []llmMessage{{Role: "user", Content: "new"}}, 0); err == nil {
		t.Error("thread written through the link")
	}
	for name, body := range files {
		got, err := os.ReadFile(filepath.Join(outside, filepath.FromSlash(name)))
		if err != nil || string(got) != body {
			t.Errorf("%s was changed outside the project: %q, %v", name, got, err)
		}
	}
}
