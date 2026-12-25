package sessionfile

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

// linked saves a chat of three rows that belongs to the task id.
func linked(t *testing.T, root, session, id string) {
	t.Helper()
	snap := &Snapshot{ID: session, Title: "t", BacklogID: id, TurnStarts: []int{0, 0},
		UIMessages: []UIMessage{{Role: "user", Text: "a"}, {Role: "assistant", Text: "b"}, {Role: "user", Text: "c"}}}
	if err := Save(root, snap); err != nil {
		t.Fatal(err)
	}
}

// Whoever asks which task a chat belongs to does not read the conversation: it
// is cut off here, and reading on would fail.
func TestHeadOf_ReadsBacklogID(t *testing.T) {
	root := t.TempDir()
	linked(t, root, "s", "ORC-12")
	data, err := os.ReadFile(snapshotPath(root, "s"))
	if err != nil {
		t.Fatal(err)
	}
	head, _, found := strings.Cut(string(data), `"history"`)
	if !found {
		t.Fatal("setup: the file has no history")
	}
	_, marks := headOf(io.MultiReader(strings.NewReader(head+`"history": `), failingReader{t}))
	if marks.BacklogID != "ORC-12" {
		t.Errorf("the head says %+v", marks)
	}
}

// failingReader stands for the conversation.
type failingReader struct{ t *testing.T }

func (r failingReader) Read([]byte) (int, error) {
	r.t.Error("the conversation was read")
	return 0, io.EOF
}

// A branch is one more try at the same task.
func TestFork_KeepsTheTask(t *testing.T) {
	root := t.TempDir()
	linked(t, root, "s", "ORC-12")
	src, err := Load(root, "s")
	if err != nil {
		t.Fatal(err)
	}
	branch, err := ForkSnapshot(src, 2, "branch")
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(root, branch); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(root, "branch"); err != nil || got.BacklogID != "ORC-12" {
		t.Errorf("the branch belongs to %q, %v", got.BacklogID, err)
	}
}

// A chat saved before there were tasks opens as it is, and stays free of the
// field; the schema's version is the same.
func TestSnapshot_OldFileHasNoTask(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(sessionsDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	const old = `{"version":4,"id":"old","title":"an old chat","created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T03:04:05Z",
"revision":7,"pinned":true,"marks_revision":3,"history":[{"role":"user","content":"hi"}],"plan_path":"p.md",
"ui_messages":[{"role":"user","text":"hi"}],"turn_starts":[0]}`
	if err := os.WriteFile(snapshotPath(root, "old"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	snap, err := Load(root, "old")
	if err != nil {
		t.Fatal(err)
	}
	if snap.BacklogID != "" || metaOf(snap).BacklogID != "" {
		t.Errorf("an old chat belongs to %q", snap.BacklogID)
	}
	if err := Save(root, snap); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(snapshotPath(root, "old"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, has := fields["backlog_id"]; has || fields["version"] != float64(4) {
		t.Errorf("saved again it has version %v, backlog_id %v", fields["version"], has)
	}
	if snap.Title != "an old chat" || !snap.Pinned || snap.MarksRevision != 3 || snap.Revision != 8 || snap.PlanPath != "p.md" ||
		len(snap.History) != 1 || len(snap.UIMessages) != 1 || len(snap.TurnStarts) != 1 {
		t.Errorf("the old chat lost something: %+v", snap)
	}
}

// A chat replaced by a copy of itself stays in this project, and so does its
// task, whichever of the two was changed last.
func TestImport_OverAChatKeepsItsOwnTask(t *testing.T) {
	for _, tieAgain := range []bool{false, true} {
		root := t.TempDir()
		linked(t, root, "s", "ORC-1")
		bundle, err := Export(root, "s")
		if err != nil {
			t.Fatal(err)
		}
		want := "ORC-1"
		if tieAgain {
			want = "ORC-2"
			if _, err := UpdateMarks(root, "s", func(m *Marks) { m.BacklogID = want }); err != nil {
				t.Fatal(err)
			}
		}
		foreign, err := json.Marshal(ExportBundle{Format: ExportFormat, Snapshot: Snapshot{ID: "s", BacklogID: "ORC-9"}})
		if err != nil {
			t.Fatal(err)
		}
		for name, data := range map[string][]byte{"bundle": bundle, "foreign": foreign} {
			if _, err := Import(root, data, ImportOptions{Force: true}); err != nil {
				t.Fatal(err)
			}
			if got, err := Load(root, "s"); err != nil || got.BacklogID != want {
				t.Errorf("tied again %v, %s: the chat belongs to %q, %v, want %q", tieAgain, name, got.BacklogID, err, want)
			}
		}
	}
}

// A chat file nobody can read is what a forced import is for.
func TestImport_OverABrokenFile(t *testing.T) {
	root := t.TempDir()
	linked(t, root, "s", "ORC-1")
	bundle, err := Export(root, "s")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(snapshotPath(root, "s"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(root, bundle, ImportOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root, "s"); err != nil {
		t.Error(err)
	}
}

// A number means nothing in another project. A raw session file, which import
// takes too, never went through export.
func TestExportImport_DropsTheTask(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	linked(t, from, "s", "ORC-12")
	bundle, err := Export(from, "s")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(bundle), "ORC-12") {
		t.Error("the bundle names the task")
	}
	raw, err := os.ReadFile(snapshotPath(from, "s"))
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := json.Marshal(ExportBundle{Format: ExportFormat, Snapshot: Snapshot{ID: "s", BacklogID: "ORC-12"}})
	if err != nil {
		t.Fatal(err)
	}
	for id, data := range map[string][]byte{"bundle": bundle, "raw": raw, "foreign": foreign} {
		if _, err := Import(to, data, ImportOptions{ID: id}); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(to, id); err != nil || got.BacklogID != "" {
			t.Errorf("%s: the imported chat belongs to %q, %v", id, got.BacklogID, err)
		}
	}
	if got, err := Load(from, "s"); err != nil || got.BacklogID != "ORC-12" {
		t.Errorf("the exported chat belongs to %q, %v", got.BacklogID, err)
	}
}
