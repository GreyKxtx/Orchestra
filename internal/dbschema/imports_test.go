package dbschema

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// The package is given texts: it opens no database, no file and no connection.
// The direct imports are looked at, not all of them: fmt itself needs os.
func TestPackage_ImportsNoDatabase(t *testing.T) {
	out, err := exec.Command("go", "list", "-json=Imports,GoFiles", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var pkg struct{ Imports, GoFiles []string }
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatal(err)
	}
	if len(pkg.GoFiles) == 0 {
		t.Fatal("go list names no files: nothing was checked")
	}
	for _, imp := range pkg.Imports {
		switch {
		case imp == "os", imp == "net", imp == "os/exec",
			strings.HasPrefix(imp, "os/"), strings.HasPrefix(imp, "net/"),
			strings.HasPrefix(imp, "database/sql"),
			strings.HasPrefix(imp, "modernc.org/"),
			strings.Contains(imp, "/internal/"):
			t.Errorf("internal/dbschema imports %s", imp)
		}
	}
}
