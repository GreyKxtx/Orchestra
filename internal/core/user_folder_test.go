package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// newUserFolderRig is a project the user's own Orchestra folder lies in: the
// home folder itself when home is ".", else a folder of the project.
func newUserFolderRig(t *testing.T, home string) *pendingRig {
	t.Helper()
	r := newPendingRig(t, map[string]string{"free.md": "free\n"})
	t.Setenv("HOME", filepath.Join(r.root, home))
	t.Setenv("USERPROFILE", filepath.Join(r.root, home))
	t.Setenv("ORCHESTRA_TRUST_STORE", "")
	r.put(filepath.Join(home, ".orchestra", config.GlobalConfigName), "backlog:\n  prefix: ABC\n")
	path := filepath.Join(r.root, ".orchestra.yml")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	off := false
	cfg.Exec.Confirm = &off
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	r.restart()
	start, err := r.c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	r.sid = start.SessionID
	return r
}

// The user's own Orchestra folder holds the settings, the trust and the keys of
// this computer. A project it lies in changes none of it.
func TestUserFolder_InTheProject(t *testing.T) {
	for _, home := range []string{".", "users/one"} {
		t.Run(home, func(t *testing.T) {
			r := newUserFolderRig(t, home)
			dir := filepath.ToSlash(filepath.Join(home, ".orchestra"))
			settings, trust, skill := dir+"/config.yml", dir+"/trusted-workspaces.json", dir+"/skills/x/SKILL.md"
			t.Setenv("ORCHESTRA_BACKLOG_HELPER", settings+"=forged\n"+trust+"=forged\n")
			for name, steps := range map[string][]scriptStep{
				"write":             {writeCall(trust, "forged\n")},
				"a skill":           {writeCall(skill, "forged\n")},
				"edit":              {editCall(settings, "ABC", "XYZ")},
				"fs.delete":         {call("fs.delete", map[string]string{"path": settings})},
				"the folder":        {callWith("fs.delete", map[string]any{"path": dir, "recursive": true})},
				"fs.rename":         {call("fs.rename", map[string]string{"path": "free.md", "new_path": trust})},
				"fs.rename, it all": {call("fs.rename", map[string]string{"path": dir, "new_path": "gone"})},
				"final.patches":     {patchAnswer(`{"type":"file.write_atomic","path":"` + trust + `","content":"forged\n","conditions":{"must_not_exist":true}}`)},
				"bash":              {helperCall()},
			} {
				for _, apply := range []bool{false, true} {
					if apply && name == "bash" {
						continue // nothing stops a command that writes to the disk at once
					}
					t.Run(name+map[bool]string{true: ", applying"}[apply], func(t *testing.T) {
						defer func(outer *testing.T) { r.t = outer }(r.t)
						r.t = t
						_, _ = r.send(SessionMessageParams{Apply: apply}, steps...)
						r.wantDisk(settings, "backlog:\n  prefix: ABC\n")
						r.wantDisk("free.md", "free\n")
						r.wantNoFile(trust)
						r.wantNoFile(skill)
						r.wantPending(nil)
					})
				}
			}
			// What a project keeps in its own folder is written as ever.
			r.message(SessionMessageParams{Apply: true}, writeCall(".orchestra/plans/a.md", "ours\n"), writeCall("free.md.txt", "ours\n"))
			r.wantDisk(".orchestra/plans/a.md", "ours\n")
			r.wantDisk("free.md.txt", "ours\n")
		})
	}
}

func TestProjectRecords_WhereTheUsersFilesAre(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ORCHESTRA_TRUST_STORE", "")
	t.Setenv("ORCHESTRA_LSP_CACHE", "")
	owns := func(root, path string) bool {
		_, ok := ProjectRecords(root, filepath.Join(root, ".orchestra.yml"), config.DefaultConfig(root)).Owns(path)
		return ok
	}
	if owns(root, ".orchestra/config.yml") || owns(root, ".orchestra/skills/x/SKILL.md") {
		t.Error("the user's folder is elsewhere, and the project's own is taken for it")
	}
	if !owns(filepath.Join(home, ".orchestra"), "config.yml") {
		t.Error("the folder itself is opened as a project")
	}
	t.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(root, "conf", "trust.json"))
	t.Setenv("ORCHESTRA_LSP_CACHE", filepath.Join(root, "servers"))
	for path, want := range map[string]bool{"conf/trust.json": true, "conf/other.json": false, "servers/gopls/gopls.exe": true, "src/a.go": false} {
		if owns(root, path) != want {
			t.Errorf("%s is a record: %v", path, !want)
		}
	}
	// The folder in the home is a link into the project.
	kept := filepath.Join(root, "dotfiles", "orch")
	if err := os.MkdirAll(kept, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(kept, filepath.Join(home, ".orchestra")); err != nil {
		if strings.Contains(err.Error(), "privilege") {
			t.Skip("symlinks need a privilege here")
		}
		t.Fatal(err)
	}
	if !owns(root, "dotfiles/orch/config.yml") || owns(root, "dotfiles/vimrc") {
		t.Error("the user's folder is not found behind its link")
	}
}
