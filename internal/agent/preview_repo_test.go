package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

var repoTools = []string{"git.commit", "git.checkout", "git.push", "git.worktree.add", "git.worktree.remove", "git.worktree.prune", "gh.pr.create"}

// repoAgent is an agent with consent for commands on a runner as the core makes
// it, with commands in a copy.
func repoAgent(t *testing.T, apply bool, opts Options) *Agent {
	t.Helper()
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	r, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{DryRun: true, BlockExecInDryRun: true, ShadowExec: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	r.SetAllowExecDespiteDryRun(apply)
	opts.AllowExec = true
	a, err := New(&questionLLM{}, v, r, opts)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// A preview refuses what changes the repository for the whole turn, so it does
// not offer it, to a list written by name either. git.branch lists too, and
// stays.
func TestAPreviewIsNotOfferedWhatChangesTheRepository(t *testing.T) {
	listed, err := tools.ResolveToolNamesWithPolicy(append([]string{"read", "bash", "git.branch"}, repoTools...), tools.Capabilities{Exec: true})
	if err != nil {
		t.Fatal(err)
	}
	for name, custom := range map[string][]llm.ToolDef{"a mode": nil, "a list by name": listed} {
		for _, apply := range []bool{false, true} {
			a := repoAgent(t, apply, Options{Mode: ModeBuild, CustomTools: custom})
			for _, tool := range repoTools {
				if a.offersTool(tool) != apply {
					t.Errorf("%s, apply %v: %s offered: %v", name, apply, tool, !apply)
				}
			}
			for _, tool := range []string{"git.branch", "bash", "read"} {
				if !a.offersTool(tool) {
					t.Errorf("%s, apply %v: %s is not offered", name, apply, tool)
				}
			}
		}
	}
}

// A model that calls one all the same hears why, before anybody is asked about
// a call that cannot run.
func TestAPreviewSaysWhyItDoesNotChangeTheRepository(t *testing.T) {
	listed, err := tools.ResolveToolNamesWithPolicy([]string{"read", "git.commit"}, tools.Capabilities{Exec: true})
	if err != nil {
		t.Fatal(err)
	}
	gates := map[string]bool{"git_commit": true, "git_push": true}
	for name, c := range map[string]struct {
		opts       Options
		tool, args string
		want       string
	}{
		"commit":          {Options{Mode: ModeBuild}, "git.commit", `{"message":"m"}`, "real repository"},
		"push":            {Options{Mode: ModeBuild}, "git.push", `{}`, "real repository"},
		"a listed one":    {Options{Mode: ModeBuild, CustomTools: listed}, "git.commit", `{"message":"m"}`, "real repository"},
		"delete a branch": {Options{Mode: ModeBuild}, "git.branch", `{"delete":"old"}`, "real repository"},
		"list branches":   {Options{Mode: ModeBuild}, "git.branch", `{}`, ""},
		"a mode without":  {Options{Mode: ModeExplore}, "git.commit", `{"message":"m"}`, "not in your tool list"},
	} {
		asker := &scriptedAsker{answer: "yes"}
		c.opts.HumanGates, c.opts.QuestionAsker = gates, asker
		a := repoAgent(t, false, c.opts)
		got := a.runToolGates(context.Background(), a.newGateCall(c.tool, json.RawMessage(c.args)), nil)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q, got %q", name, c.want, got)
		}
		if len(asker.asked) != 0 {
			t.Errorf("%s: the user was asked %d times", name, len(asker.asked))
		}
	}
}
