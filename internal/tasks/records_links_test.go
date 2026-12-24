package tasks

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/wsview"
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

// The brief gate holds when what it reads leads out; the fallback to the
// department type's playbook, or to another brief, is not taken.
func TestBriefGate_ALinkedRecordRefuses(t *testing.T) {
	const gated = "---\nbrief_required_fields: [scope]\n---\n"
	wo := &WorkOrder{Context: map[string]any{"scratchpad": ".orchestra/depts/backend@api.md"}}
	for name, c := range map[string]struct {
		linked string
		files  map[string]string
	}{
		"the playbook": {"playbooks", map[string]string{"playbooks/backend@api.md": gated}},
		"the brief":    {"specs/backend@api", map[string]string{"specs/backend@api/brief.md": "## scope\nSECRET\n"}},
	} {
		for _, whole := range []bool{false, true} {
			root, outside := t.TempDir(), t.TempDir()
			for rel, body := range c.files {
				writeFileT(t, outside, rel, body)
			}
			writeFileT(t, root, ".orchestra/playbooks/backend.md", gated)
			writeFileT(t, root, ".orchestra/specs/backend/brief.md", "## scope\nours\n")
			orchestra := filepath.Join(root, ".orchestra")
			if whole {
				if err := os.RemoveAll(orchestra); err != nil {
					t.Fatal(err)
				}
				if name == "the brief" {
					writeFileT(t, outside, "playbooks/backend@api.md", gated)
				}
				linkOut(t, outside, orchestra)
			} else {
				dir := filepath.Join(orchestra, filepath.FromSlash(c.linked))
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
					t.Fatal(err)
				}
				linkOut(t, filepath.Join(outside, filepath.FromSlash(c.linked)), dir)
				if name == "the brief" {
					writeFileT(t, root, ".orchestra/playbooks/backend@api.md", gated)
				}
			}
			err := checkBriefCompleteness(root, wsview.Disk(root), wo)
			if name == "the brief" && whole {
				// The playbooks lead out too and are read first.
				c.linked = "playbooks"
			}
			if err == nil || !strings.Contains(err.Error(), "leads outside the project") ||
				!strings.Contains(err.Error(), ".orchestra/"+c.linked) || strings.Contains(err.Error(), "SECRET") {
				t.Errorf("%s (whole=%v): %v", name, whole, err)
			}
		}
	}
	if err := checkBriefCompleteness(t.TempDir(), wsview.Disk(t.TempDir()), wo); err != nil {
		t.Errorf("no records: %v", err)
	}
}

// An append reads the old file and replaces it: through a link that would turn
// outside text into the project's own.
func TestDeptScratchpad_IsNotRewrittenThroughALink(t *testing.T) {
	const rel = ".orchestra/depts/backend.md"
	for _, whole := range []bool{false, true} {
		root, outside := t.TempDir(), t.TempDir()
		writeFileT(t, outside, rel, "SECRET\n")
		if whole {
			linkOut(t, filepath.Join(outside, ".orchestra"), filepath.Join(root, ".orchestra"))
		} else {
			if err := os.MkdirAll(filepath.Join(root, ".orchestra", "depts"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(outside, filepath.FromSlash(rel)), filepath.Join(root, filepath.FromSlash(rel))); err != nil {
				t.Skipf("cannot make a file symlink here: %v", err)
			}
		}
		if err := appendDeptScratchpadEntry(root, rel, "done", true); err == nil {
			t.Errorf("whole=%v: no refusal", whole)
		}
		if got, _ := os.ReadFile(filepath.Join(outside, filepath.FromSlash(rel))); string(got) != "SECRET\n" {
			t.Errorf("whole=%v: changed outside: %q", whole, got)
		}
		if got := loadDeptScratchpadForLead(root, "backend"); strings.Contains(got, "SECRET") {
			t.Errorf("whole=%v: the outside text reaches the Lead: %q", whole, got)
		}
	}
}
