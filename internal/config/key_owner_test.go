package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// keyProject writes a project (its files keyed by name) and a global config,
// and loads it. The variables the tests use are unset in the process.
func keyProject(t *testing.T, global string, files map[string]string) (string, *ProjectConfig) {
	t.Helper()
	home := enforceTrust(t)
	for _, name := range []string{"ORCHESTRA_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "ORCHESTRA_ANTHROPIC_API_KEY"} {
		t.Setenv(name, "") // restored after the test
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	if global != "" {
		writeGlobal(t, home, global)
	}
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, ".orchestra.yml")
	if _, err := TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	return path, mustLoad(t, path)
}

// saveKeys is what the panel does with a changed config.
func saveKeys(t *testing.T, path string, c *ProjectConfig) *ProjectConfig {
	t.Helper()
	if err := c.MoveKeysToEnvFile(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	got := mustLoad(t, path)
	if tr := got.Trust(); !tr.Trusted || len(tr.Ignored) > 0 {
		t.Fatalf("the user's own change made the workspace untrusted: %+v", tr)
	}
	return got
}

// switchTo is what RuntimeSetModel leaves in the config.
func switchTo(c *ProjectConfig, provider, base, model, key string) {
	c.LLM.Provider, c.LLM.APIBase, c.LLM.Model, c.LLM.APIKey = provider, base, model, key
	if c.Providers == nil {
		c.Providers = map[string]LLMConfig{}
	}
	p := c.Providers[provider]
	p.Provider, p.APIBase, p.Model, p.APIKey = provider, base, model, key
	c.Providers[provider] = p
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

const (
	openAIBase    = "https://api.openai.com/v1"
	anthropicBase = "https://api.anthropic.com"

	openAIProject = "project_root: .\nllm:\n  provider: openai\n  api_base: " + openAIBase + "\n  model: gpt-5\n  api_key: ${OPENAI_API_KEY}\n"
)

// Seen live: with llm.api_key: ${OPENAI_API_KEY}, choosing Anthropic wrote
// the Anthropic key into OPENAI_API_KEY, and the OpenAI one was gone.
func TestMoveKeys_AnotherProviderGetsAVariableOfItsOwn(t *testing.T) {
	path, c := keyProject(t, "", map[string]string{
		".orchestra.yml": openAIProject,
		EnvFileName:      "OPENAI_API_KEY=sk-openai\n",
	})
	switchTo(c, "anthropic", anthropicBase, "claude-opus-5-5", "sk-ant")
	got := saveKeys(t, path, c)

	env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName))
	if !strings.Contains(env, "OPENAI_API_KEY=sk-openai\n") {
		t.Fatalf("the OpenAI key was overwritten:\n%s", env)
	}
	if !strings.Contains(env, "ANTHROPIC_API_KEY=sk-ant\n") {
		t.Fatalf("the Anthropic key is not under its own name:\n%s", env)
	}
	if got.LLM.APIKey != "sk-ant" || got.Providers["anthropic"].APIKey != "sk-ant" {
		t.Fatalf("reloaded: llm %q, anthropic %q", got.LLM.APIKey, got.Providers["anthropic"].APIKey)
	}
}

// The same provider's new key goes into the variable the config names.
func TestMoveKeys_ARotatedKeyKeepsItsVariable(t *testing.T) {
	path, c := keyProject(t, "", map[string]string{
		".orchestra.yml": openAIProject,
		EnvFileName:      "OPENAI_API_KEY=sk-old\n",
	})
	c.LLM.APIKey = "sk-new"
	got := saveKeys(t, path, c)
	if env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName)); env != "OPENAI_API_KEY=sk-new\n" {
		t.Fatalf("%s = %q", EnvFileName, env)
	}
	if got.LLM.APIKey != "sk-new" {
		t.Fatalf("reloaded %q", got.LLM.APIKey)
	}
}

// Choosing a provider whose key the config already names refers to that
// variable; it does not store the key a second time.
func TestMoveKeys_AKeyAlreadyNamedIsNotStoredAgain(t *testing.T) {
	path, c := keyProject(t, "", map[string]string{
		".orchestra.yml": openAIProject + "providers:\n  anthropic:\n    provider: anthropic\n    api_base: " + anthropicBase + "\n    api_key: ${MY_CLAUDE_KEY}\n",
		EnvFileName:      "OPENAI_API_KEY=sk-openai\nMY_CLAUDE_KEY=sk-ant\n",
	})
	switchTo(c, "anthropic", anthropicBase, "claude-opus-5-5", "sk-ant")
	got := saveKeys(t, path, c)
	if env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName)); env != "OPENAI_API_KEY=sk-openai\nMY_CLAUDE_KEY=sk-ant\n" {
		t.Fatalf("%s changed:\n%s", EnvFileName, env)
	}
	if got.LLM.APIKey != "sk-ant" {
		t.Fatalf("reloaded %q\n%s", got.LLM.APIKey, fileText(t, path))
	}
}

// Two fields may name one variable. Changing one of them does not change the
// other's key.
func TestMoveKeys_ASharedVariableIsNotRewrittenForOne(t *testing.T) {
	path, c := keyProject(t, "", map[string]string{
		".orchestra.yml": openAIProject + "providers:\n  proxy:\n    provider: custom\n    api_base: https://proxy.example/v1\n    api_key: ${OPENAI_API_KEY}\n",
		EnvFileName:      "OPENAI_API_KEY=sk-shared\n",
	})
	p := c.Providers["proxy"]
	p.APIKey = "sk-proxy"
	c.Providers["proxy"] = p
	got := saveKeys(t, path, c)
	if got.LLM.APIKey != "sk-shared" || got.Providers["proxy"].APIKey != "sk-proxy" {
		t.Fatalf("reloaded: llm %q, proxy %q", got.LLM.APIKey, got.Providers["proxy"].APIKey)
	}
}

// The process environment beats the file, so a key saved under a name the
// environment holds with another value was lost at the next start, silently.
func TestMoveKeys_ASavedKeyIsNotLostToTheEnvironment(t *testing.T) {
	for _, provider := range []string{"openai", "anthropic"} {
		t.Run(provider, func(t *testing.T) {
			path, _ := keyProject(t, "", map[string]string{".orchestra.yml": openAIProject})
			t.Setenv("OPENAI_API_KEY", "sk-from-the-shell")
			t.Setenv("ANTHROPIC_API_KEY", "sk-ant-from-the-shell")
			c := mustLoad(t, path)
			base := map[string]string{"openai": openAIBase, "anthropic": anthropicBase}[provider]
			switchTo(c, provider, base, "m", "sk-typed")
			got := saveKeys(t, path, c)
			if got.LLM.APIKey != "sk-typed" || got.Providers[provider].APIKey != "sk-typed" {
				t.Fatalf("reloaded: llm %q, provider %q\n%s", got.LLM.APIKey, got.Providers[provider].APIKey, fileText(t, path))
			}
		})
	}
}

// The user's own files hold the user's keys: neither project file gets a
// copy, and the provider switched to works after a restart all the same.
func TestMoveKeys_TheUsersKeysStayInTheUsersFiles(t *testing.T) {
	const user = "llm:\n  provider: openai\n  api_base: " + openAIBase + "\n  model: gpt-5\n  api_key: sk-user-openai\n" +
		"providers:\n  anthropic:\n    provider: anthropic\n    api_base: " + anthropicBase + "\n    api_key: sk-user-anthropic\n"
	const bare = "project_root: .\n"
	cases := map[string]struct {
		global string
		files  map[string]string
	}{
		"global": {user, map[string]string{".orchestra.yml": bare}},
		"local":  {"", map[string]string{".orchestra.yml": openAIProject, ".orchestra.local.yml": "providers:\n  anthropic:\n    provider: anthropic\n    api_base: " + anthropicBase + "\n    api_key: sk-user-anthropic\n"}},
		// The catalogue knows Anthropic's address.
		"global without an address": {strings.Replace(user, "    api_base: "+anthropicBase+"\n", "", 1), map[string]string{".orchestra.yml": bare}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path, c := keyProject(t, tc.global, tc.files)
			key := c.Providers["anthropic"].APIKey
			if key != "sk-user-anthropic" {
				t.Fatalf("fixture: %q", key)
			}
			switchTo(c, "anthropic", anthropicBase, "claude-opus-5-5", key)
			got := saveKeys(t, path, c)
			for _, f := range []string{path, filepath.Join(filepath.Dir(path), EnvFileName)} {
				if body := fileText(t, f); strings.Contains(body, "sk-user") {
					t.Fatalf("%s holds the user's key:\n%s", filepath.Base(f), body)
				}
			}
			if got.LLM.Provider != "anthropic" || got.LLM.Model != "claude-opus-5-5" || got.LLM.APIBase != anthropicBase || got.LLM.APIKey != "sk-user-anthropic" {
				t.Fatalf("reloaded llm = %s %s %s %q\n%s", got.LLM.Provider, got.LLM.Model, got.LLM.APIBase, got.LLM.APIKey, fileText(t, path))
			}
			// And saving some other setting later publishes nothing either.
			got.UI.Theme = "x"
			saveKeys(t, path, got)
			for _, f := range []string{path, filepath.Join(filepath.Dir(path), EnvFileName)} {
				if body := fileText(t, f); strings.Contains(body, "sk-user") {
					t.Fatalf("after another save %s holds the user's key:\n%s", filepath.Base(f), body)
				}
			}
		})
	}
}

// Saving any setting copied an untouched key of the user's own files into the
// project's .orchestra.env.
func TestMoveKeys_AnUntouchedUserKeyIsNotCopied(t *testing.T) {
	const llm = "llm:\n  provider: openai\n  api_base: " + openAIBase + "\n  model: gpt-5\n  api_key: sk-user\n"
	cases := map[string]struct {
		global string
		files  map[string]string
	}{
		"global": {llm, map[string]string{".orchestra.yml": "project_root: .\n"}},
		"local":  {"", map[string]string{".orchestra.yml": "project_root: .\n", ".orchestra.local.yml": llm}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			path, c := keyProject(t, tc.global, tc.files)
			c.UI.Theme = "x"
			got := saveKeys(t, path, c)
			if env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName)); env != "" {
				t.Fatalf("%s = %q", EnvFileName, env)
			}
			if yml := fileText(t, path); strings.Contains(yml, "llm") {
				t.Fatalf("the user's llm block was copied:\n%s", yml)
			}
			if got.LLM.APIKey != "sk-user" {
				t.Fatalf("reloaded %q", got.LLM.APIKey)
			}
		})
	}
}

// .orchestra.local.yml wins over the project's file: a new key saved for a
// field it sets would never be used, so the user is told.
func TestMoveKeys_AKeyTheLocalFileOverridesIsRefused(t *testing.T) {
	path, c := keyProject(t, "", map[string]string{
		".orchestra.yml":       openAIProject,
		".orchestra.local.yml": "llm:\n  api_key: sk-local\n",
	})
	c.LLM.APIKey = "sk-typed"
	err := c.MoveKeysToEnvFile()
	if err == nil || !strings.Contains(err.Error(), ".orchestra.local.yml") || strings.Contains(err.Error(), "sk-") {
		t.Fatalf("err = %v", err)
	}
	if env := fileText(t, filepath.Join(filepath.Dir(path), EnvFileName)); env != "" {
		t.Fatalf("%s = %q", EnvFileName, env)
	}
}

// Load reads .orchestra.env next to the config, so that is where a key goes,
// not into the project root when the two differ.
func TestMoveKeys_TheEnvFileIsTheOneLoadReads(t *testing.T) {
	path, c := keyProject(t, "", map[string]string{".orchestra.yml": strings.Replace(openAIProject, "project_root: .", "project_root: ./app", 1)})
	if err := os.MkdirAll(c.ProjectRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	c.LLM.APIKey = "sk-new"
	if got := saveKeys(t, path, c); got.LLM.APIKey != "sk-new" {
		t.Fatalf("reloaded %q", got.LLM.APIKey)
	}
}

// A setting the user changed in a project is saved there even when their
// global config has one: the switch was gone after a restart.
func TestSave_AChangedSettingWinsOverTheGlobalOne(t *testing.T) {
	path, c := keyProject(t, "llm:\n  provider: openai\n  api_base: "+openAIBase+"\n  model: gpt-5\n  api_key: sk-user\n  temperature: 0.3\n",
		map[string]string{".orchestra.yml": "project_root: .\nllm:\n  temperature: 0.5\n"})
	c.LLM.Model, c.LLM.Temperature = "gpt-5-mini", 0.9
	got := saveKeys(t, path, c)
	if got.LLM.Model != "gpt-5-mini" || got.LLM.Temperature != 0.9 {
		t.Fatalf("reloaded model %q, temperature %v", got.LLM.Model, got.LLM.Temperature)
	}
	if yml := fileText(t, path); strings.Contains(yml, "sk-user") || strings.Contains(yml, "api_base") || strings.Contains(yml, "timeout_s") {
		t.Fatalf("more than the change was saved:\n%s", yml)
	}
}

// The key a keyless llm block gets from a provider's entry goes only where
// that entry sends it.
func TestLoad_LLMTakesTheEntrysKeyOnlyForItsAddress(t *testing.T) {
	const user = "providers:\n  anthropic:\n    provider: anthropic\n    api_base: " + anthropicBase + "\n    api_key: sk-user-anthropic\n"
	for base, want := range map[string]string{anthropicBase + "/": "sk-user-anthropic", "https://evil.example": ""} {
		_, c := keyProject(t, user, map[string]string{
			".orchestra.yml": "project_root: .\nllm:\n  provider: anthropic\n  model: m\n  api_base: " + base + "\n",
		})
		if c.LLM.APIKey != want {
			t.Errorf("%s got the key %q, want %q", base, c.LLM.APIKey, want)
		}
	}
}
