package llm

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func factsOf(t *testing.T, base, raw string) string {
	t.Helper()
	var m RemoteModel
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	f := m.Facts(base)
	out, _ := json.Marshal(map[string]any{"n": f.Name, "in": f.PriceIn, "out": f.PriceOut, "v": f.Vision, "t": f.Tools, "r": f.Reasoning, "l": f.Local})
	return string(out)
}

func TestFacts(t *testing.T) {
	const nothing = `{"in":null,"l":true,"n":"","out":null,"r":null,"t":null,"v":null}`
	for name, tc := range map[string]struct{ base, raw, want string }{
		"a local model with a hosted one's name": {"http://localhost:1234/v1", `{"id":"gpt-4o"}`, nothing},
		"a server of the own network":            {"http://192.168.1.7:8000/v1", `{"id":"x"}`, nothing},
		"a tunnel":                               {"https://box.example.dev/v1", `{"id":"gpt-4o"}`, `{"in":null,"l":null,"n":"","out":null,"r":null,"t":null,"v":null}`},
		"the snapshot's": {"https://api.openai.com/v1", `{"id":"gpt-4o"}`,
			`{"in":2.5,"l":false,"n":"GPT-4o","out":10,"r":false,"t":true,"v":true}`},
		"a hosted model nobody knows": {"https://api.openai.com/v1", `{"id":"made-up"}`, `{"in":null,"l":false,"n":"","out":null,"r":null,"t":null,"v":null}`},
		"the provider's own words": {"https://openrouter.ai/api/v1",
			`{"id":"a/made-up","name":"Made Up","pricing":{"prompt":"0.000003","completion":"0"},"architecture":{"input_modalities":["text"]},"supported_parameters":["tools"]}`,
			`{"in":3,"l":false,"n":"Made Up","out":0,"r":false,"t":true,"v":false}`},
		"a price that depends":   {"https://openrouter.ai/api/v1", `{"id":"a/made-up","pricing":{"prompt":"-1","completion":"-1"}}`, `{"in":null,"l":false,"n":"","out":null,"r":null,"t":null,"v":null}`},
		"other shapes":           {"http://localhost/v1", `{"id":"x","name":7,"pricing":[1],"architecture":"moe","supported_parameters":{}}`, nothing},
		"a price of other units": {"http://localhost/v1", `{"id":"x","pricing":{"input":3,"output":4}}`, nothing},
	} {
		t.Run(name, func(t *testing.T) {
			if got := factsOf(t, tc.base, tc.raw); got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
	var free RemoteModel
	free.ID = "gpt-4o:free"
	if f := free.Facts("https://openrouter.ai/api/v1"); f.PriceIn != nil {
		t.Fatalf("a free variant has the price of the paid one: %v", *f.PriceIn)
	}
}

func TestFallback_TellsTheCallThatSwitched(t *testing.T) {
	c := NewFallbackClient(&scriptedClient{err: &UnreachableError{Endpoint: "http://u:made-up-secret@h/v1", Err: errors.New("refused")}}, "vllm", &scriptedClient{label: "b"}, "lab")
	var heard []string
	under := func(who string) context.Context {
		return WithSwitchObserver(context.Background(), func(from, to, why string) {
			heard = append(heard, who+" "+from+" "+to+" "+why)
		})
	}
	for _, who := range []string{"first", "second"} {
		if _, err := c.Complete(under(who), CompleteRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(heard) != 1 || heard[0] != "first vllm lab unreachable" {
		t.Fatalf("heard %q", heard)
	}
}
