package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// prefsApp is an app over a project of its own, with the trust check on.
func prefsApp(t *testing.T, projectConfig string) (*App, string) {
	t.Helper()
	store, path := testStore(t)
	t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "enforce")
	if err := os.WriteFile(path, []byte(projectConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	a, _ := testCoreApp(t)
	a.cfgStore = store
	return a, path
}

func loadPrefs(t *testing.T, path string) *config.ProjectConfig {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

const plainProject = "project_root: .\nllm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\n"

// Shift+Tab is the user's own choice for their machine: it is remembered for
// the next start, asks for no trust, and leaves the committed config alone.
func TestShellSwitchIsRememberedOutsideTheProject(t *testing.T) {
	a, path := prefsApp(t, plainProject)

	a.cycleShellPerms()
	cfg := loadPrefs(t, path)
	if !cfg.ShellAllowed(path) {
		t.Fatal("shell · allow is forgotten on the next start")
	}
	if tr := cfg.Trust(); !tr.Trusted {
		t.Fatalf("the user's own switch asks for trust: %+v", tr)
	}
	if got, _ := os.ReadFile(path); string(got) != plainProject {
		t.Fatalf("the switch changed the project's config:\n%s", got)
	}

	a.cycleShellPerms()
	if loadPrefs(t, path).ShellAllowed(path) {
		t.Fatal("shell · ask is forgotten on the next start")
	}
}

// A project with the key an earlier version wrote: the first toggle moves the
// choice to the user's state and takes the key — and the prompt — away.
func TestShellSwitchMovesOutOfTheProject(t *testing.T) {
	a, path := prefsApp(t, plainProject+"ui:\n  allow_exec: true\n")
	if cfg := loadPrefs(t, path); cfg.ShellAllowed(path) || cfg.Trust().Trusted {
		t.Fatalf("the project's key is in effect untrusted: %+v", cfg.Trust())
	}
	a.cycleShellPerms()
	cfg := loadPrefs(t, path)
	if !cfg.ShellAllowed(path) || !cfg.Trust().Trusted {
		t.Fatalf("allowed %v, trust %+v", cfg.ShellAllowed(path), cfg.Trust())
	}
	if got, _ := os.ReadFile(path); strings.Contains(string(got), "allow_exec") {
		t.Fatalf("the key is still in the project:\n%s", got)
	}
}

// Changing the theme is not a word about the shell.
func TestThemeChangeDoesNotSetTheShellSwitch(t *testing.T) {
	a, path := prefsApp(t, plainProject)
	a.allowExec = true // --allow-exec, for this run
	a.cycleTheme()
	cfg := loadPrefs(t, path)
	if cfg.ShellAllowed(path) {
		t.Fatal("cycling the theme made --allow-exec permanent")
	}
	if cfg.UI.Theme == "" {
		t.Fatal("the theme was not saved")
	}
}
