package fs

import (
	"bytes"
	"encoding/json"

	"github.com/orchestra/orchestra/internal/lsp"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/ops"
)

// ToolDiagnostic is re-exported for hooks/responses without requiring importers to use internal/lsp.
type ToolDiagnostic = lsp.ToolDiagnostic

// FSFileMeta describes one file in list/glob results.
type FSFileMeta struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	MTime    int64  `json:"mtime"`
	FileHash string `json:"file_hash,omitempty"`
}

type FSListRequest struct {
	Path        string   `json:"path,omitempty"`
	Recursive   *bool    `json:"recursive,omitempty"`
	MaxEntries  int      `json:"max_entries,omitempty"`
	ExcludeDirs []string `json:"exclude_dirs,omitempty"`
	IncludeHash bool     `json:"include_hash,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	SkipBackups *bool    `json:"skip_backups,omitempty"`
}

type FSListResponse struct {
	Files []FSFileMeta `json:"files"`
}

type FSReadRequest struct {
	Path     string `json:"path"`
	MaxBytes int64  `json:"max_bytes,omitempty"`
}

type FSReadResponse struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	SHA256    string `json:"sha256"`
	FileHash  string `json:"file_hash"`
	MTimeUnix int64  `json:"mtime_unix"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated"`
}

type FSApplyOpsRequest struct {
	Ops    []ops.AnyOp `json:"ops"`
	DryRun bool        `json:"dry_run,omitempty"`
	Backup bool        `json:"backup,omitempty"`
}

type FSApplyOpsResponse struct {
	Diffs        []applier.FileDiff `json:"diffs"`
	ChangedFiles []string           `json:"changed_files"`
	Applied      bool               `json:"applied"`
	// Boundaries is about the final's patches; see FSWriteResponse.
	Boundaries string `json:"boundaries,omitempty"`
}

type FSGlobRequest struct {
	Pattern     string   `json:"pattern"`
	Limit       int      `json:"limit,omitempty"`
	IncludeHash bool     `json:"include_hash,omitempty"`
	ExcludeDirs []string `json:"exclude_dirs,omitempty"`
}

type FSGlobResponse struct {
	Files   []FSFileMeta `json:"files"`
	Pattern string       `json:"pattern"`
}

type FSWriteRequest struct {
	Path         string `json:"path"`
	Content      string `json:"content"`
	FileHash     string `json:"file_hash,omitempty"`
	MustNotExist bool   `json:"must_not_exist,omitempty"`
	Backup       bool   `json:"backup,omitempty"`
}

type FSWriteResponse struct {
	Path         string `json:"path"`
	FileHash     string `json:"file_hash"`
	BytesWritten int    `json:"bytes_written"`
	// Applied states in words what the write did, and ChangedRegion shows the
	// result with line numbers. Without them the model's only news of its own
	// change is a sha256, and it cannot tell a write that landed from one that
	// changed nothing.
	Applied            string           `json:"applied,omitempty"`
	ChangedRegion      string           `json:"changed_region,omitempty"`
	Diagnostics        []ToolDiagnostic `json:"diagnostics,omitempty"`
	DiagnosticsPending bool             `json:"diagnostics_pending,omitempty"`
	// Boundaries says why the file was not checked against the boundaries a person
	// has set between folders, when it was not, or not whole.
	Boundaries string `json:"boundaries,omitempty"`
}

type FSEditRequest struct {
	Path         string `json:"path"`
	Search       string `json:"search"`
	Replace      string `json:"replace"`
	FileHash     string `json:"file_hash,omitempty"`
	TargetSymbol string `json:"target_symbol,omitempty"`
	Backup       bool   `json:"backup,omitempty"`
}

type FSEditResponse struct {
	Path     string `json:"path"`
	FileHash string `json:"file_hash"`
	// See FSWriteResponse: an edit that answers with only a hash leaves the
	// model guessing whether its change is in the file.
	Applied            string           `json:"applied,omitempty"`
	ChangedRegion      string           `json:"changed_region,omitempty"`
	Diagnostics        []ToolDiagnostic `json:"diagnostics,omitempty"`
	DiagnosticsPending bool             `json:"diagnostics_pending,omitempty"`
	Boundaries         string           `json:"boundaries,omitempty"` // see FSWriteResponse
}

type FSDeleteRequest struct {
	Path      string `json:"path"`
	Recursive bool   `json:"recursive,omitempty"`
}

type FSDeleteResponse struct {
	Path string `json:"path"`
	// Pending is set while the file is still on disk: the run only previews, or
	// writes at its end. Saying so is the difference between a deletion and a
	// promise of one.
	Pending    string `json:"pending,omitempty"`
	Boundaries string `json:"boundaries,omitempty"` // see FSWriteResponse
}

type FSRenameRequest struct {
	Path    string `json:"path"`
	NewPath string `json:"new_path"`
}

type FSRenameResponse struct {
	Path    string `json:"path"`
	NewPath string `json:"new_path"`
	// Pending is set while nothing moved on disk; see FSDeleteResponse.
	Pending    string `json:"pending,omitempty"`
	Boundaries string `json:"boundaries,omitempty"` // see FSWriteResponse
}

type FSPreviewRequest struct {
	Path    string `json:"path"`
	Search  string `json:"search"`
	Replace string `json:"replace"`
}

type FSPreviewResponse struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
}

type ASTRenameRequest struct {
	Path    string `json:"path"`
	OldName string `json:"old_name"`
	NewName string `json:"new_name"`
}

type ASTRenameResponse struct {
	Path         string `json:"path"`
	Count        int    `json:"count"`
	Sites        []int  `json:"sites,omitempty"`
	SkippedSites []int  `json:"skipped_sites,omitempty"`
	Wrote        bool   `json:"wrote"`
	NewHash      string `json:"new_file_hash,omitempty"`
	Boundaries   string `json:"boundaries,omitempty"` // see FSWriteResponse
}

type SearchTextRequest struct {
	Query       string            `json:"query"`
	Paths       PathList          `json:"paths,omitempty"`
	MaxMatches  int               `json:"max_matches,omitempty"`
	ExcludeDirs PathList          `json:"exclude_dirs,omitempty"`
	Options     SearchTextOptions `json:"options,omitempty"`
}

// PathList is a list of paths that also accepts a single bare string. Small
// models write `"paths": "internal/api"` for a one-element list often enough
// that the strict form cost a whole grep in the first site-sandbox run
// (2026-09-18); the answer to one path is the same either way.
type PathList []string

func (p *PathList) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var one string
		if err := json.Unmarshal(b, &one); err != nil {
			return err
		}
		*p = PathList{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*p = many
	return nil
}

type SearchTextOptions struct {
	MaxMatchesPerFile int  `json:"max_matches_per_file,omitempty"`
	CaseInsensitive   bool `json:"case_insensitive,omitempty"`
	ContextLines      int  `json:"context_lines,omitempty"`
}

type SearchTextMatch struct {
	Path          string   `json:"path"`
	Line          int      `json:"line"`
	LineText      string   `json:"line_text"`
	ContextBefore []string `json:"context_before"`
	ContextAfter  []string `json:"context_after"`
	SymbolFQN     string   `json:"symbol_fqn,omitempty"`
}

type SearchTextResponse struct {
	Matches []SearchTextMatch `json:"matches"`
}
