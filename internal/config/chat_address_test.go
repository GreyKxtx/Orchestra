package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// movedLab is a project whose file moves the user's provider lab, opened by the
// user: more is the rest of its file.
func movedLab(t *testing.T, more string) (path string) {
	t.Helper()
	home := enforceTrust(t)
	writeGlobalConfig(t, home, "providers:\n  lab: {api_base: \"http://127.0.0.1:1/v1\", model: m}\n  far: {api_base: \"${TEST_FAR_BASE}\", model: m}\n")
	return writeProject(t, "project_root: .\nllm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:2/v1\"}\n"+more)
}

func mayAsk(t *testing.T, path, name string) bool {
	t.Helper()
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cfg.ResolveProvider(name)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.ForChat(false).ChatMayAsk(name, p.APIBase, false)
}

func TestChatMayAsk_WhatWasTrustedAndWhatWasSaved(t *testing.T) {
	path := movedLab(t, "hooks: {enabled: true}\n")
	if mayAsk(t, path, "lab") {
		t.Fatal("nobody has trusted the project")
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if !mayAsk(t, path, "lab") || !mayAsk(t, path, "LAB") {
		t.Fatal("the project is trusted")
	}

	// A save of the user's keeps what was trusted, and vouches for what it adds.
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Providers["new"] = LLMConfig{APIBase: "http://127.0.0.1:4/v1", Model: "m"}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lab", "new"} {
		if !mayAsk(t, path, name) {
			t.Fatalf("%s is no longer trusted after a save", name)
		}
	}

	// A pull that moves one of them asks again, though the hooks are the same.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pulled := bytes.Replace(data, []byte("127.0.0.1:2/"), []byte("127.0.0.1:5/"), 1)
	if err := os.WriteFile(path, pulled, 0o600); err != nil {
		t.Fatal(err)
	}
	if mayAsk(t, path, "lab") {
		t.Fatal("the address was moved after the trust")
	}
	// And a save over it says nothing about that address.
	if cfg, err = Load(path); err != nil {
		t.Fatal(err)
	}
	if !cfg.Trust().Trusted {
		t.Fatal("the slice is as it was")
	}
	cfg.LLM.Model = "another"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if mayAsk(t, path, "lab") || !mayAsk(t, path, "new") {
		t.Fatal("a save of another setting vouched for the address a pull brought, or forgot one of the user's")
	}
}

// An entry of the store from before addresses were kept says nothing of where
// the project's providers are: that is asked once.
func TestChatMayAsk_TrustedBeforeAddressesWereKept(t *testing.T) {
	path := movedLab(t, "hooks: {enabled: true}\n")
	st, err := WorkspaceTrustStatus(path)
	if err != nil {
		t.Fatal(err)
	}
	old := trustStore{Version: 1, Workspaces: map[string]trustedEntry{workspaceKey(path): {Hash: st.Hash, TrustedAt: "2026-01-01T00:00:00Z"}}}
	if err := writeTrustStore(old); err != nil {
		t.Fatal(err)
	}
	if mayAsk(t, path, "lab") {
		t.Fatal("the record knows no address, and one was taken for trusted")
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LLM.Model = "another"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if mayAsk(t, path, "lab") {
		t.Fatal("a save of another setting vouched for the project's address")
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if !mayAsk(t, path, "lab") {
		t.Fatal("asked again after the trust")
	}
}

// A save that adds a setting which itself needs trust records a hash. The
// address the project brought is not vouched for by that.
func TestChatMayAsk_ASaveOfAMachineSetting(t *testing.T) {
	for name, stale := range map[string]bool{"no record": false, "a stale record": true} {
		t.Run(name, func(t *testing.T) {
			path := movedLab(t, "")
			if stale {
				old := trustStore{Version: 1, Workspaces: map[string]trustedEntry{workspaceKey(path): {Hash: "gone", Addresses: map[string]string{"lab": "http://127.0.0.1:2"}}}}
				if err := writeTrustStore(old); err != nil {
					t.Fatal(err)
				}
			}
			if mayAsk(t, path, "lab") {
				t.Fatal("nobody has trusted the project")
			}
			cfg, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg.MCP.Servers = append(cfg.MCP.Servers, MCPServerConfig{Name: "mine", Command: []string{"mine"}})
			if err := Save(path, cfg); err != nil {
				t.Fatal(err)
			}
			if cfg, err = Load(path); err != nil || !cfg.Trust().Trusted || cfg.Trust().Hash == "" {
				t.Fatalf("the person's own server is not in effect: %+v, %v", cfg.Trust(), err)
			}
			if mayAsk(t, path, "lab") {
				t.Fatal("a save of an MCP server vouched for the address the project brought")
			}
		})
	}
}

// A trust taken back in another process allows no more than before.
func TestChatMayAsk_RevokedElsewhere(t *testing.T) {
	path := movedLab(t, "hooks: {enabled: true}\n")
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	const brought = "http://127.0.0.1:2/v1"
	if !cfg.ChatMayAsk("lab", brought, false) || cfg.ChatMayAsk("lab", "http://127.0.0.1:7/v1", false) {
		t.Fatal("trusted: the recorded address, and no other")
	}
	if err := UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{brought, "http://127.0.0.1:7/v1"} {
		if cfg.ChatMayAsk("lab", base, false) {
			t.Fatalf("%s may be asked after the trust was taken back", base)
		}
	}
	// What is recorded for other settings than those that were loaded is not
	// about them.
	if err := writeTrustStore(trustStore{Version: 1, Workspaces: map[string]trustedEntry{workspaceKey(path): {Hash: "another", Addresses: map[string]string{"lab": "http://127.0.0.1:2"}}}}); err != nil {
		t.Fatal(err)
	}
	if cfg.ChatMayAsk("lab", brought, false) {
		t.Fatal("vouched for by a record of other settings")
	}
}

// The user's file takes a variable from the user's environment; the project's
// .orchestra.env has no say in where the user's provider is.
func TestChatMayAsk_AVariableOfTheProject(t *testing.T) {
	path := movedLab(t, "")
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), EnvFileName), []byte("TEST_FAR_BASE=http://127.0.0.1:9/v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if mayAsk(t, path, "far") {
		t.Fatal("the project's variable moved the user's provider")
	}
	t.Setenv("TEST_FAR_BASE", "http://127.0.0.1:8/v1")
	if !mayAsk(t, path, "far") {
		t.Fatal("the user's own variable is not enough")
	}
}

func TestChatMayAsk_TheCheckIsOff(t *testing.T) {
	path := movedLab(t, "")
	t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
	if !mayAsk(t, path, "lab") {
		t.Fatal("the check is off")
	}
}

// The hash of settings the project no longer has says nothing about the
// addresses it has now.
func TestChatMayAsk_AStaleRecordVouchesForNothing(t *testing.T) {
	path := movedLab(t, "")
	old := trustStore{Version: 1, Workspaces: map[string]trustedEntry{workspaceKey(path): {Hash: "of-hooks-that-are-gone", TrustedAt: "2026-01-01T00:00:00Z"}}}
	if err := writeTrustStore(old); err != nil {
		t.Fatal(err)
	}
	if mayAsk(t, path, "lab") {
		t.Fatal("trusted by a stale record")
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LLM.Model = "another"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if mayAsk(t, path, "lab") {
		t.Fatal("a save of another setting vouched for the project's address")
	}
}

// An entry without an address of its own goes where a chat that switches to it
// is sent, and that is what the trust covers.
func TestChatMayAsk_AnEntryWithoutAnAddress(t *testing.T) {
	path := movedLab(t, "  twin: {provider: vllm, model: m}\n")
	at := func() (string, *ProjectConfig) {
		cfg, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		chat := cfg.ForChat(false)
		if err := chat.SwitchTo("twin"); err != nil {
			t.Fatal(err)
		}
		return chat.LLM.APIBase, chat
	}
	if base, chat := at(); chat.ChatMayAsk("twin", base, false) {
		t.Fatal("nobody has trusted the project")
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if base, chat := at(); !chat.ChatMayAsk("twin", base, false) {
		t.Fatalf("the project is trusted, and %s is refused", base)
	}
}
