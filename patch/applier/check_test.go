package applier

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/patch/ops"
)

// Check refuses a batch before any of it is written, and a dry run does not
// ask it.
func TestApplyAnyOps_CheckRefusesTheWholeBatch(t *testing.T) {
	root := t.TempDir()
	write := func(path string) ops.AnyOp {
		return ops.AnyOp{Op: ops.OpFileWriteAtomic, Path: path, WriteAtomic: &ops.WriteAtomicOp{
			Op: ops.OpFileWriteAtomic, Path: path, Content: "x\n", Conditions: ops.WriteAtomicConditions{MustNotExist: true}}}
	}
	batch := []ops.AnyOp{write("a.txt"), write("sub/b.txt")}
	no, asked := errors.New("no"), 0
	check := func(path, before, after string) error {
		asked++
		if before != "" || after != "x\n" {
			t.Errorf("%s: %q to %q", path, before, after)
		}
		if path == "sub/b.txt" {
			return no
		}
		return nil
	}
	if _, err := ApplyAnyOps(root, batch, ApplyOptions{DryRun: true, Check: check}); err != nil || asked != 0 {
		t.Errorf("a dry run asked %d times: %v", asked, err)
	}
	if _, err := ApplyAnyOps(root, batch, ApplyOptions{Check: check}); !errors.Is(err, no) || asked != 2 {
		t.Errorf("asked %d times: %v", asked, err)
	}
	for _, p := range []string{"a.txt", "sub"} {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s is written", p)
		}
	}
}
