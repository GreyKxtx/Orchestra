package playbooks

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// dropBackupPrivilege makes this process obey access lists for the length of
// the test. Git Bash turns SeBackupPrivilege on for an administrator, and
// what it starts inherits that: on a CI runner a denied file is still read.
func dropBackupPrivilege(t *testing.T) {
	t.Helper()
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = token.Close() })
	name, err := windows.UTF16PtrFromString("SeBackupPrivilege")
	if err != nil {
		t.Fatal(err)
	}
	off := windows.Tokenprivileges{PrivilegeCount: 1}
	if err := windows.LookupPrivilegeValue(nil, name, &off.Privileges[0].Luid); err != nil {
		t.Fatal(err)
	}
	if err := windows.AdjustTokenPrivileges(token, false, &off, 0, nil, nil); err != nil {
		t.Fatal(err)
	}
}

// The merge took any failure to read the department's playbook for "there is
// none yet" and wrote a new one over it: a playbook the process may not read
// lost everything it had learned.
func TestMergeApprovedLocalToL2_UnreadablePlaybookIsKept(t *testing.T) {
	dropBackupPrivilege(t)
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
	if _, err := os.ReadFile(l2); err == nil {
		acl("/reset")
		t.Fatal("the denied file is still readable, so the test checks nothing")
	}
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
