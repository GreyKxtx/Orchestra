package plan_test

import (
	"testing"

	"github.com/orchestra/orchestra/internal/plan"
)

func TestIsOrchestraLeadWritablePath(t *testing.T) {
	if !plan.IsOrchestraLeadWritablePath(".orchestra/plans/foo.md", "") {
		t.Fatal("plans should be writable")
	}
	if !plan.IsOrchestraLeadWritablePath(".orchestra/playbooks/local/frontend.md", "") {
		t.Fatal("local playbook overlays should be writable")
	}
	// state.md and the scratchpads change through update_working_state,
	// which guards the phase and keeps the user's waivers.
	for _, p := range []string{".orchestra/state.md", ".orchestra/depts/frontend@web.md", "internal/foo.go"} {
		if plan.IsOrchestraLeadWritablePath(p, "") {
			t.Errorf("%s must not be writable with write/edit", p)
		}
	}
}
