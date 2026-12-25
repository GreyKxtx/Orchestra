package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// manyProviders is a project with n providers, each with a key of its own.
func manyProviders(tb testing.TB, n int) string {
	tb.Helper()
	home := tb.TempDir()
	tb.Setenv("HOME", home)
	tb.Setenv("USERPROFILE", home)
	path := filepath.Join(tb.TempDir(), ".orchestra.yml")
	var yml, env strings.Builder
	yml.WriteString("project_root: .\nllm: {provider: p00, model: a}\nproviders:\n")
	for i := range n {
		fmt.Fprintf(&yml, "  p%02d: {api_base: \"http://127.0.0.1:%d/v1\", api_key: \"${KEY_%d}\", model: m%d, extra_body: {num_ctx: %d}}\n", i, 3000+i, i, i, 1000+i)
		fmt.Fprintf(&env, "KEY_%d=made-up-key-%d\n", i, i)
	}
	for name, text := range map[string]string{path: yml.String(), filepath.Join(filepath.Dir(path), EnvFileName): env.String()} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	return path
}

// What a settings page does on Save: the check, then the save.
func BenchmarkSave_TwentyFiveProviders(b *testing.B) {
	path := manyProviders(b, 25)
	cfg, err := Load(path)
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; b.Loop(); i++ {
		next, err := cfg.Edit(path)
		if err != nil {
			b.Fatal(err)
		}
		if err := next.SwitchTo(fmt.Sprintf("p%02d", (i+1)%25)); err != nil {
			b.Fatal(err)
		}
		if err := CheckSave(path, next); err != nil {
			b.Fatal(err)
		}
		if err := SaveKeysOut(path, next); err != nil {
			b.Fatal(err)
		}
		cfg = next
	}
}

// Providers that are the same are not rendered again: what comes out is what a
// rendering of all of them gives.
func TestBlockValuesBeside_IsAFullRendering(t *testing.T) {
	like, err := Load(manyProviders(t, 4))
	if err != nil {
		t.Fatal(err)
	}
	values, err := like.blockValues()
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(c *ProjectConfig){
		"nothing":       func(*ProjectConfig) {},
		"a model":       func(c *ProjectConfig) { p := c.Providers["p01"]; p.Model = "other"; c.Providers["p01"] = p },
		"deep in a map": func(c *ProjectConfig) { c.Providers["p02"].ExtraBody["num_ctx"] = 5 },
		"a login source": func(c *ProjectConfig) {
			p := c.Providers["p03"]
			p.TokenSource = func() (string, error) { return "", nil }
			c.Providers["p03"] = p
		},
		"one gone": func(c *ProjectConfig) { delete(c.Providers, "p00") },
		"one more": func(c *ProjectConfig) { c.Providers["new"] = LLMConfig{Model: "n"} },
		"none":     func(c *ProjectConfig) { c.Providers = nil },
		"llm":      func(c *ProjectConfig) { c.LLM.Model = "z" },
	} {
		c := like.Clone()
		change(c)
		got, err := c.blockValuesBeside(like, values)
		if err != nil {
			t.Fatal(err)
		}
		if want, _ := c.blockValues(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
