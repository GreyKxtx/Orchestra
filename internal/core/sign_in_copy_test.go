package core

import (
	"fmt"
	"strings"
	"testing"
)

// A sign-in of the user's own file stays there: whatever is chosen or typed, the
// project's file gets no copy of the command, short words or long.
func TestSave_ASignInOfTheUsersIsNotCopied(t *testing.T) {
	key := func(provider, key, model string) func(*Core) error {
		return configureLLM(RuntimeConfigureLLMParams{Provider: provider, APIKey: key, Model: model})
	}
	for name, steps := range map[string][]func(*Core) error{
		"a key for another, then for it":    {key("openai", "made-up-o", "o"), key("gate", "made-up-g", "g")},
		"a key for it":                      {key("gate", "made-up-g", "g")},
		"a key for it, not chosen":          {key("gate", "made-up-g", "")},
		"chosen, a key for it":              {setModel("gate", "g"), key("gate", "made-up-g", "g")},
		"a key for another, chosen, a key":  {key("openai", "made-up-o", "o"), setModel("gate", "g"), key("gate", "made-up-g", "g")},
		"a key for it, another, back again": {key("gate", "made-up-g", "g"), setModel("openai", "o"), setModel("gate", "g")},
	} {
		for _, project := range []string{"", "llm: {provider: gate, model: m}\n", "llm: {provider: openai, model: m}\n"} {
			for _, command := range []string{"[made-up-command, --secret, made-up-inner]", "[mytool, tok1]"} {
				t.Run(fmt.Sprint(name, project, command), func(t *testing.T) {
					c, path := coreOver(t, "providers:\n  gate: {api_base: \"http://127.0.0.1:9/v1\", auth: {token_command: "+command+"}}\n",
						map[string]string{".orchestra.yml": "project_root: .\n" + project})
					for i, step := range steps {
						before := text(t, path)
						err := step(c)
						now := text(t, path)
						if strings.Contains(now, "token_command") {
							t.Fatalf("step %d (%v):\n%s", i, err, now)
						}
						if err != nil && now != before {
							t.Fatalf("step %d was refused (%v) and written:\n%s", i, err, now)
						}
						if err != nil && !strings.Contains(err.Error(), "~/.orchestra/config.yml") {
							t.Errorf("step %d: the refusal does not say where the sign-in is: %v", i, err)
						}
					}
				})
			}
		}
	}
}
