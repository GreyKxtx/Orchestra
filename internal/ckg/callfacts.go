package ckg

import (
	"context"
	"fmt"
	"slices"
)

// SymbolSpan is a symbol of the project and the lines it takes.
type SymbolSpan struct {
	FQN, Name, Kind, File, Language string
	Line, EndLine                   int
}

// CallLink is a call, or the making of a value of a type, from a symbol of the
// project. What is called outside any symbol, as a file is loaded, is none.
type CallLink struct {
	From, FromFile string // the symbol that calls
	// To is the target's full name when it is Linked. Else it is the name with
	// the package, where the caller's text says which one it is, and the bare
	// name where it does not: a call on a variable, a field or a result, and all
	// that is not Linked in the languages other than Go, imported or not.
	To       string
	ToFile   string // "" when it is not Linked
	Relation string // "calls" | "instantiates"
	// External: it is of Go's standard library. A call to another module is not
	// marked, and in the other languages the mark says nothing.
	External bool
	Linked   bool // it is a symbol of the project
	// ByName: it is Linked by its name, and may be to another symbol of that
	// name. In Go these are all the links to a method, whose type is not worked
	// out, and those to a full name that several files declare which are not one
	// symbol for several builds (goFiles.meant): an own New in the external tests
	// of a package with a New. One that is not ByName names its function or type
	// in full. In the other languages all links are such but for a call that
	// names its module (Elixir's Mod.name): a plain call is mostly right, one on
	// something is a guess, and only the target's kind (SymbolSpans) tells: a
	// method is called on something.
	ByName bool
}

// SymbolSpans lists the symbols of the project, packages aside, by file and
// line. One that several files declare is there for each.
func (o *Orchestrator) SymbolSpans(ctx context.Context) ([]SymbolSpan, error) {
	return callFacts(ctx, o.store, "symbol spans", `
		SELECT n.fqn, n.short_name, n.kind, f.path, f.language, n.line_start, n.line_end
		FROM nodes n JOIN files f ON f.id = n.file_id
		WHERE n.kind <> 'package' ORDER BY f.path, n.line_start, n.fqn`,
		func(s *SymbolSpan) []any {
			return []any{&s.FQN, &s.Name, &s.Kind, &s.File, &s.Language, &s.Line, &s.EndLine}
		})
}

// calledName is what a call's target is known by. The parser gives a plain Go
// call the name its own package would have for it. When there is none, it is a
// variable or a type's promoted method, and the package says nothing: the bare
// name is what is after the last dot.
const calledName = `CASE WHEN sf.language = 'go' AND e.target_id IS NULL AND substr(e.target_fqn, 1, length(sf.package_fqn) + 1) = sf.package_fqn || '.'
	THEN substr(e.target_fqn, length(rtrim(e.target_fqn, replace(e.target_fqn, '.', ''))) + 1) ELSE e.target_fqn END`

// CallLinks lists the calls the graph has, by the caller's file and line. A
// caller that calls a target many times has one, without the lines of the calls.
// A call to a name that several files declare gives a link to every one of them
// the caller may mean (goFiles.meant), the same but for ToFile.
func (o *Orchestrator) CallLinks(ctx context.Context) ([]CallLink, error) {
	defer o.store.readLock(ctx)()
	if o.store.db == nil {
		return nil, errStoreClosed
	}
	files, err := readGoFiles(ctx, o.store)
	if err != nil {
		return nil, err
	}
	links, err := queryFacts(ctx, o.store, "call links", `
		SELECT s.fqn, sf.path, `+calledName+` AS called, COALESCE(tf.path, ''), e.relation, e.is_external, e.target_id IS NOT NULL,
			e.target_id IS NOT NULL AND (e.called_as IS NOT NULL OR sf.language = 'go' AND t.kind = 'method')
		FROM edges e JOIN nodes s ON s.id = e.source_id JOIN files sf ON sf.id = s.file_id
		LEFT JOIN nodes t ON t.fqn = e.target_fqn AND e.target_id IS NOT NULL LEFT JOIN files tf ON tf.id = t.file_id
		WHERE e.relation IN ('calls', 'instantiates')
		GROUP BY s.id, called, e.relation, t.id
		ORDER BY sf.path, s.line_start, s.fqn, called, e.relation, tf.path`,
		func(c *CallLink) []any {
			return []any{&c.From, &c.FromFile, &c.To, &c.ToFile, &c.Relation, &c.External, &c.Linked, &c.ByName}
		})
	if err != nil {
		return nil, err
	}
	out := links[:0]
	for len(links) > 0 { // the links of one call are side by side
		n := 1
		declare := []string{links[0].ToFile}
		for same := links[0]; n < len(links); n++ {
			if same.ToFile = links[n].ToFile; same != links[n] {
				break
			}
			declare = append(declare, same.ToFile)
		}
		meant, sure := files.meant(links[0].FromFile, declare)
		for _, c := range links[:n] {
			if slices.Contains(meant, c.ToFile) {
				c.ByName = c.ByName || !sure
				out = append(out, c)
			}
		}
		links = links[n:]
	}
	return out, nil
}

// callFacts reads all the rows of a query before it gives any of them: the
// store has one connection.
func callFacts[T any](ctx context.Context, s *Store, what, query string, columns func(*T) []any) ([]T, error) {
	defer s.readLock(ctx)()
	if s.db == nil {
		return nil, errStoreClosed
	}
	return queryFacts(ctx, s, what, query, columns)
}

// queryFacts is callFacts under the caller's read lock.
func queryFacts[T any](ctx context.Context, s *Store, what, query string, columns func(*T) []any) ([]T, error) {
	rows, err := s.q(ctx).QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var row T
		if err := rows.Scan(columns(&row)...); err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}
