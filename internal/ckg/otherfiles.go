package ckg

import (
	"context"
	"os"
	"path"
	"path/filepath"

	"github.com/orchestra/orchestra/internal/tools/toolpath"
)

// OtherFile is a file of the project that is not a file of the graph: a
// document, settings, data, code too large to parse. Its name and size only.
type OtherFile struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// MaxOtherFiles bounds the list of other files.
const MaxOtherFiles = 20000

// OtherFiles lists up to limit files that are not among shown, a folder's
// before those below it, and says whether there were more. What the graph
// leaves out by exclude_dirs and the ignore files is left out here too, and so
// are the files that hold keys. No link is followed.
func (o *Orchestrator) OtherFiles(ctx context.Context, shown map[string]bool, limit int) ([]OtherFile, bool, error) {
	rules := o.scanner.ignores
	rules.reset()
	out := []OtherFile{}
	for queue := []string{""}; len(queue) > 0; queue = queue[1:] {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		dir := queue[0]
		entries, err := os.ReadDir(filepath.Join(o.root, filepath.FromSlash(dir)))
		if err != nil {
			if dir == "" {
				return nil, false, err
			}
			continue
		}
		rules.listed(dir, entries)
		for _, e := range entries {
			rel := path.Join(dir, e.Name())
			// Neither a folder nor a regular file is a link or a junction.
			if e.IsDir() {
				if !rules.ignored(rel, true) {
					queue = append(queue, rel)
				}
				continue
			}
			if !e.Type().IsRegular() || shown[rel] || toolpath.IsCredentialFile(rel) || rules.ignored(rel, false) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			if len(out) >= limit {
				return out, true, nil
			}
			out = append(out, OtherFile{Path: rel, Bytes: info.Size()})
		}
	}
	return out, false, nil
}
