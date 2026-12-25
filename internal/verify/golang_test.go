package verify

import (
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func module(t *testing.T, files map[string]string) Place {
	t.Helper()
	if _, err := osexec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}
	root := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Place{Root: root}
}

func TestGoBuildAndTest_ReadTheOverlay(t *testing.T) {
	at := module(t, map[string]string{
		"go.mod":            "module shop\n\ngo 1.21\n",
		"calc/calc.go":      "package calc\n\nfunc Add(a, b int) int { return a + b }\n",
		"calc/calc_test.go": "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"wrong sum\")\n\t}\n}\n",
	})
	if c := GoBuild(t.Context(), at, "./calc", ""); !c.OK || c.Skip || c.Name != NameGoBuild || c.Path != "./calc" {
		t.Errorf("build of the disk: %+v", c)
	}
	if c := GoTest(t.Context(), at, "./calc", ""); !c.OK || c.Skip || c.Name != NameGoTest {
		t.Errorf("tests of the disk: %+v", c)
	}

	overlay, cleanup, err := WriteGoOverlay(at.Root, map[string]string{
		"calc/calc.go": "package calc\n\nfunc Add(a, b int) int { return a - b }\n",
		"notes.md":     "not a Go file",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c := GoBuild(t.Context(), at, "./calc", overlay); !c.OK {
		t.Errorf("build of the overlay: %+v", c)
	}
	if c := GoTest(t.Context(), at, "./calc", overlay); c.OK || !strings.Contains(c.Detail, "wrong sum") {
		t.Errorf("tests of the overlay: %+v", c)
	}
	cleanup()
	if _, err := os.Stat(filepath.Dir(overlay)); !os.IsNotExist(err) {
		t.Errorf("the overlay's folder is still there: %v", err)
	}
}

func TestChecks_SkipWhatTheProjectHasNot(t *testing.T) {
	at := Place{Root: t.TempDir()}
	for _, tc := range []struct {
		got  Check
		want string
	}{
		{GoBuild(t.Context(), at, ".", ""), "no go.mod"},
		{GoTest(t.Context(), at, ".", ""), "no go.mod"},
		{Typecheck(t.Context(), at), "no tsconfig.json"},
	} {
		if !tc.got.Skip || !tc.got.OK || tc.got.Detail != tc.want {
			t.Errorf("%+v, want it skipped: %s", tc.got, tc.want)
		}
	}
}

func TestGoPackages_OnePerFolder(t *testing.T) {
	got := GoPackages([]string{"main.go", "a/b/x.go", "a/b/y.GO", "./c/z.go", "README.md"})
	slices.Sort(got)
	if want := []string{".", "./a/b", "./c"}; !slices.Equal(got, want) {
		t.Errorf("packages = %v, want %v", got, want)
	}
}
