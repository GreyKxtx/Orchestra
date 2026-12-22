package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/config"
)

// linkDir makes link a directory link to target: a junction on Windows, which
// needs no privilege.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// apply.patch_dir comes with the repository. Pointed outside it, an export
// wrote there and then pruned the user's own .patch files.
func TestPatchDirOfAProjectStaysInTheProject(t *testing.T) {
	cases := map[string]func(t *testing.T, repo, mine string) string{
		"parent":   func(*testing.T, string, string) string { return "../mine" },
		"absolute": func(_ *testing.T, _, mine string) string { return filepath.ToSlash(mine) },
		"link": func(t *testing.T, repo, mine string) string {
			linkDir(t, mine, filepath.Join(repo, "out"))
			return "out"
		},
		"below a link": func(t *testing.T, repo, mine string) string {
			linkDir(t, mine, filepath.Join(repo, "out"))
			return "out/new"
		},
	}
	for name, dirFor := range cases {
		for _, trusted := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				base := t.TempDir()
				repo, mine := filepath.Join(base, "repo"), filepath.Join(base, "mine")
				users := []string{"user0.patch", "user1.patch", "user2.patch", "user3.patch", "user4.patch"}
				for _, d := range []string{repo, mine} {
					if err := os.MkdirAll(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				for _, n := range users {
					if err := os.WriteFile(filepath.Join(mine, n), []byte("mine"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				cfgPath := filepath.Join(repo, ".orchestra.yml")
				if err := os.WriteFile(cfgPath, []byte("project_root: .\napply:\n  output: patch\n  patch_dir: \""+dirFor(t, repo, mine)+"\"\nretention:\n  patches: 2\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if trusted {
					if _, err := config.TrustWorkspace(cfgPath); err != nil {
						t.Fatal(err)
					}
				}
				cfg, err := config.Load(cfgPath)
				if err != nil {
					t.Fatal(err)
				}
				c := &Core{workspaceRoot: repo, cfg: cfg}
				path, err := c.writeAgentPatch("", &agent.Result{})
				if err == nil || !strings.Contains(err.Error(), "apply.patch_dir") {
					t.Errorf("exported to %q, err %v; want a refusal that names apply.patch_dir", path, err)
				}
				if got := dirNames(t, mine); !slices.Equal(got, users) {
					t.Errorf("the user's directory holds %v, want %v", got, users)
				}

				// The caller's own path is the caller's choice.
				own := filepath.Join(mine, "asked-for.patch")
				if got, err := c.writeAgentPatch(own, &agent.Result{}); err != nil || got != own {
					t.Errorf("an explicit path was refused: %q %v", got, err)
				}
			})
		}
	}
}

func TestPatchExportKeepsWhatItDidNotWrite(t *testing.T) {
	repo := t.TempDir()
	dir := filepath.Join(repo, "patches")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"user0.patch", "user1.patch", "user2.patch", "orchestra-20200101T000000.patch"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := &Core{workspaceRoot: repo, cfg: &config.ProjectConfig{Apply: config.ApplyConfig{PatchDir: "patches"}, Retention: config.RetentionConfig{Patches: 1}}}
	path, err := c.writeAgentPatch("", &agent.Result{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Base(path), "user0.patch", "user1.patch", "user2.patch"}
	if got := dirNames(t, dir); !slices.Equal(got, want) {
		t.Fatalf("left %v, want %v", got, want)
	}
}

// A run that cannot export is refused before the model is paid for it.
func TestPatchDirIsCheckedBeforeTheTurn(t *testing.T) {
	c := &Core{coreState: newCoreState(), workspaceRoot: t.TempDir(), cfg: &config.ProjectConfig{Apply: config.ApplyConfig{Output: "patch", PatchDir: "../mine"}}}
	_, err := c.AgentRun(t.Context(), AgentRunParams{Query: "q"})
	if err == nil || !strings.Contains(err.Error(), "apply.patch_dir") {
		t.Fatalf("err = %v, want a refusal that names apply.patch_dir", err)
	}
}

// A checkpoint is a file in the project: the patch path in it is not the
// caller's word, unlike the one in the request.
func TestResumedPatchPathStaysInTheProject(t *testing.T) {
	c := &Core{workspaceRoot: t.TempDir()}
	outside := filepath.Join(t.TempDir(), "x.patch")
	if got, err := c.resumedPatchPath("", outside); err == nil {
		t.Errorf("a checkpoint's path outside the project was taken: %q", got)
	}
	if got, err := c.resumedPatchPath(outside, "in.patch"); err != nil || got != outside {
		t.Errorf("the request's own path: %q %v", got, err)
	}
	if got, err := c.resumedPatchPath("", "out/in.patch"); err != nil || got != "out/in.patch" {
		t.Errorf("a path inside the project: %q %v", got, err)
	}
	if got, err := c.resumedPatchPath("", ""); err != nil || got != "" {
		t.Errorf("no path: %q %v", got, err)
	}
}
