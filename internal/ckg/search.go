package ckg

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

// SymbolHit is a function or a type found by its name.
type SymbolHit struct {
	Name, FQN, Kind, Path string
	Line                  int
}

// MaxSymbolHits bounds what one search returns.
const MaxSymbolHits = 50

// SearchSymbols finds the functions and types whose name has query in it,
// whatever the case: a name that is the query first, then one that starts with
// it, then one that has it inside. A method counts by its own name too, without
// its type's. Every character of the query stands for itself, and a blank one
// finds nothing. limit outside 1..MaxSymbolHits is MaxSymbolHits.
func (o *Orchestrator) SearchSymbols(ctx context.Context, query string, limit int) ([]SymbolHit, error) {
	out := []SymbolHit{}
	// Matched here and not by SQL: LIKE knows the case of ASCII letters only.
	want := strings.ToLower(strings.TrimSpace(query))
	if want == "" {
		return out, nil
	}
	if limit <= 0 || limit > MaxSymbolHits {
		limit = MaxSymbolHits
	}
	defer o.store.readLock(ctx)()
	if o.store.db == nil {
		return nil, errStoreClosed
	}
	rows, err := o.store.q(ctx).QueryContext(ctx, `
		SELECT n.short_name, n.fqn, n.kind, f.path, n.line_start
		FROM nodes n JOIN files f ON f.id = n.file_id
		WHERE n.kind IN ('func', 'method', 'struct', 'interface', 'type')`)
	if err != nil {
		return nil, fmt.Errorf("search symbols: %w", err)
	}
	defer rows.Close()
	type ranked struct {
		SymbolHit
		rank int
	}
	var found []ranked
	for rows.Next() {
		var h SymbolHit
		if err := rows.Scan(&h.Name, &h.FQN, &h.Kind, &h.Path, &h.Line); err != nil {
			return nil, fmt.Errorf("search symbols: %w", err)
		}
		if hiddenFromGraph(h.Path) {
			continue
		}
		name := strings.ToLower(h.Name)
		rank := nameRank(name, want)
		if i := strings.LastIndexByte(name, '.'); i > 0 { // ".selector" is not one
			rank = min(rank, nameRank(name[i+1:], want))
		}
		if rank < noMatch {
			found = append(found, ranked{h, rank})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search symbols: %w", err)
	}
	slices.SortFunc(found, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(len(a.Name), len(b.Name)),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.FQN, b.FQN))
	})
	for _, f := range found[:min(limit, len(found))] {
		out = append(out, f.SymbolHit)
	}
	return out, nil
}

// noMatch is the rank of a name the query is not in.
const noMatch = 3

// nameRank is how well query names name: 0 is the name, 1 its start, 2 inside.
func nameRank(name, query string) int {
	switch i := strings.Index(name, query); {
	case i < 0:
		return noMatch
	case name == query:
		return 0
	case i == 0:
		return 1
	}
	return 2
}
