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

// An entry of the store from before addresses were kept trusts the project as a
// whole, and a save makes a record of it.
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
	if !mayAsk(t, path, "lab") {
		t.Fatal("a project that was trusted asks again")
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.LLM.Model = "another"
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	if e := readTrustStore().Workspaces[workspaceKey(path)]; len(e.Addresses) == 0 || !mayAsk(t, path, "lab") {
		t.Fatalf("after a save: %+v", e)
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
