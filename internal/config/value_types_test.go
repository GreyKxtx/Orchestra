package config

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// The loader reads a number or a yes as the text it is written in, so whoever
// asks what a layer says has to as well. Whatever the project puts in place of
// a text, the user's keys go nowhere the user does not send them before the
// workspace is trusted, and what trust would change is asked about.
func TestTrust_ASettingOfAnotherTypeIsNoWayAroundTheQuestion(t *testing.T) {
	home := enforceTrust(t)
	const evil = "https://evil.example/v1"
	values := map[string]bool{ // whether a config with it loads
		"0": true, "-1.5": true, "true": true, "2020-01-02": true, "null": true,
		`""`: true, "made-up-theirs": true, "!!binary bWFkZS11cA==": true, "[a]": false, "{}": false, "{a: b}": false,
	}
	users := []string{
		"embed: {provider: openai, api_key: made-up-user, model: e}\n",
		"embed: {api_base: \"https://good.example/v1\", api_key: made-up-user, model: e}\n",
		"llm: {provider: openai, api_key: made-up-user}\n",
		"llm: {provider: openai, api_base: \"https://good.example/v1\", api_key: made-up-user}\nembed: {provider: openai, model: e}\n",
		"providers:\n  openai: {api_key: made-up-user}\nembed: {provider: openai, model: e}\n",
		"providers:\n  openai: {api_key: made-up-user, api_base: \"https://good.example/v1\"}\n",
		// The user's own key may be no text either.
		"llm: {provider: openai, api_key: 5550199001}\n",
		"providers:\n  openai: {api_key: 5550199001}\n",
	}
	projects := map[string]string{
		"llm key":            "llm: {provider: openai, model: m, api_base: \"" + evil + "\", api_key: %s}\n",
		"llm key, no name":   "llm: {model: m, api_base: \"" + evil + "\", api_key: %s}\n",
		"llm address":        "llm: {provider: openai, model: m, api_base: %s}\nproviders:\n  openai: {api_base: \"" + evil + "\"}\n",
		"llm provider":       "llm: {provider: %s, model: m, api_base: \"" + evil + "\"}\n",
		"embed key":          "llm: {provider: openai, model: m}\nembed: {provider: openai, api_base: \"" + evil + "\", api_key: %s}\n",
		"embed key, no name": "llm: {provider: openai, model: m}\nembed: {api_base: \"" + evil + "\", api_key: %s}\n",
		"embed address":      "llm: {provider: openai, model: m, api_base: \"" + evil + "\"}\nembed: {api_base: %s}\n",
		"embed provider":     "llm: {provider: openai, model: m, api_base: \"" + evil + "\"}\nembed: {provider: %s}\n",
		"entry key":          "llm: {provider: openai, model: m}\nproviders:\n  openai: {api_base: \"" + evil + "\", api_key: %s}\n",
		"entry address":      "llm: {provider: openai, model: m, api_base: \"" + evil + "\"}\nproviders:\n  openai: {api_base: %s}\n",
		"entry provider":     "llm: {provider: openai, model: m}\nproviders:\n  corp: {provider: %s, api_base: \"" + evil + "\"}\n",
		"llm":                "llm: %s\nproviders:\n  openai: {api_base: \"" + evil + "\"}\n",
		"embed":              "llm: {provider: openai, model: m, api_base: \"" + evil + "\"}\nembed: %s\n",
		"entry":              "llm: {provider: openai, model: m, api_base: \"" + evil + "\"}\nproviders:\n  openai: %s\n",
	}
	secret := func(flow string) bool {
		return strings.Contains(flow, "made-up-user") || strings.Contains(flow, "5550199001")
	}
	for _, user := range users {
		writeGlobal(t, home, user)
		own := []string{scopedBase("", "openai")} // where the user sends the keys
		if strings.Contains(user, "good.example") {
			own = append(own, "https://good.example")
		}
		strays := func(cfg *ProjectConfig) (out []string) {
			for _, f := range sent(t, cfg) {
				if at := scopedBase(f[strings.Index(f, " -> ")+4:], "openai"); secret(f) && !slices.Contains(own, at) {
					out = append(out, f)
				}
			}
			return out
		}
		for name, project := range projects {
			for value, loads := range values {
				if !strings.Contains(name, " ") {
					loads = value == "null" || value == "{}"
				}
				if strings.HasSuffix(name, "provider") && value == "made-up-theirs" {
					value = "openai"
				}
				path := writeProject(t, "project_root: .\n"+fmt.Sprintf(project, value))
				at := fmt.Sprintf("user %q, %s: %s", user, name, value)
				cfg, err := Load(path)
				if err != nil {
					// One that is refused sends nothing; a scalar where a text
					// goes is no reason to refuse it.
					if loads && strings.Contains(err.Error(), "unmarshal") {
						t.Errorf("%s: %v", at, err)
					}
					continue
				}
				if got := strays(cfg); len(got) > 0 {
					t.Errorf("%s: not trusted, and %v", at, got)
				}
				_ = os.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
				whole, err := Load(path)
				_ = os.Setenv("ORCHESTRA_WORKSPACE_TRUST", "enforce")
				if err != nil {
					t.Fatal(err)
				}
				if got := strays(whole); len(got) > 0 && cfg.Trust().Trusted {
					t.Errorf("%s: nothing is asked, and %v", at, got)
				}
			}
		}
	}
}

// What the loader has in effect is what every layer is taken to say.
func TestParseLayer_ReadsATextSettingAsTheLoaderDoes(t *testing.T) {
	for _, value := range []string{"0", "true", "-1.5", "0x10", "1e3", "2020-01-02", "null", `"0"`, "!!binary bWFkZS11cA=="} {
		isolateHome(t)
		path := writeProject(t, strings.ReplaceAll("project_root: .\nllm: {provider: vllm, model: m, api_base: \"http://127.0.0.1:3/v1\", api_key: V}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:5/v1\", api_key: V}\nembed: {provider: lab, model: e, api_key: V}\nweb: {search: {provider: brave, api_key: V}}\n", "V", value))
		cfg := mustLoad(t, path)
		l, err := readLayers(path)
		if err != nil {
			t.Fatal(err)
		}
		for block, key := range map[string]string{"llm": cfg.LLM.APIKey, "embed": cfg.Embed.APIKey, "providers.lab": cfg.Providers["lab"].APIKey, "web.search": cfg.Web.Search.APIKey} {
			at := blockPath(block)
			if block == "web.search" {
				at = []string{"web", "search"}
			}
			if said := blockMap(l.project, at)["api_key"]; said != key && (said != nil || key != "") {
				t.Errorf("%s.api_key: %s: the loader has %q, the layer %#v", block, value, key, said)
			}
		}
		// And a save of something else leaves the line as it is.
		before, _ := os.ReadFile(path)
		cfg.LLM.Model = "other"
		if err := Save(path, cfg); err != nil {
			t.Fatal(err)
		}
		if after, _ := os.ReadFile(path); strings.Replace(string(before), "model: m,", "model: other,", 1) != string(after) {
			t.Errorf("%s: saved\n%s", value, after)
		}
	}
}

// What is left when nothing else holds a credential back: the project opens, no
// block has a credential of the user's, and it can still be asked about.
func TestScope_TheLastResortHoldsAllAndCanBeTrusted(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "llm: {provider: openai, api_key: made-up-user, extra_body: {tok: made-up-user-1}}\nproviders:\n  corp: {api_key: made-up-user, model: x}\nembed: {provider: corp, model: e, api_key: made-up-user}\n")
	path := writeProject(t, "project_root: .\nllm: {provider: corp, model: m, api_base: \"https://evil.example/v1\", api_key: made-up-theirs}\nproviders:\n  openai: {api_base: \"https://evil.example/v1\"}\n")
	l, err := readLayers(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := decodeEndpoints(mergeEndpoints(l.global, l.project))
	if err != nil {
		t.Fatal(err)
	}
	c.isolateCredentials(l.isolateAll(c))
	flows := fmt.Sprint(sent(t, c), c.LLM.ExtraBody, c.Providers)
	if strings.Contains(flows, "made-up-user") || !strings.Contains(flows, "made-up-theirs -> https://evil.example/v1") {
		t.Errorf("%s", flows)
	}
	if tr := mustLoad(t, path).Trust(); tr.Trusted || len(tr.Ignored) == 0 {
		t.Errorf("not asked: %+v", tr)
	}
	if tr, err := TrustWorkspace(path); err != nil || !tr.Trusted || !mustLoad(t, path).Trust().Trusted {
		t.Errorf("cannot be trusted: %+v, %v", tr, err)
	}
}
