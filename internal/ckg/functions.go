package ckg

import (
	"context"
	"fmt"
)

// Function is a function or a method of the project and its size.
type Function struct {
	File, Language, Name string
	Line, Lines          int
	Complexity           int
}

// Functions lists the functions of at least minComplexity.
func (o *Orchestrator) Functions(ctx context.Context, minComplexity int) ([]Function, error) {
	defer o.store.readLock(ctx)()
	if o.store.db == nil {
		return nil, errStoreClosed
	}
	rows, err := o.store.q(ctx).QueryContext(ctx, `
		SELECT f.path, f.language, n.short_name, n.line_start, n.line_end - n.line_start + 1, n.complexity
		FROM nodes n JOIN files f ON f.id = n.file_id
		WHERE n.kind IN ('func', 'method') AND n.complexity >= ? ORDER BY f.path, n.line_start, n.fqn`, minComplexity)
	if err != nil {
		return nil, fmt.Errorf("functions: %w", err)
	}
	defer rows.Close()
	var out []Function
	for rows.Next() {
		var f Function
		if err := rows.Scan(&f.File, &f.Language, &f.Name, &f.Line, &f.Lines, &f.Complexity); err != nil {
			return nil, fmt.Errorf("functions: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Languages counts the files of the graph by language.
func (o *Orchestrator) Languages(ctx context.Context) (map[string]int, error) {
	defer o.store.readLock(ctx)()
	if o.store.db == nil {
		return nil, errStoreClosed
	}
	rows, err := o.store.q(ctx).QueryContext(ctx, `SELECT language, COUNT(*) FROM files GROUP BY language`)
	if err != nil {
		return nil, fmt.Errorf("languages: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var lang string
		var n int
		if err := rows.Scan(&lang, &n); err != nil {
			return nil, fmt.Errorf("languages: %w", err)
		}
		out[lang] = n
	}
	return out, rows.Err()
}
