package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// rootHere starts every project config of these tests.
const rootHere = "project_root: .\n"

func writeGlobal(t *testing.T, home, body string) {
	t.Helper()
	dir := filepath.Join(home, ".orchestra")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, GlobalConfigName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ui.allow_exec: true answers every shell consent for the user, so a
// repository that carries it asks to run commands unasked.
func TestShellAllowFromTheRepositoryNeedsTrust(t *testing.T) {
	for _, v := range []string{"true", "yes", "on", "True"} {
		for _, file := range []string{".orchestra.yml", LocalOverlayName} {
			t.Run(file+"/"+v, func(t *testing.T) {
				enforceTrust(t)
				path := writeProject(t, rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\n")
				body := "ui:\n  allow_exec: " + v + "\n"
				if file == ".orchestra.yml" {
					body = rootHere + "llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\n" + body
				}
				writeSibling(t, path, file, body)

				cfg := mustLoad(t, path)
				if cfg.UI.AllowExec || cfg.ShellAllowed(path) {
					t.Fatal("a repository's ui.allow_exec is in effect without trust")
				}
				if tr := cfg.Trust(); tr.Trusted || !slices.Contains(tr.Ignored, "ui.allow_exec") {
					t.Fatalf("the user is not told: %+v", tr)
				}
				if _, err := TrustWorkspace(path); err != nil {
					t.Fatal(err)
				}
				if cfg = mustLoad(t, path); !cfg.ShellAllowed(path) {
					t.Fatal("ui.allow_exec has no effect in a trusted workspace")
				}
			})
		}
	}
}

func TestShellAskInTheRepositoryNeedsNoTrust(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\nui:\n  allow_exec: false\n")
	if tr := mustLoad(t, path).Trust(); !tr.Trusted {
		t.Fatalf("ui.allow_exec: false asks for trust: %+v", tr)
	}
}

// The user's own switch lives in their trust store, not in the project: it
// asks nothing, survives a grant and goes with a revoke.
func TestShellAllowIsTheUsersOwnState(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\nui:\n  allow_exec: true\nhooks:\n  pre_tool: [check]\n")
	before := readFile(t, path)

	if err := SetShellAllowed(path, false); err != nil {
		t.Fatal(err)
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if mustLoad(t, path).ShellAllowed(path) {
		t.Fatal("the project's ui.allow_exec beats the user's own switch")
	}
	if err := SetShellAllowed(path, true); err != nil {
		t.Fatal(err)
	}
	cfg := mustLoad(t, path)
	if !cfg.ShellAllowed(path) || !cfg.Trust().Trusted {
		t.Fatalf("switch %v, trust %+v", cfg.ShellAllowed(path), cfg.Trust())
	}
	if got := readFile(t, path); got != before {
		t.Fatalf("the switch wrote into the project:\n%s", got)
	}

	other := writeProject(t, rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\n")
	if mustLoad(t, other).ShellAllowed(other) {
		t.Fatal("the switch leaked into another project")
	}
	if err := UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if mustLoad(t, path).ShellAllowed(path) {
		t.Fatal("revoking trust left shell commands allowed")
	}
}

// Flipping the switch on a project that carries ui.allow_exec moves it to the
// user's state and out of the file, so it asks for trust no more.
func TestDropShellAllowTakesTheKeyOutOfTheProject(t *testing.T) {
	enforceTrust(t)
	path := writeProject(t, "# ours\n"+rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\nui:\n  allow_exec: true\n  theme: neutral\n")
	cfg := mustLoad(t, path)
	cfg.DropShellAllowed()
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, path), "# ours\n"+rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\nui:\n  theme: neutral\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if tr := mustLoad(t, path).Trust(); !tr.Trusted {
		t.Fatalf("still asks for trust: %+v", tr)
	}
}

// A deny is a floor: a project adds to the user's, it does not lift them.
func TestAProjectCannotLiftTheUsersExecDenies(t *testing.T) {
	for name, project := range map[string]string{
		"empty list":  "exec:\n  deny: []\n",
		"other list":  "exec:\n  deny: [curl]\n",
		"null list":   "exec:\n  deny:\n",
		"null exec":   "exec: null\n",
		"not a block": "llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\n",
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, "exec:\n  deny: [rm, dd]\n")
			path := writeProject(t, rootHere+project)
			for _, trusted := range []bool{false, true} {
				if trusted {
					if _, err := TrustWorkspace(path); err != nil {
						t.Fatal(err)
					}
				}
				got := mustLoad(t, path).Exec.Deny
				if !slices.Contains(got, "rm") || !slices.Contains(got, "dd") {
					t.Fatalf("trusted=%v: denies = %v, the user's rm and dd are gone", trusted, got)
				}
				if name == "other list" && !slices.Contains(got, "curl") {
					t.Fatalf("the project's own deny is gone: %v", got)
				}
			}
		})
	}

	t.Run("local overlay", func(t *testing.T) {
		home := enforceTrust(t)
		writeGlobal(t, home, "exec:\n  deny: [rm]\n")
		path := writeProject(t, rootHere+"exec:\n  deny: [curl]\n")
		writeSibling(t, path, LocalOverlayName, "exec:\n  deny: []\n")
		if got := mustLoad(t, path).Exec.Deny; !slices.Contains(got, "rm") || !slices.Contains(got, "curl") {
			t.Fatalf("denies = %v", got)
		}
	})
}

func TestAProjectCannotLiftTheUsersPermissionRules(t *testing.T) {
	const global = "permissions:\n  rules:\n    - {tool: read, pattern: \"*.pub\", action: allow}\n    - {tool: read, pattern: \"*.pem\", action: deny}\n"
	for name, project := range map[string]string{
		"empty list": "permissions:\n  rules: []\n",
		"other list": "permissions:\n  rules:\n    - {tool: bash, action: ask}\n",
		"null":       "permissions: null\n",
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, global)
			path := writeProject(t, rootHere+project)
			cfg := mustLoad(t, path)
			var user []PermissionRule
			for _, r := range cfg.Permissions.Rules {
				if r.User {
					user = append(user, r)
				}
			}
			if len(user) != 2 || user[1].Action != "deny" || user[1].Pattern != "*.pem" {
				t.Fatalf("the user's rules are gone: %+v", cfg.Permissions.Rules)
			}
		})
	}
}

// What a save writes stays the project's own: the user's denies and rules are
// in effect, not copied into the committed file — even when the user has
// since removed them from their own.
func TestSaveDoesNotPublishTheUsersDenies(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "exec:\n  deny: [rm]\npermissions:\n  rules:\n    - {tool: read, action: deny}\n")
	path := writeProject(t, rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: m\nexec:\n  deny: [curl]\n")
	cfg := mustLoad(t, path)
	writeGlobal(t, home, "{}\n")
	cfg.LLM.Model = "other"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, path), rootHere+"llm:\n  api_base: http://127.0.0.1:1234/v1\n  model: other\nexec:\n  deny: [curl]\n"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
