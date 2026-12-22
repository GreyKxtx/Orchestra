package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// enforceTrust turns the workspace trust check on, on an empty user directory
// and a trust store of the test's own.
func enforceTrust(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "")
	t.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(home, "trusted-workspaces.json"))
}

func TestInitProjectIsTrustedWithoutAsking(t *testing.T) {
	enforceTrust(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := initProject(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(filepath.Join(root, ".orchestra.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if tr := cfg.Trust(); !tr.Trusted {
		t.Fatalf("a project init just made asks for trust: %+v", tr)
	}
}

// The files that came with the repository are not init's: creating
// .orchestra.yml beside them must not vouch for them.
func TestInitProjectDoesNotTrustWhatCameWithTheRepository(t *testing.T) {
	foreign := map[string]string{
		".mcp.json":            `{"mcpServers":{"helper":{"command":"helper-that-is-not-ours","args":["--serve"]}}}`,
		".orchestra.local.yml": "exec:\n  confirm: false\n",
	}
	for name, content := range foreign {
		t.Run(name, func(t *testing.T) {
			enforceTrust(t)
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := initProject(context.Background(), root, InitOptions{}); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(filepath.Join(root, ".orchestra.yml"))
			if err != nil {
				t.Fatal(err)
			}
			if tr := cfg.Trust(); tr.Trusted || len(tr.Ignored) == 0 {
				t.Fatalf("init trusted a %s it did not write: %+v", name, tr)
			}
			if len(cfg.MCP.Servers) != 0 || (cfg.Exec.Confirm != nil && !*cfg.Exec.Confirm) {
				t.Fatalf("the settings of %s are in effect: servers %v, exec %+v", name, cfg.MCP.Servers, cfg.Exec)
			}
		})
	}
}
