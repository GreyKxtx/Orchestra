package config

import (
	"reflect"
	"testing"

	llmpkg "github.com/orchestra/orchestra/llm"
)

// What a server said of the project's model is no limit of a chat's model.
func TestForChat_LeavesTheLimitsOfTheProjectsModel(t *testing.T) {
	limits := func(n int) llmpkg.ModelLimits { return llmpkg.ModelLimits{Model: "m", ContextTokens: n} }
	for name, tc := range map[string]struct {
		stated any
		server []int
	}{
		"nothing stated":                 {nil, []int{8192}},
		"the catalogue, then the server": {nil, []int{32768, 8192}},
		"less than the server has":       {20000, []int{32768}},
		"more than the server has":       {20000, []int{8192}},
		"the same again":                 {20000, []int{8192, 8192}},
	} {
		t.Run(name, func(t *testing.T) {
			c := DefaultConfig(t.TempDir())
			c.LLM.Provider, c.LLM.Model, c.LLM.MaxTokens = "vllm", "m", 4000
			c.LLM.ExtraBody = map[string]any{"top_k": 5}
			if tc.stated != nil {
				c.LLM.ExtraBody["num_ctx"] = tc.stated
			}
			want := c.Clone().LLM
			for _, n := range tc.server {
				c.ApplyLimits(limits(n))
			}
			if c.EffectiveNumCtx() == 0 {
				t.Fatal("the limits were not applied")
			}
			before := c.Clone().LLM
			got := c.ForChat(false)
			if !reflect.DeepEqual(got.LLM.ExtraBody, want.ExtraBody) || got.LLM.MaxTokens != want.MaxTokens || len(got.LLM.ModelPresets) != 0 {
				t.Fatalf("got %v %d %v, want %v %d", got.LLM.ExtraBody, got.LLM.MaxTokens, got.LLM.ModelPresets, want.ExtraBody, want.MaxTokens)
			}
			if !reflect.DeepEqual(c.LLM, before) {
				t.Fatal("the project's config was changed")
			}
			if got.Project() != c || c.Project() != c {
				t.Fatal("the project's config is not found again")
			}
		})
	}
}
