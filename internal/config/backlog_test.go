package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const backlogTestBase = "project_root: .\ncontext_limit_kb: 50\nllm:\n  api_base: http://localhost:8000/v1\n  model: m\n"

func backlogProject(t *testing.T, project, local, global string) string {
	t.Helper()
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for path, text := range map[string]string{
		filepath.Join(root, ".orchestra.yml"):        backlogTestBase + project,
		filepath.Join(root, LocalOverlayName):        local,
		filepath.Join(home, ".orchestra/config.yml"): global,
	} {
		if text == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(root, ".orchestra.yml")
}

func TestBacklogConfig_BadDirIsNotFatal(t *testing.T) {
	for _, dir := range []string{"../out", "/abs", ".", ".git", ".orchestra/agency"} {
		cfg, err := Load(backlogProject(t, "backlog:\n  dir: "+dir+"\n", "", ""))
		if err != nil || cfg.Backlog.Dir != dir {
			t.Errorf("%s: %v", dir, err)
		}
	}
}

// Saving another setting from a window keeps the section, comments and all.
func TestSave_KeepsBacklogConfig(t *testing.T) {
	section := "backlog:\n  dir: tasks # ours\n  prefix: ORC\n"
	path := backlogProject(t, section, "", "")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LLM.Model = "another"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), section) || !strings.Contains(string(data), "another") {
		t.Errorf("%v\n%s", err, data)
	}
	// And a project that has none gets none.
	path = backlogProject(t, "", "", "")
	if cfg, err = Load(path); err != nil {
		t.Fatal(err)
	}
	cfg.LLM.Model = "another"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "backlog") {
		t.Errorf("a section nobody asked for:\n%s", data)
	}
}

func TestReadBacklog_IsWhatLoadGives(t *testing.T) {
	for name, c := range map[string]struct{ project, local, global string }{
		"none":                {},
		"project":             {project: "backlog: {dir: tasks, prefix: ORC}\n"},
		"local wins":          {project: "backlog: {dir: tasks, prefix: ORC}\n", local: "backlog: {dir: mine}\n"},
		"the user's own":      {global: "backlog: {prefix: ME}\n", project: "backlog: {dir: tasks}\n"},
		"emptied":             {global: "backlog: {dir: x}\n", project: "backlog:\n"},
		"through an anchor":   {project: "x: &b {dir: tasks}\nbacklog: *b\n"},
		"in an untrusted one": {project: "backlog: {dir: tasks}\nhooks:\n  enabled: true\n"},
	} {
		path := backlogProject(t, c.project, c.local, c.global)
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, err := ReadBacklog(path); err != nil || got != cfg.Backlog {
			t.Errorf("%s: %+v, %v; Load says %+v", name, got, err, cfg.Backlog)
		}
	}
	for _, broken := range []string{"backlog: [\n", "backlog: 5\n"} {
		if got, err := ReadBacklog(backlogProject(t, broken, "", "")); err == nil {
			t.Errorf("%q reads as %+v", broken, got)
		}
	}
}
