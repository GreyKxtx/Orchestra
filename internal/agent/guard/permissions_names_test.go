package guard

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// A rule is about a file. A link to it, the short name Windows keeps beside a
// long one, or its name in another case are ways to the same file.
func TestDecide_ADenyHoldsForEveryWayToTheFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "private-notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ways := []string{"private-notes/a.md", "x/../private-notes/a.md", "link/a.md"}
	link := filepath.Join(root, "link")
	if err := os.Symlink(dir, link); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, dir).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v\n%s", err, out)
		}
	}
	for _, w := range []string{"PRIVAT~1/a.md", "Private-Notes/A.md", "private-notes./a.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(w))); err == nil {
			ways = append(ways, w)
		}
	}
	t.Logf("ways: %q", ways)
	for _, action := range []string{"deny", "ask"} {
		rules := []config.PermissionRule{{Tool: "read", Pattern: "private-notes/*", Action: action}, {Tool: "read", Action: "allow"}}
		for _, w := range ways {
			raw, _ := json.Marshal(map[string]string{"path": w})
			if got, _ := Decide(root, rules, "read", raw); got != action {
				t.Errorf("%s: %q, want %s", w, got, action)
			}
		}
		if got, _ := Decide(root, rules, "read", json.RawMessage(`{"path":"b.md"}`)); got != "allow" {
			t.Errorf("b.md: %q, want allow", got)
		}
	}
	// An allow is for the name it gives: the link does not carry it further.
	allow := []config.PermissionRule{{Tool: "read", Pattern: "link/*", Action: "allow"}, {Tool: "read", Action: "deny"}}
	if got, _ := Decide(root, allow, "read", json.RawMessage(`{"path":"link/a.md"}`)); got != "deny" {
		t.Errorf("through an allowed link: %q, want deny", got)
	}
}
