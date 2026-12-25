package ckg

import (
	"context"
	"sort"
	"strings"
)

// OutlineSymbol is one indexed symbol of a file — what the Graph view lists
// when a file is selected, in the order the symbols appear in the source.
type OutlineSymbol struct {
	Name      string `json:"name"`
	FQN       string `json:"fqn,omitempty"`
	Kind      string `json:"kind"`
	LineStart int    `json:"line_start"`
	LineEnd   int    `json:"line_end"`
	CallsOut  int    `json:"calls_out"`
	CallsIn   int    `json:"calls_in"`
	// Complexity is how many branches a function or method has, 0 for a
	// straight one; absent where they are not counted (MeasuresComplexity).
	Complexity *int `json:"complexity,omitempty"`
	// Links are the symbol's web relations (web.go): the rules that style an
	// element, the elements a rule styles, the elements a function reaches.
	Links []OutlineLink `json:"links,omitempty"`
}

// OutlineLink is one relation of a symbol, named the way the detail pane
// shows it: the other end's name, file and line. Dir is "out" when the
// symbol is the source.
type OutlineLink struct {
	Relation string `json:"relation"`
	Dir      string `json:"dir"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
}

// outlineLinkRelations are the relations an outline lists per symbol, and
// maxOutlineLinks how many of them one symbol carries.
const (
	outlineLinkRelations = "'styled_by', 'uses'"
	maxOutlineLinks      = 30
)

// FileOutline is a file's indexed symbols. Available is false when the file
// is not in the graph store at all (never scanned, excluded, or deleted).
type FileOutline struct {
	Path      string          `json:"path"`
	Language  string          `json:"language"`
	Available bool            `json:"available"`
	Symbols   []OutlineSymbol `json:"symbols"`
	// Hash is of the content the symbols' lines are lines of (ContentHash).
	Hash string `json:"-"`
	// Gaps is what the outline leaves out of a turn's staged files (OverlayGaps).
	Gaps []string `json:"-"`
}

// BuildFileOutline reads one file's symbols out of the graph store, with how
// many relations each one takes part in. Cheap by construction: three small
// queries keyed on the file, never the whole graph.
func BuildFileOutline(ctx context.Context, store *Store, filePath string) (*FileOutline, error) {
	out := &FileOutline{Path: filePath, Symbols: []OutlineSymbol{}, Gaps: OverlayGaps(ctx)}
	if store == nil {
		return out, nil
	}
	defer store.readLock(ctx)()
	if store.db == nil {
		return out, nil
	}
	clean := strings.TrimSpace(strings.ReplaceAll(filePath, "\\", "/"))
	out.Path = clean
	if clean == "" {
		return out, nil
	}

	var fileID int64
	var lang string
	row := store.q(ctx).QueryRowContext(ctx, "SELECT id, language, hash FROM files WHERE path = ?", clean)
	if err := row.Scan(&fileID, &lang, &out.Hash); err != nil {
		// No such file in the store is an answer, not an error.
		return out, nil
	}
	out.Available = true
	out.Language = lang

	rows, err := store.q(ctx).QueryContext(ctx,
		"SELECT id, fqn, short_name, kind, line_start, line_end, complexity FROM nodes WHERE file_id = ?", fileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	byID := map[int64]int{}
	for rows.Next() {
		var id int64
		var fqn, name, kind string
		var start, end, complexity int
		if err := rows.Scan(&id, &fqn, &name, &kind, &start, &end, &complexity); err != nil {
			continue
		}
		byID[id] = len(out.Symbols)
		ids = append(ids, id)
		s := OutlineSymbol{
			Name:      name,
			FQN:       fqn,
			Kind:      kind,
			LineStart: start,
			LineEnd:   end,
		}
		if (kind == "func" || kind == "method") && MeasuresComplexity(clean) {
			s.Complexity = &complexity
		}
		out.Symbols = append(out.Symbols, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return out, nil
	}

	countEdges := func(column string, set func(i, n int)) error {
		args := make([]any, len(ids))
		for i, id := range ids {
			args[i] = id
		}
		q := "SELECT " + column + ", COUNT(*) FROM edges WHERE " + column + " IN (" +
			strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ") GROUP BY " + column
		r, err := store.q(ctx).QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var id int64
			var n int
			if err := r.Scan(&id, &n); err != nil {
				continue
			}
			if i, ok := byID[id]; ok {
				set(i, n)
			}
		}
		return r.Err()
	}
	if err := countEdges("source_id", func(i, n int) { out.Symbols[i].CallsOut = n }); err != nil {
		return nil, err
	}
	if err := countIncoming(ctx, store, fileID, func(id int64, n int) {
		if i, ok := byID[id]; ok {
			out.Symbols[i].CallsIn = n
		}
	}); err != nil {
		return nil, err
	}
	if err := outlineLinks(ctx, store, fileID, byID, out.Symbols); err != nil {
		return nil, err
	}

	sort.SliceStable(out.Symbols, func(i, j int) bool {
		if out.Symbols[i].LineStart != out.Symbols[j].LineStart {
			return out.Symbols[i].LineStart < out.Symbols[j].LineStart
		}
		return out.Symbols[i].Name < out.Symbols[j].Name
	})
	return out, nil
}

// countIncoming counts the edges into a file's symbols by name: those into one
// that several files declare point at the first one's row.
func countIncoming(ctx context.Context, store *Store, fileID int64, set func(id int64, n int)) error {
	r, err := store.q(ctx).QueryContext(ctx, `
		SELECT t.id, COUNT(*) FROM nodes t CROSS JOIN edges e ON e.target_fqn = t.fqn
		WHERE t.file_id = ? AND e.target_id IS NOT NULL GROUP BY t.id`, fileID)
	if err != nil {
		return err
	}
	defer r.Close()
	for r.Next() {
		var id int64
		var n int
		if err := r.Scan(&id, &n); err != nil {
			return err
		}
		set(id, n)
	}
	return r.Err()
}

// outlineLinks fills each symbol's web relations, both ways. A target is
// matched by id or, when the edge is still dangling, by its FQN.
func outlineLinks(ctx context.Context, store *Store, fileID int64, byID map[int64]int, syms []OutlineSymbol) error {
	add := func(i int, l OutlineLink) {
		if len(syms[i].Links) < maxOutlineLinks {
			syms[i].Links = append(syms[i].Links, l)
		}
	}
	scan := func(q, dir string) error {
		r, err := store.q(ctx).QueryContext(ctx, q, fileID)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var id int64
			var l OutlineLink
			if err := r.Scan(&id, &l.Relation, &l.Name, &l.Path, &l.Line); err != nil {
				continue
			}
			if i, ok := byID[id]; ok {
				l.Dir = dir
				add(i, l)
			}
		}
		return r.Err()
	}
	if err := scan(`
		SELECT e.source_id, e.relation, COALESCE(t.short_name, e.target_fqn), COALESCE(f.path, ''), COALESCE(t.line_start, 0)
		FROM edges e
		JOIN nodes s ON s.id = e.source_id
		LEFT JOIN nodes t ON t.id = COALESCE(e.target_id, (SELECT id FROM nodes WHERE fqn = e.target_fqn`+firstOfName+`))
		LEFT JOIN files f ON f.id = t.file_id
		WHERE s.file_id = ? AND e.relation IN (`+outlineLinkRelations+`)
		ORDER BY f.path, t.line_start`, "out"); err != nil {
		return err
	}
	return scan(`
		SELECT t.id, e.relation, s.short_name, f.path, s.line_start
		FROM edges e
		JOIN nodes t ON t.id = COALESCE(e.target_id, (SELECT id FROM nodes WHERE fqn = e.target_fqn`+firstOfName+`))
		JOIN nodes s ON s.id = e.source_id
		JOIN files f ON f.id = s.file_id
		WHERE t.file_id = ? AND e.relation IN (`+outlineLinkRelations+`)
		ORDER BY f.path, s.line_start`, "in")
}
