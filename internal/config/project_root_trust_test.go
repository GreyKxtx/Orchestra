package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// project_root decides which files the tools read and edit. A repository that
// points it at the parent directory, or anywhere else of the user's, is
// refused until the user trusts it.
func TestProjectRootOutsideTheProjectNeedsTrust(t *testing.T) {
	cases := map[string]func(t *testing.T, dir, outside string) (file, body string){
		"parent": func(*testing.T, string, string) (string, string) { return ".orchestra.yml", "project_root: ..\n" },
		"sibling": func(*testing.T, string, string) (string, string) {
			return ".orchestra.yml", "project_root: ./src/../../x\n"
		},
		"absolute": func(_ *testing.T, _, outside string) (string, string) {
			return ".orchestra.yml", "project_root: \"" + filepath.ToSlash(outside) + "\"\n"
		},
		"local overlay": func(*testing.T, string, string) (string, string) {
			return LocalOverlayName, "project_root: ..\n"
		},
		"link": func(t *testing.T, dir, outside string) (string, string) {
			linkDir(t, outside, filepath.Join(dir, "src"))
			return ".orchestra.yml", "project_root: src\n"
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			path := writeProject(t, rootHere)
			file, body := mk(t, filepath.Dir(path), t.TempDir())
			writeSibling(t, path, file, body)

			cfg, err := Load(path)
			if err == nil {
				t.Fatalf("loaded, with the tools at %s", cfg.ProjectRoot)
			}
			if !strings.Contains(err.Error(), "orchestra trust") || !strings.Contains(err.Error(), "project_root") {
				t.Fatalf("the error does not say what to do: %v", err)
			}
			if st, err := WorkspaceTrustStatus(path); err != nil || st.Trusted || !strings.Contains(strings.Join(st.Ignored, " "), "project_root") {
				t.Fatalf("trust status: %+v %v", st, err)
			}
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err != nil {
				t.Fatalf("still refused after trusting: %v", err)
			}
		})
	}
}

func TestProjectRootInsideTheProjectNeedsNoTrust(t *testing.T) {
	for _, root := range []string{".", "./src", "src/../lib", "not-there-yet", "<dir>", "<dir>/src"} {
		t.Run(root, func(t *testing.T) {
			enforceTrust(t)
			path := writeProject(t, rootHere)
			dir := filepath.Dir(path)
			if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeSibling(t, path, ".orchestra.yml", "project_root: \""+strings.Replace(root, "<dir>", filepath.ToSlash(dir), 1)+"\"\n")
			if tr := mustLoad(t, path).Trust(); !tr.Trusted || tr.Hash != "" {
				t.Fatalf("asks for trust: %+v", tr)
			}
		})
	}
}

// A trusted link that is pointed elsewhere is another place, and asks again.
func TestProjectRootTrustIsForThePlace(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, "project_root: src\n")
	link := filepath.Join(filepath.Dir(path), "src")
	linkDir(t, t.TempDir(), link)
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	linkDir(t, t.TempDir(), link)
	if _, err := Load(path); err == nil {
		t.Fatal("the link now leads elsewhere, and the old yes still covers it")
	}
}
