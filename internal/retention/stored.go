package retention

import (
	"os"
	"strings"
)

// Stored is how much of one kind a folder holds.
type Stored struct {
	Files int
	Bytes int64
}

// Patches counts the exported patches in dir and nothing else there: the
// folder may hold patches of the user's own (see PrunePatches).
func Patches(dir string) Stored { return stored(dir, exportName.MatchString) }

// Matching counts dir's files whose name ends with suffix.
func Matching(dir, suffix string) Stored {
	return stored(dir, func(name string) bool { return strings.HasSuffix(name, suffix) })
}

// RemovePatches removes exported patches, the oldest first, so that at most
// keep remain; keep < 0 removes none. A file with another name stays.
func RemovePatches(dir string, keep int) (removed int) {
	return prune(dir, keep, exportName.MatchString)
}

// stored counts what prune would look at; a missing folder holds nothing.
func stored(dir string, match func(name string) bool) Stored {
	var out Stored
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() || !match(e.Name()) {
			continue
		}
		// One that is gone by now is not stored.
		if info, err := e.Info(); err == nil {
			out.Files++
			out.Bytes += info.Size()
		}
	}
	return out
}
