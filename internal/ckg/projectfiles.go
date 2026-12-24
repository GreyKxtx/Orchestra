package ckg

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// ProjectFile is a file of the graph: the files the project's excludes, ignore
// files and size limit let in.
type ProjectFile struct {
	Path, Language string
	Module         string // of a Go file: its go.mod's module path, "" without one
}

// ProjectFiles lists the files of the graph by path.
func (o *Orchestrator) ProjectFiles(ctx context.Context) ([]ProjectFile, error) {
	defer o.store.readLock(ctx)()
	if o.store.db == nil {
		return nil, errStoreClosed
	}
	rows, err := o.store.q(ctx).QueryContext(ctx, `SELECT path, language, COALESCE(module_path, '') FROM files ORDER BY path`)
	if err != nil {
		return nil, fmt.Errorf("project files: %w", err)
	}
	defer rows.Close()
	var out []ProjectFile
	for rows.Next() {
		var f ProjectFile
		if err := rows.Scan(&f.Path, &f.Language, &f.Module); err != nil {
			return nil, fmt.Errorf("project files: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// MeasuresComplexity reports whether the graph counts the branches of the
// functions of such a file. In the others every function looks simple.
func MeasuresComplexity(path string) bool {
	return complexityTypesFor(strings.ToLower(filepath.Ext(path))) != nil
}
