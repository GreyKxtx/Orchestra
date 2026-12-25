package applier

// ApplyOptions contains options for applying changes.
type ApplyOptions struct {
	DryRun       bool
	Backup       bool
	BackupSuffix string // ".orchestra.bak"
	// Check looks at the whole text each file is about to have, before anything
	// is written; an error refuses the batch. A dry run does not call it. It
	// runs under the apply lock: it must not apply ops.
	Check func(path, before, after string) error
}

// FileDiff represents a diff for a single file.
type FileDiff struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// ApplyResult contains the result of applying changes.
type ApplyResult struct {
	Diffs []FileDiff `json:"diffs"`
	// ChangedFiles are relative file paths that were changed (or would change in dry-run).
	ChangedFiles []string `json:"changed_files,omitempty"`
}
