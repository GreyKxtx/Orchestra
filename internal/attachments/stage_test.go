package attachments

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStageIntoWorkspace_AlreadyInside(t *testing.T) {
	root := t.TempDir()
	inner := filepath.Join(root, "pic.png")
	if err := os.WriteFile(inner, []byte{0x89, 0x50, 0x4E, 0x47}, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := StageIntoWorkspace(root, inner)
	if err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Fatal("empty path")
	}
}

func TestStageIntoWorkspace_CopiesExternal(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	src := filepath.Join(extDir, "outside.png")
	if err := os.WriteFile(src, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := StageIntoWorkspace(root, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("staged file missing: %v", err)
	}
}

func TestMIMEForPath_SVGAndPDF(t *testing.T) {
	if MIMEForPath("x.svg") != "image/svg+xml" {
		t.Fatal("svg mime")
	}
	if MIMEForPath("doc.pdf") != "application/pdf" {
		t.Fatal("pdf mime")
	}
	if IsImagePath("doc.pdf") {
		t.Fatal("pdf should not be image path")
	}
}

// A linked attachments folder must be refused before anything is copied.
func TestStageIntoWorkspace_DoesNotCopyThroughALink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	src := filepath.Join(t.TempDir(), "pic.png")
	if err := os.WriteFile(src, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".orchestra"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".orchestra", "attachments")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(outside, link); err != nil {
		t.Skip(err)
	}

	if got, err := StageIntoWorkspace(root, src); err == nil {
		t.Errorf("staged to %s", got)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("copied outside the project: %s", e.Name())
	}
}
