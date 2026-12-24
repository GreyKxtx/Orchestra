package memory

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// linkDir makes link lead to target. On Windows it is a junction, which needs
// no right to make.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
}

// An instruction file comes with the repository, so an @import in it must not
// reach the rest of the disk and put it into the prompt.
func TestImport_StaysInsideItsRoot(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	base := t.TempDir()
	root := filepath.Join(base, "work", "project")
	sub := filepath.Join(root, "pkg")
	writeFile(t, filepath.Join(base, "secret.md"), "SECRET")
	writeFile(t, filepath.Join(base, "work", "secret.md"), "SECRET")
	writeFile(t, filepath.Join(home, "secret.md"), "SECRET")
	writeFile(t, filepath.Join(root, "docs", "a.md"), "INSIDE")
	writeFile(t, filepath.Join(root, "docs", "deep.md"), "@import ../../secret.md")
	linkDir(t, base, filepath.Join(root, "out"))
	store := NewStore(root, "", DefaultConfig())

	const refused = "(import error: outside the project)"
	refusedAs := func(name, got, line, note string) {
		t.Helper()
		if strings.Contains(got, "SECRET") {
			t.Errorf("%s: a file outside was read: %q", name, got)
		}
		if !strings.Contains(got, line+" "+note) {
			t.Errorf("%s: want the line kept and marked, got %q", name, got)
		}
		if strings.Contains(got, base) {
			t.Errorf("%s: the note gives the path away: %q", name, got)
		}
	}

	check := func(name, got, line string) {
		t.Helper()
		refusedAs(name, got, line, refused)
	}

	for _, line := range []string{"@import ../../secret.md", "@import out/secret.md", "@import ../../absent.md"} {
		writeFile(t, filepath.Join(root, "ORCHESTRA.md"), line)
		check("project", store.sliceLayer(layerOrchestra, 4096), line)
	}
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "@import docs/deep.md")
	check("inside an imported file", store.sliceLayer(layerOrchestra, 4096), "@import ../../secret.md")

	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "rules")
	writeFile(t, filepath.Join(root, "ORCHESTRA.local.md"), "@import ../../secret.md")
	check("local overlay", store.sliceLayer(layerOrchestra, 4096), "@import ../../secret.md")

	writeFile(t, filepath.Join(sub, "ORCHESTRA.md"), "@import ../../../secret.md")
	check("nested directory", store.LazyOrchestra(sub), "@import ../../../secret.md")

	writeUserOrchestra(t, home, "@import ../secret.md")
	// The user's file has no project: its own folder is what bounds it.
	refusedAs("user file", store.sliceLayer(layerUserOrchestra, 4096), "@import ../secret.md", "(import error: outside ~/.orchestra)")

	writeUserOrchestra(t, home, "@import mine.md")
	writeFile(t, filepath.Join(home, ".orchestra", "mine.md"), "USER-IMPORT")
	if got := store.sliceLayer(layerUserOrchestra, 4096); got != "USER-IMPORT" {
		t.Errorf("the user file may import from its own folder: %q", got)
	}

	// The root is the project's, not the folder of the file that imports.
	writeFile(t, filepath.Join(sub, "ORCHESTRA.md"), "@import ../docs/a.md")
	if got := store.LazyOrchestra(sub); got != "INSIDE" {
		t.Errorf("a subfolder may import from the project: %q", got)
	}
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "@import docs/a.md")
	if got, _ := FindProjectInstructions(root); !strings.HasPrefix(got, "INSIDE") {
		t.Errorf("import inside the project: %q", got)
	}
}

// A file that cannot be read is reported without saying where the project is.
func TestImport_ReadErrorsHidePaths(t *testing.T) {
	setHome(t, t.TempDir())
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "docs", "a.md"), "x")
	writeFile(t, filepath.Join(root, "ORCHESTRA.md"), "@import nothing.md\n@import docs")

	got := NewStore(root, "", DefaultConfig()).sliceLayer(layerOrchestra, 4096)

	for _, want := range []string{
		"@import nothing.md (import error: file not found)",
		"@import docs (import error: cannot read the file)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in %q", want, got)
		}
	}
	if strings.Contains(got, root) {
		t.Errorf("the note gives the path away: %q", got)
	}
}
