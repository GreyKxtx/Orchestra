package ckg

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Provider serves as the API for LLM to query the Code Knowledge Graph.
type Provider struct {
	store *Store
	root  string
}

// NewProvider creates a new CKG provider.
func NewProvider(store *Store, root string) *Provider {
	return &Provider{store: store, root: root}
}

// ExploreOptions tunes the multi-hop neighborhood attached to a symbol snippet.
// Zero values mean Depth=2 and Direction=both. Extra opts after the first are ignored.
type ExploreOptions struct {
	Depth     int    // 1..4, default 2
	Direction string // downstream|upstream|both (aliases: callees|callers)
}

func (o ExploreOptions) normalized() ExploreOptions {
	if o.Depth <= 0 {
		o.Depth = 2
	}
	if o.Depth > 4 {
		o.Depth = 4
	}
	if strings.TrimSpace(o.Direction) == "" {
		o.Direction = "both"
	}
	return o
}

// ExploreSymbol is the single entry-point for the LLM explore tool.
// It automatically picks the right depth level based on the query shape:
//
//   - "internal/agent"    → package overview (structs, funcs, methods — no code bodies)
//   - "Agent"             → struct/interface definition + full method list
//   - "Agent.Run"         → full source code of the method/function + multi-hop subgraph
//   - "RecordSuccessfulCall" → finds CircuitBreaker.RecordSuccessfulCall via suffix search
//
// opts is optional; existing callers that pass only (ctx, query) keep compiling.
func (p *Provider) ExploreSymbol(ctx context.Context, query string, opts ...ExploreOptions) (string, error) {
	var opt ExploreOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	opt = opt.normalized()
	// Package-level: query contains "/" but no "." after the last "/" segment.
	// e.g. "internal/agent" yes, "internal/agent.Agent" no.
	if isPackagePath(query) {
		return p.explorePackage(ctx, query)
	}

	type hit struct {
		id        int64
		fqn       string
		shortName string
		kind      string
		lineStart int
		lineEnd   int
		relPath   string
	}

	scanHits := func(rows *sql.Rows) ([]hit, error) {
		defer rows.Close()
		var out []hit
		for rows.Next() {
			var h hit
			if err := rows.Scan(&h.id, &h.fqn, &h.shortName, &h.kind, &h.lineStart, &h.lineEnd, &h.relPath); err != nil {
				return nil, fmt.Errorf("explore symbol: scan hit: %w", err)
			}
			out = append(out, h)
		}
		return out, rows.Err()
	}

	const q = `SELECT n.id, n.fqn, n.short_name, n.kind, n.line_start, n.line_end, f.path
	           FROM nodes n JOIN files f ON n.file_id = f.id WHERE `
	const byPath = ` ORDER BY f.path, n.line_start`

	var hits []hit

	if IsLikelyFQN(query) {
		// 1. Exact FQN match.
		rows, err := p.store.q(ctx).QueryContext(ctx, q+`n.fqn = ?`+byPath, query)
		if err != nil {
			return "", err
		}
		if hits, err = scanHits(rows); err != nil {
			return "", err
		}

		// 2. FQN miss: model often writes "agent.Agent.Run" or "internal/agent.Agent.Run"
		//    instead of the stored full module path. Strip the package prefix and retry
		//    as short_name so the same paths as the non-FQN branch are tried.
		if len(hits) == 0 {
			// Strip everything up to and including the last "/" to get the local part
			// e.g. "internal/agent.Agent.Run" → "agent.Agent.Run"
			short := query
			if idx := strings.LastIndex(query, "/"); idx >= 0 {
				short = query[idx+1:]
			}
			// Extract last two dot-components: "agent.Agent.Run" → "Agent.Run"
			// This handles both "pkg.Type.Method" and "Type.Method" forms.
			parts := strings.Split(short, ".")
			switch {
			case len(parts) >= 2:
				short = parts[len(parts)-2] + "." + parts[len(parts)-1]
			default:
				short = parts[0]
			}
			// Try exact short_name match (e.g. "Agent.Run").
			rows2, err2 := p.store.q(ctx).QueryContext(ctx, q+`n.short_name = ?`+byPath, short)
			if err2 == nil {
				hits, _ = scanHits(rows2)
			}
			// For bare names (no dot) also try suffix search.
			if len(hits) == 0 && !strings.Contains(short, ".") {
				rows3, err3 := p.store.q(ctx).QueryContext(ctx, q+`n.short_name LIKE ?`+byPath, "%."+short)
				if err3 == nil {
					hits, _ = scanHits(rows3)
				}
			}
		}
	} else {
		// 1. Exact short_name match (e.g. "Agent.Run" or "Run").
		rows, err := p.store.q(ctx).QueryContext(ctx, q+`n.short_name = ?`+byPath, query)
		if err != nil {
			return "", err
		}
		if hits, err = scanHits(rows); err != nil {
			return "", err
		}

		// 2. Suffix match: find methods by unqualified name ("RecordSuccessfulCall"
		//    matches short_name "CircuitBreaker.RecordSuccessfulCall").
		if len(hits) == 0 {
			rows2, err := p.store.q(ctx).QueryContext(ctx, q+`n.short_name LIKE ?`+byPath, "%."+query)
			if err != nil {
				return "", err
			}
			if hits, err = scanHits(rows2); err != nil {
				return "", err
			}
		}
	}

	if len(hits) == 0 {
		return p.fuzzyFallback(ctx, query)
	}
	// A name that several files declare, each for another build, is one symbol:
	// all its bodies are shown.
	symbols := map[string]bool{}
	for _, h := range hits {
		symbols[h.fqn] = true
	}
	if len(symbols) > 1 {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Query '%s' is ambiguous: %d symbols match. Ask for one of them:\n\n", query, len(symbols)))
		for _, h := range hits {
			sb.WriteString(fmt.Sprintf("- `%s` (%s in %s, lines %d-%d)\n", h.fqn, h.kind, h.relPath, h.lineStart, h.lineEnd))
		}
		return sb.String(), nil
	}

	var sb strings.Builder
	for _, h := range hits {
		absPath := filepath.Join(p.root, filepath.FromSlash(h.relPath))
		content, err := p.readFile(ctx, h.relPath, absPath)
		if err != nil {
			sb.WriteString(fmt.Sprintf("Error reading file %s: %v\n\n", h.relPath, err))
			continue
		}
		lines := strings.Split(string(content), "\n")
		ls, le := h.lineStart, h.lineEnd
		if ls < 1 {
			ls = 1
		}
		if le > len(lines) {
			le = len(lines)
		}
		ls = min(ls, le+1) // the file is shorter than when the graph read it
		snippet := strings.Join(lines[ls-1:le], "\n")

		sb.WriteString(fmt.Sprintf("### `%s` (%s) in `%s` (lines %d-%d)\n", h.fqn, h.kind, h.relPath, ls, le))
		ext := filepath.Ext(h.relPath)
		sb.WriteString(fmt.Sprintf("```%s\n%s\n```\n", LanguageFromExt(ext), snippet))
		sb.WriteString("\n")

		// For structs/interfaces: list ALL methods so the model knows what's available.
		if h.kind == "struct" || h.kind == "interface" {
			prefix := h.shortName + "."
			mRows, mErr := p.store.q(ctx).QueryContext(ctx,
				`SELECT short_name, line_start, line_end FROM nodes
				 WHERE short_name LIKE ? AND file_id = (SELECT file_id FROM nodes WHERE id = ?)
				 ORDER BY line_start`,
				prefix+"%", h.id)
			if mErr == nil {
				var methods []struct {
					sn     string
					ls, le int
				}
				for mRows.Next() {
					var sn string
					var ls2, le2 int
					if mRows.Scan(&sn, &ls2, &le2) == nil {
						methods = append(methods, struct {
							sn     string
							ls, le int
						}{sn, ls2, le2})
					}
				}
				mRows.Close()
				if len(methods) > 0 {
					sb.WriteString("**Methods (explore the one you need):**\n")
					for _, m := range methods {
						sb.WriteString(fmt.Sprintf("- `%s` (lines %d-%d)\n", m.sn, m.ls, m.le))
					}
					sb.WriteString("\n")
				}
			}
		}
	}
	// Multi-hop neighborhood (BFS) instead of a flat 1-hop list.
	sg, trErr := p.store.TraverseBFS(ctx, hits[0].fqn, ParseTraversalDirection(opt.Direction), TraversalOptions{
		MaxDepth:     opt.Depth,
		MaxNodes:     50,
		IncludeTypes: true,
	})
	if trErr == nil && sg != nil && (len(sg.Edges) > 0 || len(sg.Nodes) > 1) {
		sb.WriteString(FormatSubgraphContext(sg, 400))
		sb.WriteString("\n")
	}
	return sb.String(), nil
}

func (p *Provider) fuzzyFallback(ctx context.Context, query string) (string, error) {
	rows, err := p.store.q(ctx).QueryContext(ctx, `
        SELECT n.fqn, n.kind, GROUP_CONCAT(f.path, ', ') FROM nodes n JOIN files f ON n.file_id = f.id
        WHERE n.short_name LIKE ? GROUP BY n.fqn LIMIT 5`, "%"+query+"%")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var sugg []string
	for rows.Next() {
		var fqn, kind, path string
		if err := rows.Scan(&fqn, &kind, &path); err != nil {
			return "", fmt.Errorf("fuzzy fallback: scan suggestion: %w", err)
		}
		sugg = append(sugg, fmt.Sprintf("- `%s` (%s in %s)", fqn, kind, path))
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("fuzzy fallback: iterate suggestions: %w", err)
	}
	if len(sugg) == 0 {
		return fmt.Sprintf("Symbol '%s' is not in the code graph.", query), nil
	}
	return fmt.Sprintf("No exact match for symbol '%s'. Similar:\n%s", query, strings.Join(sugg, "\n")), nil
}

// appendImportsSection appends a "### Dependencies" section to sb for pkgPath.
// Silently skips if no import data is available.
func (p *Provider) appendImportsSection(ctx context.Context, sb *strings.Builder, pkgPath string) {
	// Find the full package FQN from a package-kind node in the package files.
	row := p.store.q(ctx).QueryRowContext(ctx, `
		SELECT DISTINCT n.fqn FROM nodes n JOIN files f ON n.file_id = f.id
		WHERE n.kind = 'package'
		  AND f.path LIKE ?
		  AND f.path NOT LIKE ?
		LIMIT 1`,
		pkgPath+"/%",
		pkgPath+"/%/%",
	)
	var pkgFQN string
	if err := row.Scan(&pkgFQN); err != nil {
		return
	}

	// Outgoing imports: what this package imports.
	outRows, err := p.store.q(ctx).QueryContext(ctx, `
		SELECT DISTINCT e.target_fqn FROM edges e
		JOIN nodes n ON e.source_id = n.id
		WHERE n.fqn = ? AND e.relation = 'imports'
		ORDER BY e.target_fqn`,
		pkgFQN,
	)
	if err != nil {
		return
	}
	defer outRows.Close()
	var outImports []string
	for outRows.Next() {
		var s string
		if err := outRows.Scan(&s); err != nil {
			return
		}
		outImports = append(outImports, s)
	}
	if err := outRows.Err(); err != nil {
		return
	}

	// Incoming imports: who imports this package.
	importers, err := p.Importers(ctx, pkgFQN)
	if err != nil {
		importers = nil
	}

	if len(outImports) == 0 && len(importers) == 0 {
		return
	}

	sb.WriteString("### Dependencies\n")
	if len(outImports) > 0 {
		sb.WriteString("**Imports:**\n")
		for _, imp := range outImports {
			sb.WriteString(fmt.Sprintf("- `%s`\n", imp))
		}
	}
	if len(importers) > 0 {
		sb.WriteString("**Imported by:**\n")
		for _, imp := range importers {
			sb.WriteString(fmt.Sprintf("- `%s`\n", imp))
		}
	}
	sb.WriteString("\n")
}

// isPackagePath returns true when query looks like a directory/package path:
// contains "/" and the part after the last "/" has no "." (not a symbol FQN).
func isPackagePath(query string) bool {
	slash := strings.LastIndex(query, "/")
	if slash < 0 {
		return false
	}
	after := query[slash+1:]
	return !strings.Contains(after, ".")
}

// explorePackage returns a structured overview of all symbols in a package
// (matched by file path prefix) without loading any function bodies.
// Output groups types, exported functions, and methods by receiver.
func (p *Provider) explorePackage(ctx context.Context, pkgPath string) (string, error) {
	// Files whose relative path starts with pkgPath + "/" (direct children only, not sub-packages).
	rows, err := p.store.q(ctx).QueryContext(ctx, `
		SELECT f.path, n.fqn, n.short_name, n.kind, n.line_start, n.line_end
		FROM nodes n JOIN files f ON n.file_id = f.id
		WHERE f.path LIKE ?
		  AND f.path NOT LIKE ?
		  AND n.kind != 'package'
		ORDER BY f.path, n.line_start`,
		pkgPath+"/%",
		pkgPath+"/%/%", // exclude sub-packages
	)
	if err != nil {
		return "", fmt.Errorf("explore package: query: %w", err)
	}
	defer rows.Close()

	type sym struct {
		relPath   string
		fqn       string
		shortName string
		kind      string
		lineStart int
		lineEnd   int
		others    []sym // the same name in other files, each for another build
	}
	places := func(s sym, at func(sym) string) string {
		out := at(s)
		for _, o := range s.others {
			out += ", " + at(o)
		}
		return out
	}
	var all []sym
	for rows.Next() {
		var s sym
		if err := rows.Scan(&s.relPath, &s.fqn, &s.shortName, &s.kind, &s.lineStart, &s.lineEnd); err != nil {
			return "", fmt.Errorf("explore package: scan: %w", err)
		}
		all = append(all, s)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("explore package: iterate: %w", err)
	}

	if len(all) == 0 {
		// Package may still be known (only a package-kind node, no symbols).
		// Try to show imports section before reporting "not found".
		var sb strings.Builder
		p.appendImportsSection(ctx, &sb, pkgPath)
		if sb.Len() > 0 {
			var out strings.Builder
			out.WriteString(fmt.Sprintf("## Package `%s` (no symbols)\n\n", pkgPath))
			out.WriteString(sb.String())
			out.WriteString("---\n")
			out.WriteString(fmt.Sprintf("→ Specific search: grep(\"pattern\", paths=[\"%s\"])\n", pkgPath))
			return out.String(), nil
		}
		return fmt.Sprintf("Package '%s' is not in the code graph, or is empty.\nTo list known packages: glob(\"**/*.go\").", pkgPath), nil
	}

	// Count unique files.
	fileSet := map[string]struct{}{}
	for _, s := range all {
		if !strings.HasSuffix(s.relPath, "_test.go") {
			fileSet[s.relPath] = struct{}{}
		}
	}

	// A name is listed once, with all its files.
	merged := all[:0:0]
	at := map[string]int{}
	for _, s := range all {
		if strings.HasSuffix(s.relPath, "_test.go") {
			continue
		}
		if i, ok := at[s.fqn]; ok {
			merged[i].others = append(merged[i].others, s)
			continue
		}
		at[s.fqn] = len(merged)
		merged = append(merged, s)
	}
	all = merged

	// Separate: types (struct/interface), methods, funcs (exported/unexported).
	type typeEntry struct {
		s           sym
		methodCnt   int
		methodNames []string
	}
	var types []typeEntry
	// method receiver → method short names
	methodsByRecv := map[string][]string{}
	var exportedFuncs []sym
	var unexportedFuncs []sym

	// Collect types and index methods.
	typeIndex := map[string]*typeEntry{}
	for _, s := range all {
		if s.kind == "struct" || s.kind == "interface" || s.kind == "type" {
			types = append(types, typeEntry{s: s})
		}
	}
	for i := range types {
		typeIndex[types[i].s.shortName] = &types[i]
	}
	for _, s := range all {
		switch s.kind {
		case "method":
			// short_name = "Receiver.MethodName"
			dot := strings.Index(s.shortName, ".")
			if dot > 0 {
				recv := s.shortName[:dot]
				mname := s.shortName[dot+1:]
				methodsByRecv[recv] = append(methodsByRecv[recv], mname)
				if e, ok := typeIndex[recv]; ok {
					e.methodCnt++
					e.methodNames = append(e.methodNames, mname)
				}
			}
		case "func":
			if len(s.shortName) > 0 && s.shortName[0] >= 'A' && s.shortName[0] <= 'Z' {
				exportedFuncs = append(exportedFuncs, s)
			} else {
				unexportedFuncs = append(unexportedFuncs, s)
			}
		}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("## Package `%s` (%d files)\n\n", pkgPath, len(fileSet)))

	// --- Types ---
	if len(types) > 0 {
		sb.WriteString("### Types (struct / interface)\n")
		for _, e := range types {
			line := fmt.Sprintf("- `%s` (%s, %s)", e.s.shortName, e.s.kind, places(e.s, func(s sym) string {
				return fmt.Sprintf("%s:%d-%d", filepath.Base(s.relPath), s.lineStart, s.lineEnd)
			}))
			if e.methodCnt > 0 {
				line += fmt.Sprintf(" — %d methods: %s", e.methodCnt, strings.Join(e.methodNames, ", "))
			}
			sb.WriteString(line + "\n")
		}
		sb.WriteString("\n")
	}

	// --- Exported funcs ---
	if len(exportedFuncs) > 0 {
		sb.WriteString("### Exported functions\n")
		for _, s := range exportedFuncs {
			sb.WriteString(fmt.Sprintf("- `%s` (%s)\n", s.shortName, places(s, func(s sym) string {
				return fmt.Sprintf("%s:%d", filepath.Base(s.relPath), s.lineStart)
			})))
		}
		sb.WriteString("\n")
	}

	// --- Unexported funcs (summarised per file) ---
	if len(unexportedFuncs) > 0 {
		byFile := map[string][]string{}
		for _, s := range unexportedFuncs {
			for _, s := range append([]sym{s}, s.others...) {
				base := filepath.Base(s.relPath)
				byFile[base] = append(byFile[base], s.shortName)
			}
		}
		sb.WriteString("### Unexported functions (by file)\n")
		for file, names := range byFile {
			sb.WriteString(fmt.Sprintf("- **%s**: %s\n", file, strings.Join(names, ", ")))
		}
		sb.WriteString("\n")
	}

	// --- Orphan methods (receiver not in types list, e.g. defined in another file) ---
	for recv, methods := range methodsByRecv {
		if _, found := typeIndex[recv]; !found {
			sb.WriteString(fmt.Sprintf("### Methods of `%s` (type declared outside the package or in another file)\n", recv))
			sb.WriteString("- " + strings.Join(methods, ", ") + "\n\n")
		}
	}

	// Dependencies (imports / imported-by).
	p.appendImportsSection(ctx, &sb, pkgPath)

	sb.WriteString("---\n")
	sb.WriteString(fmt.Sprintf("→ Type details: explore(\"Agent\") · Whole method: explore(\"Agent.Run\") · Specific search: grep(\"pattern\", paths=[\"%s\"])\n", pkgPath))

	return sb.String(), nil
}

// callersQuery takes the FQN twice.
const callersQuery = `
        SELECT n.id, n.file_id, n.fqn, n.short_name, n.kind, n.line_start, n.line_end, n.complexity
        FROM edges e
		JOIN nodes n ON e.source_id = n.id
        WHERE (e.target_id = (SELECT id FROM nodes WHERE fqn = ? LIMIT 1) OR e.target_fqn = ?)
		  AND e.relation IN ('calls','instantiates')
		ORDER BY (SELECT path FROM files WHERE id = n.file_id), n.line_start`

// Callers returns all nodes that have a "calls" or "instantiates" edge whose
// target_fqn equals the given fqn.
func (p *Provider) Callers(ctx context.Context, fqn string) ([]Node, error) {
	// By id once resolved, by FQN before that: two index lookups on edges,
	// where the join on the target's fqn scanned them all (DATA-6).
	rows, err := p.store.q(ctx).QueryContext(ctx, callersQuery, fqn, fqn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	nodes, err := scanNodes(rows)
	seen := map[string]bool{} // a name that several files declare is one caller
	return slices.DeleteFunc(nodes, func(n Node) bool {
		had := seen[n.FQN]
		seen[n.FQN] = true
		return had
	}), err
}

// Callees returns all edges originating from the node with the given fqn.
func (p *Provider) Callees(ctx context.Context, fqn string) ([]Edge, error) {
	rows, err := p.store.q(ctx).QueryContext(ctx, `
        SELECT DISTINCT e.target_fqn, e.relation FROM edges e
        JOIN nodes n ON e.source_id = n.id
        WHERE n.fqn = ?`, fqn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Edge
	for rows.Next() {
		e := Edge{SourceFQN: fqn}
		if err := rows.Scan(&e.TargetFQN, &e.Relation); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Importers returns FQNs of all packages that import the given package FQN.
func (p *Provider) Importers(ctx context.Context, packageFQN string) ([]string, error) {
	rows, err := p.store.q(ctx).QueryContext(ctx, `
        SELECT DISTINCT n.fqn FROM edges e
        JOIN nodes n ON e.source_id = n.id
        WHERE e.target_fqn = ? AND e.relation = 'imports' AND n.kind = 'package'`, packageFQN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func scanNodes(rows *sql.Rows) ([]Node, error) {
	var out []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.FileID, &n.FQN, &n.ShortName, &n.Kind, &n.LineStart, &n.LineEnd, &n.Complexity); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// readFile is the file as the caller sees it: a turn's staged version when
// the context carries one (LLM-11), else the disk.
func (p *Provider) readFile(ctx context.Context, rel, abs string) ([]byte, error) {
	if b, ok := overlayRead(ctx, rel); ok {
		return b, nil
	}
	return os.ReadFile(abs)
}
