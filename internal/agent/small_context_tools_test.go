package agent

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// These tests used to assert the opposite, and the reasoning behind them was
// sound: on a 25k local model the tool schemas are most of what the model is
// charged before it reads a single file — build mode spends 2838 bytes on the
// system prompt and 15939 on schemas — and the ~2.5 KB of parameter prose
// largely restates what the schema's own type, enum and minimum already say.
//
// The suite disagreed. Three rounds of twelve tasks against a 9B model at a
// 25k window: 24/36 with the full schemas, 20/36 without the descriptions.
// The loss was concentrated, not spread — edit-in-large-file was the one
// heavy task that passed all three rounds and then failed all three, every
// time with the model re-searching for text it had already replaced.
//
// So a schema is sent whole at every window size, and the tests below hold
// that. A small window gets fewer of them: the seldom-used tools are named, and
// their schemas are asked for (tool_ondemand.go). tools.CompactSchemasForSmallContext is kept and tested on its
// own: the decision came from a measurement, and a different model or a
// tighter window could reverse it.

func TestSmallContext_WhatIsSentIsSentWhole(t *testing.T) {
	big := &Agent{opts: Options{Mode: ModeBuild, ModelContextTokens: 200000}}
	small := &Agent{opts: Options{Mode: ModeBuild, ModelContextTokens: 25000}}

	full := map[string]string{}
	paramDesc := false
	for _, d := range big.sentToolDefs() {
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		full[d.Function.Name] = string(b)
		paramDesc = paramDesc || strings.Contains(string(d.Function.Parameters), `"description"`)
	}
	if !paramDesc {
		t.Fatal("fixture invalid: the full schemas must carry parameter descriptions")
	}
	sent, byName := small.splitToolDefs()
	if len(byName) == 0 || len(sent)+len(byName) != len(full)+1 {
		t.Errorf("%d sent and %d named, of %d and tool_load", len(sent), len(byName), len(full))
	}
	for _, d := range append(slices.Clone(sent), byName...) {
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if want := full[d.Function.Name]; string(b) != want && d.Function.Name != toolLoad {
			t.Errorf("%s differs in a small window:\n%s\n%s", d.Function.Name, b, want)
		}
	}
}

// A model whose window is unknown (0) is sent everything.
func TestSmallContext_UnknownWindowKeepsTheFullSchemas(t *testing.T) {
	unknown := (&Agent{opts: Options{Mode: ModeBuild}}).sentToolDefs()
	large := (&Agent{opts: Options{Mode: ModeBuild, ModelContextTokens: 200000}}).sentToolDefs()
	if !slices.Equal(namesOf(unknown), namesOf(large)) {
		t.Errorf("with no declared window: %v, want %v", namesOf(unknown), namesOf(large))
	}
}

// The compaction helper is unused by the agent but still correct, and the
// part worth holding is that it never damages a schema: a model reading a
// compacted schema still has to know a parameter's type, its enum values and
// whether it is required. Anyone wiring this back in starts from here.
func TestCompactSchemas_KeepsTheSchemaStructure(t *testing.T) {
	full := (&Agent{opts: Options{Mode: ModeBuild, ModelContextTokens: 200000}}).computeToolDefs()
	compact := tools.CompactSchemasForSmallContext(full)
	if len(compact) != len(full) {
		t.Fatalf("compaction dropped tools: %d vs %d", len(compact), len(full))
	}
	for _, d := range compact {
		if d.Function.Name != "memory_write" {
			continue
		}
		if strings.Contains(string(d.Function.Parameters), `"description"`) {
			t.Error("compaction is supposed to remove the parameter prose")
		}
		var schema map[string]any
		if err := json.Unmarshal(d.Function.Parameters, &schema); err != nil {
			t.Fatalf("compaction produced invalid JSON schema: %v", err)
		}
		props, _ := schema["properties"].(map[string]any)
		typ, _ := props["type"].(map[string]any)
		if typ == nil {
			t.Fatal("memory_write lost its type property")
		}
		if _, ok := typ["enum"]; !ok {
			t.Error("the enum must survive — it is the part the model cannot guess")
		}
		if _, ok := schema["required"]; !ok {
			t.Error("required must survive")
		}
		return
	}
	t.Fatal("fixture invalid: build mode should offer memory_write")
}
