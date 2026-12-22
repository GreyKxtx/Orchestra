package workflow

import (
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/patch/patches"
)

// maxChanges bounds the list of changes a stage is told of: the files are
// there to read, the list only says where to look.
const maxChanges = 10

// changes is what an attempt did to the files, one per line: the patches of
// its final answer by kind, then what it changed with its tools. Empty when it
// changed nothing.
func (o *StageOutcome) changes() string {
	if o == nil {
		return ""
	}
	var lines []string
	named := map[string]bool{}
	for _, p := range o.Patches {
		named[p.Path] = true
		kind := strings.TrimPrefix(string(p.Type), "file.")
		if p.Type == patches.TypeFileWriteAtomic {
			lines = append(lines, fmt.Sprintf("[%s] %s (%d bytes)", kind, p.Path, len(p.Content)))
			continue
		}
		lines = append(lines, fmt.Sprintf("[%s] %s", kind, p.Path))
	}
	for _, op := range o.Ops {
		if op.Path == "" || named[op.Path] {
			continue
		}
		named[op.Path] = true
		lines = append(lines, "[changed] "+op.Path)
	}
	for _, path := range o.Removed {
		lines = append(lines, "[deleted] "+path)
	}
	if rest := len(lines) - maxChanges; rest > 0 {
		lines = append(lines[:maxChanges], fmt.Sprintf("... and %d more", rest))
	}
	return strings.Join(lines, "\n")
}
