package llm

import (
	"net/url"
	"strings"
)

// ProviderRegistry holds the default LLM config and named provider overrides.
type ProviderRegistry struct {
	Default LLMConfig
	Named   map[string]LLMConfig
}

// NewProviderRegistry builds a registry from project-level llm + providers maps.
func NewProviderRegistry(defaultLLM LLMConfig, named map[string]LLMConfig) ProviderRegistry {
	return ProviderRegistry{Default: defaultLLM, Named: named}
}

// FindProvider returns a named providers: entry.
func (r ProviderRegistry) FindProvider(name string) (LLMConfig, bool) {
	if r.Named == nil {
		return LLMConfig{}, false
	}
	cfg, ok := r.Named[name]
	if !ok {
		return LLMConfig{}, false
	}
	// One without an address goes to that of the main provider when it is the
	// same one, else to its own default.
	if strings.TrimSpace(cfg.APIBase) == "" {
		main := strings.TrimSpace(r.Default.Provider)
		if main != "" && (strings.EqualFold(name, main) || strings.EqualFold(strings.TrimSpace(cfg.Provider), main)) {
			cfg.APIBase = r.Default.APIBase
		} else {
			cfg.APIBase = DefaultAddress(cfg.Provider, name)
		}
	}
	return cfg, true
}

// DefaultAddress is the catalogue's address of the first of names it knows, ""
// when it has none.
func DefaultAddress(names ...string) string {
	for _, name := range names {
		if cat, ok := FindCatalogProvider(strings.TrimSpace(name)); ok && cat.DefaultAPIBase != "" {
			return cat.DefaultAPIBase
		}
	}
	return ""
}

// ResolveProviderConfig returns LLM credentials for a catalog key or named providers: entry.
func ResolveProviderConfig(reg ProviderRegistry, key string) (LLMConfig, CatalogEntry, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return reg.Default, CatalogEntry{}, true
	}
	if named, ok := reg.FindProvider(key); ok {
		if strings.TrimSpace(named.Provider) == "" {
			named.Provider = key
		}
		cat, _ := FindCatalogProvider(key)
		return named, cat, true
	}
	cat, catOK := FindCatalogProvider(key)
	if !catOK {
		return LLMConfig{}, CatalogEntry{}, false
	}
	cfg := LLMConfig{Provider: key, APIBase: cat.DefaultAPIBase}
	if strings.EqualFold(key, strings.TrimSpace(reg.Default.Provider)) {
		cfg = reg.Default
		cfg.Provider = key
	}
	if strings.TrimSpace(cfg.APIBase) == "" {
		cfg.APIBase = cat.DefaultAPIBase
	}
	return cfg, cat, true
}

// KeyRequired reports whether requests to a provider at base need a key. The
// catalogue says so for the provider's own cloud; at an address of one's own (a
// local server, a proxy) none is asked for. A provider without one address of
// its own (azure, cloudflare) is that cloud wherever it is.
func KeyRequired(cat CatalogEntry, base string) bool {
	if !cat.NeedsKey {
		return false
	}
	base = strings.TrimSpace(base)
	if base == "" || cat.EndpointEditable || cat.DefaultAPIBase == "" {
		return true
	}
	own, err := url.Parse(base)
	cloud, cloudErr := url.Parse(cat.DefaultAPIBase)
	if err != nil || cloudErr != nil || own.Hostname() == "" {
		return true
	}
	return strings.EqualFold(own.Hostname(), cloud.Hostname())
}

// ProviderConfigured reports whether credentials exist for probe/list_models.
func ProviderConfigured(cat CatalogEntry, cfg LLMConfig) bool {
	base := strings.TrimSpace(cfg.APIBase)
	if base == "" {
		base = cat.DefaultAPIBase
	}
	if base == "" {
		return false
	}
	if KeyRequired(cat, base) && strings.TrimSpace(cfg.APIKey) == "" {
		return false
	}
	return true
}

// ProviderDisplayName returns a human label for a provider key.
func ProviderDisplayName(key string, cat CatalogEntry, named bool) string {
	if named {
		return key + " (named)"
	}
	if cat.Name != "" {
		return cat.Name
	}
	return key
}
