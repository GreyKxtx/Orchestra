package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Whatever a project holds, trusting it leaves nothing to ask about: a question
// that a yes does not end would come at every start.
func TestTrustReport_AYesEndsTheQuestion(t *testing.T) {
	global := "llm: {provider: openai, api_key: made-up}\nproviders:\n  lab: {api_base: \"http://127.0.0.1:1/v1\", model: m}\n  bare: {model: m}\n"
	for name, project := range map[string]string{
		"an entry without an address":        "llm: {provider: shop, model: m}\nproviders:\n  shop: {model: m}\n",
		"one in use, with its own address":   "llm: {provider: shop, model: m}\nproviders:\n  shop: {api_base: \"http://127.0.0.1:2/v1\"}\n",
		"llm at another place than its own":  "llm: {provider: shop, api_base: \"http://127.0.0.1:3/v1\", model: m}\nproviders:\n  shop: {api_base: \"http://127.0.0.1:2/v1\"}\n",
		"an entry under another name":        "llm: {provider: openai, api_base: \"http://127.0.0.1:3/v1\", model: m}\nproviders:\n  Work: {provider: openai, api_base: \"http://127.0.0.1:2/v1\"}\n  more: {provider: openai}\n",
		"names in capitals, and numbers":     "llm: {provider: VLLM, api_base: \"http://127.0.0.1:3/v1\", model: m, fallback_provider: LAB}\nproviders:\n  \"123\": {api_base: \"http://127.0.0.1:2/v1\"}\nauto_router: {enabled: true, provider: 123}\n",
		"a variable for an address":          "llm: {provider: vllm, api_base: \"${NO_SUCH_VARIABLE}\", model: m}\nproviders:\n  shop: {api_base: \"http://127.0.0.1:${NO_SUCH_VARIABLE}/v1\"}\n",
		"a fallback nobody has":              "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m, fallback_provider: nobody}\n",
		"the person's entry, no address":     "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\norchestra: {planner: {provider: bare}}\n",
		"models of tiers alone":              "llm: {api_base: \"http://127.0.0.1:3/v1\", model: m}\norchestra: {tiers: [{name: micro, models: [a, b]}]}\n",
		"embeddings of a provider":           "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\nembed: {provider: shop, model: e}\nproviders:\n  shop: {api_base: \"http://127.0.0.1:2/v1\"}\n",
		"embeddings of llm's":                "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\nembed: {model: e}\n",
		"embeddings of a provider with none": "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m}\nembed: {provider: nobody, model: e}\n",
		"a fast model":                       "llm: {provider: vllm, api_base: \"http://127.0.0.1:3/v1\", model: m, router: {enabled: true, fast_provider: fast}}\nproviders:\n  fast: {model: f}\n",
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "enforce")
			t.Setenv("ORCHESTRA_TRUST_STORE", filepath.Join(home, "trusted.json"))
			if err := os.MkdirAll(filepath.Dir(GlobalConfigPath()), 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), ".orchestra.yml")
			for file, body := range map[string]string{GlobalConfigPath(): global, path: "project_root: .\n" + project} {
				if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			files := []FileHelper{{"a skill", "lab"}, {"another", ""}, {"a third", "nobody"}}
			before, err := TrustReport(path, files)
			if err != nil || before.Trusted || len(before.Ignored) == 0 {
				t.Fatalf("before: %+v %v", before, err)
			}
			if got := strings.Join(before.Ignored, " "); strings.Contains(got, "127.0.0.1") || strings.Contains(got, "NO_SUCH") || strings.Contains(got, "another") || strings.Contains(got, "a third") {
				t.Fatalf("an address is named: %s", got)
			}
			if _, err := TrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if after, err := TrustReport(path, files); err != nil || !after.Trusted || len(after.Ignored) > 0 {
				t.Fatalf("after: %+v %v", after, err)
			}
			if err := UntrustWorkspace(path); err != nil {
				t.Fatal(err)
			}
			if again, err := TrustReport(path, files); err != nil || strings.Join(again.Ignored, ",") != strings.Join(before.Ignored, ",") {
				t.Fatalf("taken back: %+v %v", again, err)
			}
		})
	}
}
