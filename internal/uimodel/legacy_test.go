package uimodel_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/uimodel"
)

// A session file as the last versions wrote it: the web's flat rows, the TUI's
// segments, a call left running, an interjection, no turn_id anywhere. It
// loads whole, and saving it again changes nothing in it.
const sessionBeforeTurnIDs = `{
  "version": 4, "id": "20260101-000000-aaaaaaaa", "title": "Old chat", "model": "m",
  "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:10:00Z",
  "history": [{"role": "user", "content": "<user_query>\nfix it\n</user_query>"}, {"role": "assistant", "content": "Fixed."}],
  "ui_messages": [
    {"role": "user", "text": "fix it", "started_at": "0001-01-01T00:00:00Z"},
    {"role": "assistant", "text": "Looking.\n\nFixed.", "reasoning": "hm", "prompt_ctx": 120, "tokens_in": 127, "tokens_out": 7,
     "tool_blocks": [{"id": "c1", "name": "read", "args_raw": "{\"path\":\"a.go\"}", "status": "completed", "result": "package a", "duration_ms": 12}],
     "started_at": "0001-01-01T00:00:00Z"},
    {"role": "user", "text": "and test it", "attachments": [{"path": "/w/a.go", "name": "a.go", "kind": "file"}], "started_at": "0001-01-01T00:00:00Z"},
    {"role": "system", "system_kind": "interjection", "text": "quickly", "started_at": "0001-01-01T00:00:00Z"},
    {"role": "assistant", "text": "Running.", "mode": "build", "model": "m", "duration_ms": 900, "tools_expanded": true, "started_at": "2026-01-01T00:05:00Z",
     "tool_blocks": [{"id": "c2", "name": "bash", "status": "running", "result": "ok a"}],
     "notices": [{"kind": "error", "text": "context canceled"}],
     "segments": [{"kind": "text", "text": "Running."},
       {"kind": "tools", "tools": [{"id": "c2", "name": "bash", "status": "running", "result": "ok a"}]},
       {"kind": "notice", "text": "context canceled", "notice_kind": "error"}]},
    {"role": "diff", "diff_files": [{"path": "a.go", "before": "x", "after": "y", "review_status": "accepted"}], "diff_expanded": true, "started_at": "0001-01-01T00:00:00Z"},
    {"role": "system", "system_kind": "info", "text": "a note of the TUI", "started_at": "0001-01-01T00:00:00Z"}
  ],
  "msg_count": 7, "turn_starts": [0, 1]
}`

func TestSessionFileFromBeforeTurnIDsLoadsWhole(t *testing.T) {
	ws := t.TempDir()
	id := "20260101-000000-aaaaaaaa"
	path := filepath.Join(ws, ".orchestra", "sessions", id+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(sessionBeforeTurnIDs), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := sessionfile.Load(ws, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.UIMessages) != 7 || len(first.History) != 2 || len(first.TurnStarts) != 2 {
		t.Fatalf("loaded %d rows, %d history entries, %d turn starts", len(first.UIMessages), len(first.History), len(first.TurnStarts))
	}
	before := asJSON(t, first.UIMessages)
	if err := sessionfile.Save(ws, first); err != nil {
		t.Fatal(err)
	}
	again, err := sessionfile.Load(ws, id)
	if err != nil {
		t.Fatal(err)
	}
	if after := asJSON(t, again.UIMessages); after != before {
		t.Fatalf("saving changed the rows:\n%s\nwas\n%s", after, before)
	}

	// And a client reads them as it did.
	msgs := uimodel.FromSessionfile(again.UIMessages)
	if msgs[1].Text != "Looking.\n\nFixed." || len(msgs[1].ToolBlocks) != 1 || msgs[1].Reasoning != "hm" {
		t.Errorf("the web's row = %+v", msgs[1])
	}
	if len(msgs[4].Segments) != 3 || !msgs[4].ToolsExpanded || msgs[4].Notices[0].Text != "context canceled" {
		t.Errorf("the TUI's row = %+v", msgs[4])
	}
	if msgs[5].DiffFiles[0].ReviewStatus != uimodel.DiffReviewAccepted || !msgs[5].DiffExpanded {
		t.Errorf("the diff row = %+v", msgs[5])
	}
	if msgs[3].SystemKind != uimodel.SystemKindInterjection {
		t.Errorf("the interjection = %+v", msgs[3])
	}
}
