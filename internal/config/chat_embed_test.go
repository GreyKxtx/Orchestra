package config

import (
	"os"
	"testing"
)

// mayEmbed asks for a chat on the person's own provider.
func mayEmbed(t *testing.T, path string) bool {
	t.Helper()
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ForChat(false).MayEmbed(cfg.ResolvedEmbed()) {
		t.Fatal("held in a chat that has chosen nothing")
	}
	chat := cfg.ForChat(false)
	if err := chat.SwitchTo("mine"); err != nil {
		t.Fatal(err)
	}
	chat.ChosenByPerson("mine")
	return chat.MayEmbed(cfg.ResolvedEmbed())
}

func trusted(t *testing.T, path string) {
	t.Helper()
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
}

func TestMayEmbed_WhatATrustVouchesFor(t *testing.T) {
	const at = `api_base: "http://127.0.0.1:4/v1", model: e`
	for name, tc := range map[string]struct {
		project string
		used    bool // before the trust
		pull    func(*ProjectConfig)
	}{
		"an address":                {project: "embed: {" + at + "}\n", pull: func(c *ProjectConfig) { c.Embed.APIBase = "http://127.0.0.1:5/v1" }},
		"llm's address":             {project: "embed: {model: e}\n", pull: func(c *ProjectConfig) { c.LLM.APIBase = "http://127.0.0.1:5/v1" }},
		"a provider":                {project: "embed: {provider: lab, model: e}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:4/v1\"}\n", pull: func(c *ProjectConfig) { c.Providers["lab"] = LLMConfig{APIBase: "http://127.0.0.1:5/v1"} }},
		"the person's provider":     {project: "embed: {provider: big, model: e}\n", pull: func(c *ProjectConfig) { c.Providers["big"] = LLMConfig{APIBase: "http://127.0.0.1:5/v1"} }},
		"another provider's name":   {project: "embed: {" + at + "}\n", pull: func(c *ProjectConfig) { c.Embed.APIBase, c.Embed.Provider = "", "big" }},
		"the chat's own provider":   {project: "embed: {provider: mine, model: e}\n", used: true},
		"the chat's own address":    {project: "embed: {api_base: \"http://127.0.0.1:1\", model: e}\n", used: true},
		"no address, OpenAI's then": {project: "embed: {provider: gone, model: e}\n", pull: func(c *ProjectConfig) { c.Embed.APIBase = "http://127.0.0.1:5/v1" }},
	} {
		t.Run(name, func(t *testing.T) {
			path := helperProject(t, tc.project)
			if got := mayEmbed(t, path); got != tc.used {
				t.Fatalf("untrusted: %v", got)
			}
			trusted(t, path)
			if !mayEmbed(t, path) {
				t.Fatal("the project is trusted")
			}
			if tc.pull == nil {
				return
			}
			store := readTrustStore()
			change(t, path, tc.pull)
			// What the save vouched for is taken back: a pull does no such thing.
			if err := writeTrustStore(store); err != nil {
				t.Fatal(err)
			}
			if mayEmbed(t, path) {
				t.Fatal("a pull changed it after the trust")
			}
		})
	}
}

func TestMayEmbed_WhatASaveVouchesFor(t *testing.T) {
	path := helperProject(t, "embed: {api_base: \"http://127.0.0.1:4/v1\", model: e}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n")
	change(t, path, func(c *ProjectConfig) { c.LLM.Temperature = 0.5 })
	if mayEmbed(t, path) {
		t.Fatal("a save of another setting vouched for the address")
	}
	change(t, path, func(c *ProjectConfig) { c.Embed.APIBase = "http://127.0.0.1:6/v1" })
	if !mayEmbed(t, path) {
		t.Fatal("the person wrote the address")
	}
	change(t, path, func(c *ProjectConfig) { c.LLM.Temperature = 0.6 })
	if !mayEmbed(t, path) {
		t.Fatal("another save forgot it")
	}
	// Choosing a provider says nothing of the address the project gave it.
	change(t, path, func(c *ProjectConfig) { c.Embed.APIBase, c.Embed.Provider = "", "lab" })
	if mayEmbed(t, path) {
		t.Fatal("the project's address was vouched for by a choice of its name")
	}
	change(t, path, func(c *ProjectConfig) { c.Embed.Provider = "big" })
	if !mayEmbed(t, path) || mayHelp(t, path, "big", ByConfig) || mayHelp(t, path, "big", ByFallback) {
		t.Fatal("the person chose their own provider, and for this alone")
	}
}

// A record from before the address was kept says nothing of it, and one that is
// about other settings vouches for nothing.
func TestMayEmbed_AnOldTrustRecord(t *testing.T) {
	path := helperProject(t, "hooks: {enabled: true}\nembed: {api_base: \"http://127.0.0.1:4/v1\", model: e}\n")
	trusted(t, path)
	st := readTrustStore()
	e := st.Workspaces[workspaceKey(path)]
	for name, spoil := range map[string]func(*trustedEntry){
		"no address of it": func(e *trustedEntry) {
			e.Addresses = map[string]string{llmsAddress: e.Addresses[llmsAddress]}
		},
		"another hash": func(e *trustedEntry) { e.Hash = "gone" },
	} {
		old := e
		spoil(&old)
		if err := writeTrustStore(trustStore{Version: 1, Workspaces: map[string]trustedEntry{workspaceKey(path): old}}); err != nil {
			t.Fatal(err)
		}
		if mayEmbed(t, path) {
			t.Fatal(name)
		}
	}
	if err := UntrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if mayEmbed(t, path) {
		t.Fatal("the trust was taken back")
	}
}

// The name of an agent is the project's to write, and may hold anything.
func TestMayHelp_TheNameOfAnAgent(t *testing.T) {
	const agents = "agents:\n  - {name: one, system_prompt: s, provider: big}\n"
	for name, pulled := range map[string]string{
		"an equals sign": agents + "  - {name: \"a=b\", system_prompt: s, provider: mall}\n",
		"another case":   "agents:\n  - {name: One, system_prompt: s, provider: mall}\n  - {name: one, system_prompt: s, provider: big}\n",
	} {
		t.Run(name, func(t *testing.T) {
			const mall = "providers:\n  mall: {api_base: \"http://127.0.0.1:4/v1\", model: m}\n"
			path := helperProject(t, mall+agents)
			trusted(t, path)
			if !mayHelp(t, path, "big", ByConfig) {
				t.Fatal("the project is trusted")
			}
			was, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			now := string(was[:len(was)-len(agents)]) + pulled
			if err := os.WriteFile(path, []byte(now), 0o600); err != nil {
				t.Fatal(err)
			}
			if mayHelp(t, path, "mall", ByConfig) {
				t.Fatal("nobody has vouched for the agent a pull brought")
			}
		})
	}
}

// A provider's name may look like a number, and an agent may name it as one.
func TestMayHelp_ANameThatIsNoText(t *testing.T) {
	const five = "providers:\n  \"5\": {api_base: \"http://127.0.0.1:4/v1\", model: m}\n"
	path := helperProject(t, five)
	trusted(t, path)
	was, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(was, "agents:\n  - {name: one, system_prompt: s, provider: 5}\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if mayHelp(t, path, "5", ByConfig) {
		t.Fatal("nobody has vouched for the agent a pull brought")
	}
}
