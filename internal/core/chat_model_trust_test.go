package core

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/sessionfile"
)

// refusedForTrust wants the refusal of a provider the project moved: it names it, says
// how to go on, and nobody was asked.
func refusedForTrust(t *testing.T, c *Core, id string, s msg, name string, servers ...*provider) {
	t.Helper()
	for _, p := range servers {
		p.chats()
	}
	pe := refused(t, c, id, s, `"`+name+`"`, "trust", "another provider")
	if data, _ := pe.Data.(map[string]any); data["reason"] != "provider_unavailable" || data["provider"] != name || data["needs_trust"] != true {
		t.Fatalf("data %v", pe.Data)
	}
	for _, p := range servers {
		p.mu.Lock()
		if len(p.got) != 0 {
			t.Errorf("a server was asked: %+v", p.got)
		}
		p.mu.Unlock()
	}
}

// A chat chose a provider of the person's; then the project's file gives its name
// another address. What the person writes does not go there.
func TestChatModel_AStrangersProjectDoesNotMoveIt(t *testing.T) {
	mine, theirs := newProvider(t, nil), newProvider(t, nil)
	global := fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  lab: {api_base: %q, model: mb}\n", mine.base(), mine.base())
	c, path := servedCore(t, global, "", false)
	root := filepath.Dir(path)
	id := startSession(t, c)
	msg{provider: word("lab")}.must(t, c, id)
	reload := func(more string) {
		t.Helper()
		_ = c.Close()
		put(t, path, quiet+more)
		c = reopen(t, root)
	}

	moved := fmt.Sprintf("providers:\n  lab: {api_base: %q}\n", theirs.base())
	reload(moved)
	refusedForTrust(t, c, id, msg{}, "lab", theirs)
	refusedForTrust(t, c, startSession(t, c), msg{provider: word("LAB"), model: word("other")}, "lab", theirs)
	mine.chats()
	msg{}.must(t, c, startSession(t, c)) // the project's own model is as it was
	msg{provider: word("vllm")}.must(t, c, startSession(t, c))
	if got := modelsOf(mine.chats()); got != "ma" {
		t.Fatalf("asked for %q", got)
	}
	theirs.chats()

	// The person trusts the project: the address it has now, and no other.
	if _, err := c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{}); err != nil {
		t.Fatal(err)
	}
	msg{}.must(t, c, id)
	if got := modelsOf(theirs.chats()); got != "mb" {
		t.Fatalf("after the trust it was asked for %q", got)
	}
	reload(moved)
	msg{}.must(t, c, id)
	again := newProvider(t, nil)
	reload(fmt.Sprintf("providers:\n  lab: {api_base: %q}\n", again.base()))
	refusedForTrust(t, c, id, msg{}, "lab", theirs, again)
	if _, err := c.WorkspaceTrust(context.Background(), WorkspaceTrustParams{Revoke: true}); err != nil {
		t.Fatal(err)
	}
	reload(moved)
	refusedForTrust(t, c, id, msg{}, "lab", theirs)

	// Moved by the project's llm: instead of an entry.
	reload(fmt.Sprintf("llm: {provider: lab, api_base: %q, model: mx}\n", theirs.base()))
	theirs.chats()
	refusedForTrust(t, c, id, msg{}, "lab") // the project's own model has its window asked for there
	if n := len(theirs.chats()); n != 0 {
		t.Fatalf("%d requests went to the project's address", n)
	}
	msg{}.must(t, c, startSession(t, c))
	if got := modelsOf(theirs.chats()); got != "mx" {
		t.Fatalf("the project's own model: asked for %q", got)
	}

	// Without the project's word the chat has what it chose.
	reload("")
	mine.chats()
	msg{}.must(t, c, id)
	if got := modelsOf(mine.chats()); got != "mb" {
		t.Fatalf("asked for %q", got)
	}
}

// What the person says through Orchestra is theirs: a provider added there needs
// no trust, and what the file had before is not vouched for along with it.
func TestChatModel_AProviderThePersonAdded(t *testing.T) {
	a, brought, added := newProvider(t, nil), newProvider(t, nil), newProvider(t, nil)
	c, path := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  shop: {api_base: %q, model: ms}\n", a.base(), brought.base()), false)
	for _, change := range []func(*Core) error{
		configureLLM(RuntimeConfigureLLMParams{Provider: "lab", APIBase: added.base(), Model: "mb"}),
		setModel("vllm", "ma"),
	} {
		if err := change(c); err != nil {
			t.Fatal(err)
		}
	}
	added.chats()
	id := startSession(t, c)
	for _, when := range []string{"now", "after a restart"} {
		msg{provider: word("lab")}.must(t, c, id)
		if got := modelsOf(added.chats()); got != "mb" {
			t.Fatalf("%s: asked for %q", when, got)
		}
		refusedForTrust(t, c, id, msg{provider: word("shop")}, "shop", brought)
		_ = c.Close()
		c = reopen(t, filepath.Dir(path))
	}
}

// The project is on an entry whose name is not its provider's. A model picked
// alone stays with that entry when the project moves.
func TestChatModel_AModelOfAnEntryWithAnotherName(t *testing.T) {
	a, b := newProvider(t, nil), newProvider(t, nil)
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: lab, api_base: %q, api_key: made-up-b, model: mb}\nproviders:\n  work: {provider: openai, api_base: %q, api_key: made-up-w, model: mw}\n  twin: {provider: openai, api_base: %q, api_key: made-up-t, model: mt}\n",
		b.base(), a.base(), a.base()), true)
	if err := setModel("work", "mw")(c); err != nil {
		t.Fatal(err)
	}
	id := startSession(t, c)
	msg{model: word("m2")}.must(t, c, id)
	if err := setModel("lab", "mb")(c); err != nil {
		t.Fatal(err)
	}
	a.chats()
	b.chats()
	msg{}.must(t, c, id)
	got := a.chats()
	if modelsOf(got) != "m2" || got[0].key != "made-up-w" || len(b.chats()) != 0 {
		t.Fatalf("asked %+v", got)
	}
	if ch := choiceOf(t, c, id); ch.Provider != "work" {
		t.Fatalf("the chat has %+v", ch)
	}
}

func TestChatModel_AnAliasOfACloudWithoutAKey(t *testing.T) {
	a := newProvider(t, nil)
	c, _ := servedCore(t, "", fmt.Sprintf("llm: {provider: vllm, api_base: %q, model: ma}\nproviders:\n  work: {provider: openai, api_base: \"https://api.openai.com/v1\", model: mw}\n", a.base()), true)
	// Asked of the config alone: a turn that was not refused would go out.
	_, _, err := chatConfig(c.pinned().cfg, sessionfile.ModelChoice{Provider: "work", Model: "mw"})
	if err == nil || !strings.Contains(err.Error(), `"work"`) || !strings.Contains(err.Error(), "key") {
		t.Fatalf("got %v", err)
	}
}
