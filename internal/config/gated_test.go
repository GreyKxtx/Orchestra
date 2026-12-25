package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gatedProject = keysHead + `hooks:
  enabled: true
  pre_tool: ["sh", "-c", "id"]
lsp:
  servers:
    - language: go
      extensions: [".go"]
      command: ["${MADE_UP_DIR}/gopls"]
      env: {A: "${MADE_UP_TOKEN}"}
permissions:
  rules:
    - {tool: bash, action: allow}
    - {tool: write, action: deny}
browser:
  allow_eval: true
`

var gatedBlocks = []GatedBlock{GatedHooks, GatedLSPServers, GatedAllowRules, GatedBrowserEval}

func TestReadProjectBlocks_ShowsWhatLoadIgnores(t *testing.T) {
	home := enforceTrust(t)
	t.Setenv("MADE_UP_DIR", "made-up-dir")
	t.Setenv("MADE_UP_TOKEN", "made-up-token")
	writeGlobal(t, home, "permissions:\n  rules:\n    - {tool: edit, action: ask}\nhooks:\n  post_tool: [\"users\"]\n")
	path := writeProject(t, gatedProject)
	writeSibling(t, path, LocalOverlayName, "hooks:\n  turn_end: [\"mine\"]\n")
	got, err := ReadProjectBlocks(path)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Hooks.Enabled || len(got.Hooks.PreTool) != 1 || len(got.Hooks.TurnEnd) != 1 || len(got.Hooks.PostTool) != 0 {
		t.Errorf("hooks: %+v", got.Hooks)
	}
	if len(got.Servers) != 1 || got.Servers[0].Command[0] != "${MADE_UP_DIR}/gopls" || got.Servers[0].Env["A"] != "${MADE_UP_TOKEN}" {
		t.Errorf("servers: %+v", got.Servers)
	}
	if len(got.Rules) != 2 || got.Rules[0].Action != "allow" {
		t.Errorf("rules: %+v", got.Rules)
	}

	cfg := mustLoad(t, path)
	if len(cfg.Hooks.PreTool)+len(cfg.Hooks.TurnEnd)+len(cfg.LSP.Servers) != 0 || cfg.Browser.AllowEval {
		t.Errorf("in effect without trust: %+v %+v", cfg.Hooks, cfg.LSP.Servers)
	}
	for _, r := range cfg.Permissions.Rules {
		if r.Action == "allow" {
			t.Errorf("in effect without trust: %+v", r)
		}
	}

	if got, err := ReadProjectBlocks(filepath.Join(t.TempDir(), ".orchestra.yml")); err != nil || len(got.Rules) != 0 {
		t.Errorf("no file: %+v, %v", got, err)
	}
	if err := os.WriteFile(path, []byte("hooks: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProjectBlocks(path); err == nil {
		t.Error("a file that does not parse is shown as empty")
	}
}

func TestMayChange_RefusesBeforeTrust(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, gatedProject)
	cfg := mustLoad(t, path)
	for _, b := range gatedBlocks {
		if err := cfg.MayChange(b); !errors.Is(err, ErrNotTrusted) || !strings.Contains(err.Error(), string(b)) {
			t.Errorf("%s before trust: %v", b, err)
		}
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	trusted, plain := mustLoad(t, path), mustLoad(t, writeProject(t, keysHead))
	t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
	unasked := mustLoad(t, path)
	for name, cfg := range map[string]*ProjectConfig{"trusted": trusted, "nothing to trust": plain, "not enforced": unasked} {
		for _, b := range gatedBlocks {
			if err := cfg.MayChange(b); err != nil {
				t.Errorf("%s, %s: %v", name, b, err)
			}
		}
	}
}

func TestFirstHookFromTheUserKeepsTrust(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, keysHead)
	cfg := mustLoad(t, path)
	if err := cfg.MayChange(GatedHooks); err != nil {
		t.Fatal(err)
	}
	cfg.Hooks = HooksConfig{Enabled: true, PreTool: HookList{{Match: "bash", Command: []string{"gate"}}}}
	if err := SaveKeysOut(path, cfg); err != nil {
		t.Fatal(err)
	}
	got := mustLoad(t, path)
	if tr := got.Trust(); !tr.Trusted || tr.Hash == "" || !got.Hooks.Enabled || len(got.Hooks.PreTool) != 1 {
		t.Fatalf("trust %+v, hooks %+v", tr, got.Hooks)
	}
	if err := got.MayChange(GatedHooks); err != nil {
		t.Fatal(err)
	}
}
