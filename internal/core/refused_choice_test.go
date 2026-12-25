package core

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// The words of a refusal are about its reason: a provider that is known and has
// an address is not called one without.
func TestSetModel_ARefusalSaysWhatIsWrong(t *testing.T) {
	c, _ := coreOver(t, "", map[string]string{".orchestra.yml": "project_root: .\nllm: {model: a, api_base: \"http://127.0.0.1:3/v1\", api_key: made-up-key}\n" +
		"providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\"}\n"})
	for provider, want := range map[string]string{"lab": "no `provider:`", "nowhere": "unknown provider"} {
		err := setModel(provider, "x")(c)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "unknown") != (provider == "nowhere") || !strings.Contains(err.Error(), provider) {
			t.Errorf("%s: %v", provider, err)
		}
	}
}

// everything is what a refused change must leave as it was.
func everything(t *testing.T, c *Core, path string) string {
	t.Helper()
	now := c.pinned()
	return fmt.Sprintf("%s\n--\n%s\n--\n%p %p", text(t, path), text(t, filepath.Join(filepath.Dir(path), config.EnvFileName)), now.cfg, now.llmClient)
}

// An address typed for a provider whose entry is in the overlay: in effect, in
// the file, and its key with it by way of the file for keys. Or refused, and
// then nothing has changed, in the files or in the running core.
func TestConfigureLLM_AnAddressOverTheOverlaysProvider(t *testing.T) {
	const (
		overlay = "providers:\n  lab: {api_base: \"http://127.0.0.1:5/v1\", api_key: made-up-lab}\n"
		inUse   = "project_root: .\nllm: {provider: lab, model: a}\n"
		other   = "project_root: .\nllm: {provider: vllm, model: a, api_base: \"http://127.0.0.1:3/v1\", api_key: \"${VLLM_API_KEY}\"}\n"
		there   = "http://127.0.0.1:8/v1"
	)
	for name, tc := range map[string]struct {
		project, local string
		typed          RuntimeConfigureLLMParams
		want           string // in effect, "" when it is refused
		refusal        string
	}{
		"the one in use":           {inUse, overlay, RuntimeConfigureLLMParams{Provider: "lab", APIBase: there}, "", "type the key for that address"},
		"nobody named":             {inUse, overlay, RuntimeConfigureLLMParams{APIBase: there}, "", "type the key for that address"},
		"and a model":              {inUse, overlay, RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, Model: "b"}, "", "type the key for that address"},
		"and a key":                {inUse, overlay, RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, APIKey: "made-up-typed"}, "lab " + there + " a made-up-typed map[]", ""},
		"the project says it too":  {strings.Replace(inUse, "model: a", "model: a, api_base: \"http://127.0.0.1:5/v1\"", 1), overlay, RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, APIKey: "made-up-typed"}, "lab " + there + " a made-up-typed map[]", ""},
		"a variable":               {inUse, strings.Replace(overlay, "made-up-lab", "\"${LAB_K}\"", 1), RuntimeConfigureLLMParams{Provider: "lab", APIBase: there}, "", "type the key for that address"},
		"no key":                   {inUse, strings.Replace(overlay, ", api_key: made-up-lab", "", 1), RuntimeConfigureLLMParams{Provider: "lab", APIBase: there}, "lab " + there + " a  map[]", ""},
		"chosen in the same step":  {other, overlay, RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, Model: "b"}, "", "type the key for that address"},
		"chosen, and a key":        {other, overlay, RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, Model: "b", APIKey: "made-up-typed"}, "lab " + there + " b made-up-typed map[]", ""},
		"kept for later":           {other, overlay, RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, APIKey: "made-up-typed"}, "", "providers.lab.api_"},
		"with a secret of its own": {inUse, strings.Replace(overlay, "api_key", "extra_body: {pin: ab12}, api_key", 1), RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, APIKey: "made-up-typed"}, "", "the extra_body of lab"},
		"chosen, with a secret":    {other, strings.Replace(overlay, "api_key", "extra_body: {pin: ab12}, api_key", 1), RuntimeConfigureLLMParams{Provider: "lab", APIBase: there, Model: "b", APIKey: "made-up-typed"}, "", "the extra_body of lab"},
	} {
		t.Run(name, func(t *testing.T) {
			c, path := coreOver(t, "", map[string]string{".orchestra.yml": tc.project, config.LocalOverlayName: tc.local, config.EnvFileName: "LAB_K=made-up-env\nVLLM_API_KEY=made-up-vllm\n"})
			before := everything(t, c, path)
			err := configureLLM(tc.typed)(c)
			if tc.want == "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) || strings.HasPrefix(tc.refusal, "providers.") && !strings.Contains(err.Error(), config.LocalOverlayName) || strings.Contains(err.Error(), "made-up") {
					t.Errorf("err = %v", err)
				}
				if now := everything(t, c, path); now != before {
					t.Errorf("before:\n%s\nafter:\n%s", before, now)
				}
				// And what comes after it is not refused for its sake.
				if err := setModel("", "z")(c); err != nil {
					t.Errorf("the next save: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := inEffect(c.pinned().cfg); got != tc.want {
				t.Errorf("in effect %s, want %s", got, tc.want)
			}
			holds(t, c, path)
			if got := text(t, path); strings.Contains(got, "made-up") {
				t.Errorf("a key in the shared file:\n%s", got)
			}
			if err := setModel("", "z")(c); err != nil {
				t.Errorf("the next save: %v", err)
			}
			holds(t, c, path)
		})
	}
}
