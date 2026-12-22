package fs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ast_rename read the disk while every other file tool reads the turn's own
// version: after one edit in a preview the same file could not be renamed in
// again (StaleContent for the rest of the turn), a name the turn had just
// introduced was "0 sites", and a file the turn had created did not exist.
func TestASTRename_SeesTheTurnsOwnEdits(t *testing.T) {
	c, root := workspaceWithFile(t, "a.go", "package a\n\nfunc Old() int { return 1 }\n\nvar X = Old()\n")
	ctx := context.Background()
	rename := func(path, from, to string) *ASTRenameResponse {
		t.Helper()
		res, err := c.ASTRename(ctx, ASTRenameRequest{Path: path, OldName: from, NewName: to})
		if err != nil {
			t.Fatalf("rename %s → %s in %s: %v", from, to, path, err)
		}
		return res
	}

	rename("a.go", "Old", "Mid")
	if res := rename("a.go", "Mid", "New"); res.Count != 2 || !res.Wrote {
		t.Fatalf("a name from the staged text: %+v", res)
	}
	rename("a.go", "X", "Y")
	staged, _ := c.currentText("a.go")
	if !strings.Contains(staged, "func New()") || !strings.Contains(staged, "var Y = New()") {
		t.Fatalf("the renames did not add up:\n%s", staged)
	}

	if _, err := c.Write(ctx, FSWriteRequest{Path: "b.go", Content: "package a\n\nfunc B() {}\n"}); err != nil {
		t.Fatal(err)
	}
	if res := rename("b.go", "B", "C"); res.Count != 1 {
		t.Fatalf("a file the turn created: %+v", res)
	}

	disk, err := os.ReadFile(filepath.Join(root, "a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(disk), "func Old()") {
		t.Fatal("a preview reached the disk")
	}
}
