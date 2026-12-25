package memory

import (
	"path/filepath"
	"strings"
)

func (s *Store) FormatInjectReport(maxBytes int) (block, detail string, totalBytes int) {
	in := s.Inject(maxBytes)
	// As the prompt has them: the document has a share of its own since it left
	// the block.
	return joinNonEmpty(in.ProjectDoc, in.Block), in.Detail, in.TotalBytes
}

func (s *Store) FormatInject(maxBytes int) string {
	block, _, _ := s.FormatInjectReport(maxBytes)
	return block
}

func joinNonEmpty(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "\n\n" + b
}

// LazyOrchestra is what a read in dir finds first on the way up to the root.
func (s *Store) LazyOrchestra(dir string) string {
	for {
		content, _ := s.FolderInstructions(dir)
		parent := filepath.Dir(dir)
		if content != "" || dir == s.workspaceRoot || parent == dir {
			return content
		}
		dir = parent
	}
}

// formatEntry renders one memory entry for the file. The type is always
// written out, including "project": the file is read by a person as well as
// by the model, and a marker that appears only sometimes is harder to scan
// than one that always does.
func formatEntry(timestamp, entryType, content string) string {
	return formatEntryFrom(timestamp, entryType, content, "")
}

// joinEntriesByPriority renders entries in injection order: pinned first,
// then by type, and within each type most recent first. Ordering itself lives
// in orderEntriesByPriority, which the budget-aware slicer needs as a slice.
//
// entries arrive oldest-first, as the file holds them.
func joinEntriesByPriority(entries []string) string {
	ordered := orderEntriesByPriority(entries)
	if len(ordered) == 0 {
		return ""
	}
	return strings.Join(ordered, entrySep+"\n")
}
