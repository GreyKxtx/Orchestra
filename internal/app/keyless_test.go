package app_test

import (
	"testing"

	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/config"
)

// A role's provider at an address of its own is not turned away for a key.
func TestAClientForAProviderAtItsOwnAddressNeedsNoKey(t *testing.T) {
	cfg := config.DefaultConfig(t.TempDir())
	cfg.Providers = map[string]config.LLMConfig{"openai": {APIBase: "http://127.0.0.1:9/v1"}}
	if _, _, err := app.ClientFor(cfg, "openai", "m", nil); err != nil {
		t.Fatal(err)
	}
	cfg.Providers = map[string]config.LLMConfig{"openai": {APIBase: "https://api.openai.com/v1"}}
	if _, _, err := app.ClientFor(cfg, "openai", "m", nil); err == nil {
		t.Fatal("the cloud took a request without a key")
	}
}
