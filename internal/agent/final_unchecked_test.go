package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// A final may bring a file whose syntax cannot be checked, like a write may;
// the user and the next turns are told, once each.
func TestFinal_SaysThatTheSyntaxWasNotChecked(t *testing.T) {
	deep := strings.Repeat("{a:", 5_000) + "1" + strings.Repeat("}", 5_000) + "\n"
	for path, want := range map[string]int{"deep.ts": 1, "deep.txt": 0} {
		v, err := schema.NewValidator()
		if err != nil {
			t.Fatal(err)
		}
		tr, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { tr.Close() })
		said := 0
		about := func(s string) bool {
			return strings.Contains(s, "syntax not checked") && strings.Contains(s, path)
		}
		client := &recordingLLM{steps: []string{`{"patches":[{"path":"` + path + `","type":"file.write_atomic","content":` + jsonString(deep) + `,"conditions":{"must_not_exist":true}}]}`}}
		ag, err := New(client, v, tr, Options{MaxSteps: 3, OnEvent: func(e AgentEvent) {
			if e.Stream.Kind == llm.StreamEventRecoverableError && about(e.Stream.Content) {
				said++
			}
		}})
		if err != nil {
			t.Fatal(err)
		}
		history, res, err := ag.Run(context.Background(), nil, "Add "+path)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Ops) != 1 {
			t.Fatalf("%s is not staged: %+v", path, res)
		}
		noted := 0
		for _, m := range history {
			if m.Role == llm.RoleUser && about(m.Content) {
				noted++
			}
		}
		if said != want || noted != want {
			t.Errorf("%s: said %d times, noted %d, want %d", path, said, noted, want)
		}
	}
}
