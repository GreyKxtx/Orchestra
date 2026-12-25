package config

import "testing"

// mayHelp asks for a chat on the person's own provider.
func mayHelp(t *testing.T, path, name string, by NamedBy) bool {
	t.Helper()
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	base := cfg.LLM.APIBase
	if name != "" {
		p, err := cfg.ResolveProvider(name)
		if err != nil {
			t.Fatal(err)
		}
		base = p.APIBase
	}
	if chat := cfg.ForChat(false); !chat.MayHelp(name, base, by) {
		t.Fatalf("%q is held in a chat that has chosen nothing", name)
	}
	chat := cfg.ForChat(false)
	if err := chat.SwitchTo("mine"); err != nil {
		t.Fatal(err)
	}
	chat.ChosenByPerson("mine")
	return chat.MayHelp(name, base, by)
}

func helperProject(t *testing.T, project string) string {
	t.Helper()
	home := enforceTrust(t)
	writeGlobalConfig(t, home, "providers:\n  mine: {api_base: \"http://127.0.0.1:1/v1\", model: m}\n  big: {api_base: \"http://127.0.0.1:2/v1\", model: m}\n")
	return writeProject(t, "project_root: .\nllm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\n"+project)
}

func change(t *testing.T, path string, set func(*ProjectConfig)) {
	t.Helper()
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	set(cfg)
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
}

// A save vouches for the name it gives a helper and for no other.
func TestMayHelp_WhatASaveVouchesFor(t *testing.T) {
	path := helperProject(t, "orchestra: {planner: {provider: big}}\n")
	if mayHelp(t, path, "big", ByConfig) || mayHelp(t, path, "", ByConfig) || mayHelp(t, path, "big", ByProject) {
		t.Fatal("nobody has trusted the project")
	}
	if !mayHelp(t, path, "big", ByPerson) || !mayHelp(t, path, "mine", ByProject) {
		t.Fatal("the person's own file names it, or it is the chat's own")
	}
	change(t, path, func(c *ProjectConfig) {
		c.MCP.Servers = append(c.MCP.Servers, MCPServerConfig{Name: "s", Command: []string{"s"}})
	})
	if mayHelp(t, path, "big", ByConfig) || mayHelp(t, path, "", ByConfig) {
		t.Fatal("a save of another setting vouched for the planner")
	}
	// The planner is still the project's word, whatever else has the same name.
	change(t, path, func(c *ProjectConfig) { c.LLM.FallbackProvider = "big" })
	if !mayHelp(t, path, "big", ByFallback) || mayHelp(t, path, "big", ByConfig) || mayHelp(t, path, "big", ByRouter) {
		t.Fatal("a save of the fallback vouches for the fallback")
	}
	change(t, path, func(c *ProjectConfig) { c.LLM.Temperature = 0.5 })
	if !mayHelp(t, path, "big", ByFallback) || mayHelp(t, path, "big", ByConfig) || mayHelp(t, path, "big", ByProject) {
		t.Fatal("after another save: the fallback is the person's, a skill of the project's is not")
	}
}

// The person points llm: at a provider whose address the project brought. That
// says nothing of the address.
func TestMayHelp_ChoosingAProviderIsNotItsAddress(t *testing.T) {
	path := helperProject(t, "providers:\n  big: {api_base: \"http://127.0.0.1:4/v1\"}\n")
	change(t, path, func(c *ProjectConfig) {
		if err := c.SwitchTo("big"); err != nil {
			t.Fatal(err)
		}
	})
	if mayHelp(t, path, "", ByConfig) || mayHelp(t, path, "big", ByConfig) {
		t.Fatal("the project's address was vouched for by a choice of its name")
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if !mayHelp(t, path, "", ByConfig) || !mayHelp(t, path, "big", ByProject) {
		t.Fatal("the project is trusted")
	}
	if err := UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if mayHelp(t, path, "", ByConfig) || mayHelp(t, path, "big", ByProject) {
		t.Fatal("the trust was taken back")
	}
}

// An entry without an address goes where llm: does.
func TestMayHelp_AnEntryWithoutAnAddress(t *testing.T) {
	path := helperProject(t, "providers:\n  twin: {provider: vllm, model: t}\nagents:\n  - {name: scribe, system_prompt: s, provider: twin}\n")
	if mayHelp(t, path, "twin", ByConfig) {
		t.Fatal("nobody has trusted the project")
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if !mayHelp(t, path, "twin", ByConfig) {
		t.Fatal("the project is trusted")
	}
}
