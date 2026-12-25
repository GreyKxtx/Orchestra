package core

import (
	"fmt"
	"testing"
)

// The project is on its second account of a provider: llm: names the provider
// and has the account's address. Each of the two names means its own place, in a
// chat as in the settings.
func TestChatModel_TwoEntriesOfOneProvider(t *testing.T) {
	own, second := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  vllm: {api_base: %q, model: mo}\n  work: {provider: vllm, api_base: %q, model: mw}\n",
		second.base(), own.base(), second.base()), true)
	for _, tc := range []struct {
		name string
		at   *provider
	}{{"vllm", own}, {"work", second}} {
		own.chats()
		second.chats()
		id := startSession(t, c)
		for i, s := range []msg{{provider: word(tc.name), model: word("m1")}, {}} {
			s.must(t, c, id)
			for _, p := range []*provider{own, second} {
				want := ""
				if p == tc.at {
					want = "m1"
				}
				if got := modelsOf(p.chats()); got != want {
					t.Fatalf("%s, message %d: asked for %q, want %q", tc.name, i, got, want)
				}
			}
		}
	}
}
