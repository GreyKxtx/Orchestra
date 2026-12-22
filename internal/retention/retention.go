// Package retention bounds the files Orchestra keeps: the run logs, the
// exported patches, the session snapshots (audit DATA-11). It is a leaf so
// every store can call it.
package retention

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// PruneFiles removes the oldest regular files in dir whose name ends with
// suffix so that at most keep remain. Orchestra names these files by their
// UTC timestamp, so name order is age order; a missing directory is nothing
// to prune. keep < 0 keeps everything. Best-effort: a file that cannot be
// removed now is removed by a later call. Returns how many were removed.
func PruneFiles(dir, suffix string, keep int) int {
	return prune(dir, keep, func(name string) bool { return strings.HasSuffix(name, suffix) })
}

// exportName is what applier.DefaultPatchPath calls an exported patch.
var exportName = regexp.MustCompile(`^orchestra-\d{8}T\d{6}\.patch$`)

// PrunePatches is PruneFiles for the patch export directory. It is one the
// config names, so it may hold patches of the user's own: only files with an
// export's name are counted and removed. justWritten, the export this pruning
// follows, is one of the keep and always stays.
func PrunePatches(dir, justWritten string, keep int) int {
	if keep > 0 {
		keep--
	}
	return prune(dir, keep, func(name string) bool { return name != justWritten && exportName.MatchString(name) })
}

// prune removes the first by name of dir's files that match, so that at most
// keep of them remain.
func prune(dir string, keep int, match func(name string) bool) int {
	if keep < 0 {
		return 0
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && match(e.Name()) {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return 0
	}
	sort.Strings(names)
	removed := 0
	for _, n := range names[:len(names)-keep] {
		if err := os.Remove(filepath.Join(dir, n)); err == nil {
			removed++
		}
	}
	return removed
}
