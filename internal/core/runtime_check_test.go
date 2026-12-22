package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
)

// The graph's button asks for the project's state, and a finding the user
// marks as meant stays marked in the next check.
func TestProjectCheck_FindsACircleAndRemembersWhatWasAccepted(t *testing.T) {
	c := newGraphTestCore(t)
	ctx := context.Background()
	for name, body := range map[string]string{
		"src/a/one.ts": "import { two } from '../b/two';\nexport function one() { return two(); }\n",
		"src/b/two.ts": "import { one } from '../a/one';\nexport function two() { return one(); }\n",
	} {
		p := filepath.Join(c.workspaceRoot, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	before, err := c.ProjectCheck(ctx, ProjectCheckParams{Last: true})
	if err != nil {
		t.Fatal(err)
	}
	if !before.Available || before.Report != nil {
		t.Fatalf("no check was made yet: %+v", before)
	}

	circle := func(params ProjectCheckParams) arch.Finding {
		t.Helper()
		res, err := c.ProjectCheck(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range res.Report.Findings {
			if f.Kind == arch.KindCycle {
				return f
			}
		}
		t.Fatalf("the circle is not in the report: %+v", res.Report)
		return arch.Finding{}
	}
	found := circle(ProjectCheckParams{})
	if _, err := c.ProjectAccept(ProjectAcceptParams{ID: found.ID, Reason: "meant"}); err != nil {
		t.Fatal(err)
	}
	if again := circle(ProjectCheckParams{}); again.Status != arch.StatusAccepted {
		t.Fatalf("status = %q", again.Status)
	}
	if _, err := c.ProjectAccept(ProjectAcceptParams{}); err == nil {
		t.Fatal("an accept without an id must be refused")
	}
}
