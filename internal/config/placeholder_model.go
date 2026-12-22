package config

import (
	"strings"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// InitPlaceholderModel is the model `orchestra init` used to write into every
// new project, whether or not anything served it.
const InitPlaceholderModel = "qwen2.5-coder-7b"

// dropInitPlaceholder forgets the placeholder where it cannot be a choice: at
// a vendor that serves only its own models. A project was left on Anthropic
// with qwen2.5-coder-7b, because Settings carried the placeholder over to the
// provider picked after it, and every turn asked Anthropic for a model it
// does not have. The model is then unset, as one never picked is; a save
// writes it out.
//
// Anywhere else it may have been chosen — LM Studio on this machine, on a
// machine down the hall or behind a tunnel — and stays: asking the address
// alone took it away on every Load from everyone whose server was not on
// localhost.
func (c *ProjectConfig) dropInitPlaceholder() {
	if placeholderAtVendor(c.LLM) {
		c.LLM.Model = ""
	}
	for name, p := range c.Providers {
		if placeholderAtVendor(p) {
			p.Model = ""
			c.Providers[name] = p
		}
	}
}

func placeholderAtVendor(l LLMConfig) bool {
	if !strings.EqualFold(strings.TrimSpace(l.Model), InitPlaceholderModel) {
		return false
	}
	base := scopedBase(l.APIBase, "")
	for _, vendor := range llmpkg.ProviderCatalog {
		// "Cloud" are the vendors' own APIs; a "Gateway" serves the models of
		// others, and Azure, which has no default address, any deployment.
		if vendor.Category == "Cloud" && vendor.DefaultAPIBase != "" && scopedBase(vendor.DefaultAPIBase, "") == base {
			return true
		}
	}
	return false
}
