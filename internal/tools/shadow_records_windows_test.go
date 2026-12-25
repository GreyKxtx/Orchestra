package tools

import (
	"context"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/orchestra/orchestra/internal/plan"
)

// A link to a folder that holds records by now has to go before a command runs.
// While something keeps it there, no command does.
func TestShadow_ALinkThatStaysStopsTheCommand(t *testing.T) {
	r, root := newDefaultPreview(t, map[string]string{"a.txt": "a\n", "node_modules/tasks/ORC-1.md": "ours\n"})
	execIn(t, r, "cat-file", "a.txt")
	r.SetRecords(r.Records().With([]plan.Record{{Path: "node_modules/tasks", Dir: true}}, nil))

	sh, err := r.shadowFor(context.Background(), r.overlayAt(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(filepath.Join(sh.Root(), "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	// Open, and not shared for deleting.
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := r.ExecRun(context.Background(), helperCommand(t, "cat-file", "a.txt")); err == nil {
			t.Error("a command ran beside the link")
		}
	}
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	execIn(t, r, "cat-file", "a.txt")
	if sh.throughLink("node_modules/tasks/ORC-1.md") {
		t.Error("the link is still there")
	}
	if got := readUnder(t, root, "node_modules/tasks/ORC-1.md"); got != "ours\n" {
		t.Errorf("the record: %q", got)
	}
}
