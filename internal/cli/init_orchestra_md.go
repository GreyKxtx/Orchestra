package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// ensureOrchestraMD makes the project document (six topics, the stack and the
// commands from the build files) when the project has no instruction file at
// all yet. It never touches a file that is there: a person may have written
// into it, and an ORCHESTRA.md beside AGENTS.md / CLAUDE.md / .cursorrules
// would take the place of instructions that work. Returns the action taken
// ("created", "created-empty" when no build file named a stack or a command,
// "would-create", "exists", "old-template" for the untouched file
// an earlier init wrote, or "outside" for one that leads out of the project
// and so is not read) and, for "exists" via a fallback, which file was found
// (empty when ORCHESTRA.md itself is what exists). Never writes anything under
// dryRun.
func ensureOrchestraMD(projectRoot string, dryRun bool) (action, foundFallback string, err error) {
	path := filepath.Join(projectRoot, projectdoc.FileName)
	doc := projectdoc.Open(projectRoot)
	if _, statErr := os.Stat(path); statErr == nil {
		if fsutil.CheckWriteInWorkspace(projectRoot, path) != nil {
			return "outside", "", nil
		}
		if st, err := doc.Read(); err == nil && st.Kind == projectdoc.KindTemplate {
			return "old-template", "", nil
		}
		return "exists", "", nil
	} else if !os.IsNotExist(statErr) {
		return "", "", statErr
	}
	// A link that leads nowhere looks like no file, and writing would create
	// its target.
	if err := fsutil.CheckWriteInWorkspace(projectRoot, path); err != nil {
		return "", "", err
	}
	if _, name := memory.FindProjectInstructions(projectRoot); name != "" {
		return "exists", name, nil
	}
	if dryRun {
		return "would-create", "", nil
	}
	// With no hash it is made only where there is still no ORCHESTRA.md.
	st, err := doc.Adopt(projectdoc.AdoptRequest{Lang: "en"})
	if errors.Is(err, projectdoc.ErrStale) {
		return "exists", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if st.Doc.Empty() {
		return "created-empty", "", nil
	}
	return "created", "", nil
}

// orchestraMDReport is what init says of ensureOrchestraMD's action, a line
// with its end or nothing.
func orchestraMDReport(action, foundFallback string) string {
	switch action {
	case "created":
		return "Created ORCHESTRA.md with the stack and the commands found in the build files. Check them and write the other topics.\n"
	case "created-empty":
		return "Created ORCHESTRA.md with six empty topics: there are no build files yet to take the stack and the commands from. Write what the project is.\n"
	case "would-create":
		return "[dry-run] would create ORCHESTRA.md\n"
	case "outside":
		return "ORCHESTRA.md leads outside the project — Orchestra does not read it. Keep the file inside the project.\n"
	case "old-template":
		return "ORCHESTRA.md is the template of an earlier version, left as it is. You can replace it in the \"Document\" tab.\n"
	case "exists":
		if foundFallback != "" {
			return fmt.Sprintf("%s already provides project instructions — Orchestra reads it; not creating ORCHESTRA.md.\n", foundFallback)
		}
	}
	return ""
}
