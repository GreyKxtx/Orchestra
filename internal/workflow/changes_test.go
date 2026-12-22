package workflow

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"
)

// {ID.changes} is what the stage's last attempt did to the files: the patches
// of its answer, and what it wrote with its tools, which no patch names.
func TestInputs_ChangesNameWhatAStageDid(t *testing.T) {
	outcome := &StageOutcome{
		Output: "done",
		Patches: []patches.Patch{
			{Type: patches.TypeFileSearchReplace, Path: "foo.go"},
			{Type: patches.TypeFileWriteAtomic, Path: "bar.go", Content: "package bar"},
			{Type: patches.TypeFileUnifiedDiff, Path: "baz.go"},
		},
		Ops: []ops.AnyOp{{Path: "foo.go"}, {Path: "bar.go"}, {Path: "baz.go"}, {Path: "tool.go"}},
	}
	ask := func(o *StageOutcome) string {
		t.Helper()
		w := &Workflow{Name: "w", Stages: []Stage{
			{ID: "code", Skill: "sk", Inputs: []string{"$ARGUMENTS"}},
			{ID: "check", Skill: "sr", DependsOn: []string{"code"}, Inputs: []string{"Check it.", "<changes>\n{code.changes}\n</changes>"}},
		}}
		if err := Validate(w); err != nil {
			t.Fatal(err)
		}
		inv := &outcomeInvoker{next: func(StageCall) (*StageOutcome, error) { return o, nil }}
		if _, err := Run(context.Background(), w, inv, noMarkers, RunOptions{Arguments: "x"}); err != nil {
			t.Fatal(err)
		}
		return inv.calls[1].Query
	}

	want := "Check it.\n\n<changes>\n[search_replace] foo.go\n[write_atomic] bar.go (11 bytes)\n[unified_diff] baz.go\n[changed] tool.go\n</changes>"
	if got := ask(outcome); got != want {
		t.Errorf("the checker was told\n%s\nwant\n%s", got, want)
	}

	// Nothing changed: nothing said, and no empty block.
	if got := ask(&StageOutcome{Output: "looked"}); got != "Check it." {
		t.Errorf("the checker was told %q", got)
	}

	// A list too long for a prompt says how much it leaves out.
	many := &StageOutcome{Output: "x"}
	for i := range 14 {
		many.Ops = append(many.Ops, ops.AnyOp{Path: fmt.Sprintf("f%02d.go", i)})
	}
	if got := ask(many); !strings.Contains(got, "f09.go") || strings.Contains(got, "f10.go") || !strings.Contains(got, "... and 4 more") {
		t.Errorf("the checker was told\n%s", got)
	}
}

// A stage that checks a change is told what was deleted.
func TestChanges_NameWhatWasDeleted(t *testing.T) {
	out := &StageOutcome{Ops: []ops.AnyOp{{Path: "to.txt"}}, Removed: []string{"from.txt"}}
	if got := out.changes(); got != "[changed] to.txt\n[deleted] from.txt" {
		t.Errorf("changes = %q", got)
	}
}
