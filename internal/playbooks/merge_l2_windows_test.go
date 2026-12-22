package playbooks

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

// The merge took any failure to read the department's playbook for "there is
// none yet" and wrote a new one over it: a playbook the process may not read
// lost everything it had learned.
func TestMergeApprovedLocalToL2_UnreadablePlaybookIsKept(t *testing.T) {
	root := t.TempDir()
	const dept, ref = "frontend", "approve vitest local overlay"
	local := filepath.Join(root, filepath.FromSlash(LocalRelDir), dept+".md")
	l2 := filepath.Join(root, ".orchestra", "playbooks", dept+".md")
	for path, body := range map[string]string{
		local: "---\ndecision_ref: " + ref + "\n---\n\n- Prefer vitest\n",
		l2:    "# frontend\n\n- Learned over a year\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	who, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	acl := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("icacls", append([]string{l2}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("icacls %v: %v\n%s", args, err, out)
		}
	}
	acl("/deny", "*"+who.Uid+":(RD)")
	_, mergeErr := MergeApprovedLocalToL2(root, dept, "", "- A: "+ref+"\n")
	acl("/reset")

	got, err := os.ReadFile(l2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "Learned over a year") {
		t.Fatalf("the playbook was overwritten (merge error: %v):\n%s", mergeErr, got)
	}
	if mergeErr == nil {
		t.Fatal("the merge said it worked")
	}
	if _, err := os.Stat(local); err != nil {
		t.Fatalf("the approved overlay is gone though nothing was merged: %v", err)
	}
}
