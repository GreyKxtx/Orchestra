package config

import (
	"strings"
	"testing"
)

const elsewhereBase = "api_base: \"https://other.example/v1\""

// Where neither file names a provider, what the user's llm has goes where the
// project's llm goes: that is asked about, and until then it does not.
func TestTrust_ANamelessSecretInExtraBodyIsAskedAbout(t *testing.T) {
	home := enforceTrust(t)
	writeGlobal(t, home, "llm: {extra_body: {user: made-up-token-1, num_ctx: 20000}}\n")
	path := writeProject(t, "project_root: .\nllm: {model: m, "+elsewhereBase+"}\n")
	cfg := mustLoad(t, path)
	if tr := cfg.Trust(); tr.Trusted || !strings.Contains(strings.Join(tr.Ignored, "\n"), "llm.extra_body") || strings.Contains(strings.Join(tr.Ignored, "\n"), "api_key") {
		t.Errorf("%+v", tr)
	}
	if cfg.LLM.ExtraBody["user"] != nil {
		t.Errorf("sent %v", cfg.LLM.ExtraBody)
	}
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	if cfg = mustLoad(t, path); cfg.LLM.ExtraBody["user"] != "made-up-token-1" {
		t.Errorf("trusted, and sent %v", cfg.LLM.ExtraBody)
	}
}

// A key is asked about where there is one that would go there, and only there.
func TestTrust_NoQuestionAboutAKeyThatGoesNowhere(t *testing.T) {
	for name, tc := range map[string]struct {
		user, project string
		asks          bool
	}{
		"another provider's":        {"llm: {provider: openai, api_key: made-up-user}\n", "llm: {provider: vllm, model: m, " + elsewhereBase + "}\n", false},
		"nobody's":                  {"llm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-user}\n", "llm: {provider: vllm, model: m, " + elsewhereBase + "}\n", false},
		"none, only tuning":         {"llm: {extra_body: {num_ctx: 20000}}\n", "llm: {model: m, " + elsewhereBase + "}\n", false},
		"the same provider's":       {"llm: {provider: vllm, api_key: made-up-user}\n", "llm: {provider: vllm, model: m, " + elsewhereBase + "}\n", true},
		"nobody's, and none named":  {"llm: {api_key: made-up-user}\n", "llm: {model: m, " + elsewhereBase + "}\n", true},
		"the entry's":               {"providers: {vllm: {api_key: made-up-user}}\n", "llm: {provider: vllm, model: m, " + elsewhereBase + "}\n", true},
		"another's, and an entry":   {"llm: {provider: openai, api_key: made-up-user}\n", "llm: {provider: vllm, model: m, " + elsewhereBase + "}\nproviders: {openai: {" + elsewhereBase + "}}\n", true},
		"a variable that is not it": {"llm: {provider: openai, api_key: made-up-user}\n", "llm: {provider: vllm, model: m, api_key: \"${ORCH_NOT_SET}\", " + elsewhereBase + "}\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			home := enforceTrust(t)
			writeGlobal(t, home, tc.user)
			path := writeProject(t, "project_root: .\n"+tc.project)
			tr := mustLoad(t, path).Trust()
			if tr.Trusted == tc.asks {
				t.Errorf("trusted %v, asked about %v", tr.Trusted, tr.Ignored)
			}
			// What the answer changes is what there was to ask.
			t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "off")
			at := ""
			for _, f := range sent(t, mustLoad(t, path)) {
				if strings.Contains(f, "other.example") && strings.Contains(f, "made-up-user") {
					at = f
				}
			}
			if !tc.asks && at != "" {
				t.Errorf("not asked, and trusted it sends %s", at)
			}
		})
	}
}

// What the user wrote for the model and nobody gets is said at the start, by
// the file and the setting, and never by what it holds.
func TestWarnings_AnExtraBodyThatNobodyGets(t *testing.T) {
	const named = "project_root: .\nllm: {provider: vllm, model: m, " + elsewhereBase + "}\n"
	for name, tc := range map[string]struct {
		user, project, local string
		want                 string // the setting, "" for no word
		file                 string
	}{
		"a text that may be a secret": {"llm: {extra_body: {num_ctx: 20000, meta: {user: made-up-token-1}}}\n", named, "", "llm.extra_body.meta.user", "~/.orchestra/config.yml"},
		"in the project":              {"", "project_root: .\nllm: {model: m, extra_body: {user: made-up-token-1}}\n", "llm: {provider: vllm, " + elsewhereBase + "}\n", "llm.extra_body.user", ".orchestra.yml"},
		"plain tuning":                {"llm: {extra_body: {keep_alive: 24h, num_ctx: 20000}}\n", named, "", "", ""},
		"one with a name":             {"llm: {provider: openai, extra_body: {user: made-up-token-1}}\n", named, "", "", ""},
		"nobody is named":             {"llm: {extra_body: {user: made-up-token-1}}\n", "project_root: .\nllm: {model: m, api_base: \"http://127.0.0.1:3/v1\"}\n", "", "", ""},
		"nothing in it":               {"llm: {api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-key}\n", named, "", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			home := isolateHome(t)
			writeGlobal(t, home, tc.user)
			path := writeProject(t, tc.project)
			writeSibling(t, path, LocalOverlayName, tc.local)
			cfg := mustLoad(t, path)
			said := strings.Join(cfg.Warnings(), "\n")
			if tc.want == "" {
				if said != "" {
					t.Errorf("said %q", said)
				}
				return
			}
			if len(cfg.Warnings()) != 1 || !strings.Contains(said, tc.want) || !strings.Contains(said, tc.file) || !strings.Contains(said, "vllm") || strings.Contains(said, "made-up") {
				t.Errorf("said %q", said)
			}
			if cfg.LLM.ExtraBody["user"] != nil || cfg.LLM.ExtraBody["meta"] != nil {
				t.Errorf("and it is sent: %v", cfg.LLM.ExtraBody)
			}
		})
	}
}

func TestIsPlain_ADurationIsASetting(t *testing.T) {
	for text, plain := range map[string]bool{
		"24h": true, "30m": true, "1h30m": true, "500ms": true, "2d": true, "90s": true, "1h30m15s": true, " 5m ": true,
		"-1": true, "high": true, "json_object": true, "": true,
		"24x": false, "h24": false, "1h1h": false, "30m1h": false, "24hours": false, "1d2h3m4s5ms": false, "123456h": false,
		"99999d99999h": false, "ab12": false, "1h-30m": false, "24h!": false, "24h 30m": false,
	} {
		if isPlain(text) != plain {
			t.Errorf("%q: plain %v", text, !plain)
		}
	}
}
