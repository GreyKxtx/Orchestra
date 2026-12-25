package projectcheck

import (
	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/config"
)

// RulesFor are the rules about the structure of the project at root. Whoever
// judges it, for a person or for a model, takes them from here
// (TestRulesAreBuiltInOnePlace): no two then judge by different ones.
//
// Beside an error are the rules as the settings have them, for a caller that
// goes on without what could not be read.
func RulesFor(root string, a config.ArchitectureConfig) (arch.Rules, error) {
	rules := arch.Rules{Layers: append([]string(nil), a.Layers...)}
	for _, b := range a.Deny {
		rules.Deny = append(rules.Deny, arch.Boundary{From: b.From, To: b.To, Why: b.Why})
	}
	return rules, nil
}
