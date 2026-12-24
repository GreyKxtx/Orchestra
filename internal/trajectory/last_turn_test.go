package trajectory

import (
	"os"
	"strings"
	"testing"
)

func TestLastTurn(t *testing.T) {
	root := t.TempDir()
	want := func(when, id string, ended bool) {
		t.Helper()
		gotID, gotEnded, err := LastTurn(root, "s")
		if err != nil || gotID != id || gotEnded != ended {
			t.Errorf("%s: %q ended=%v err=%v, want %q ended=%v", when, gotID, gotEnded, err, id, ended)
		}
	}
	want("no log", "", false)
	w, err := NewWriter(root, "s")
	if err != nil {
		t.Fatal(err)
	}
	add := func(typ string, data any) {
		t.Helper()
		if err := w.Append(typ, data); err != nil {
			t.Fatal(err)
		}
	}
	add(TypeTurnStart, map[string]any{"turn_id": "t1"})
	add(TypeTurnEnd, map[string]any{"turn_id": "t1"})
	want("after a turn", "t1", true)
	add(TypeTurnStart, map[string]any{"turn_id": "t2"})
	// What the turn says is not a boundary, whatever it says and however long.
	add("agent/event", map[string]any{"content": `{"type":"turn/end"} ` + strings.Repeat("x", 3*tailChunk)})
	want("in a turn", "t2", false)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(Path(root, "s"), Path(root, "s")+".1"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root, "s"), []byte("{\"seq\":4,\"type\":\"agent/event\"}\n{\"seq\":5,\"ty"), 0o600); err != nil {
		t.Fatal(err)
	}
	want("begun before the log rotated", "t2", false)
	if _, _, err := LastTurn(root, "../s"); err == nil {
		t.Error("a path was taken for a session's id")
	}
}
