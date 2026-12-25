package ckg

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// StagedFile is a file as a turn has it before its edits are applied: the
// content staged for a slash-separated path under the root. Gone is a file the
// turn deleted: in its view there is none, and Content is empty.
type StagedFile struct {
	Path    string
	Content []byte
	Gone    bool
}

// The order of the store's locks: refreshMu, then indexMu, then the store's one
// connection. A refresh writes in that order, and an overlay holds the
// connection for as long as an answer takes. It took indexMu under it, in the
// traversals, so an explore and a refresh each waited for what the other held,
// and nothing but a restart ended it. Now an overlay takes indexMu first and
// keeps it, and what is read under one takes neither again (readLock).

// readLock holds the graph's writers out for a read and returns what ends
// that. Under an overlay they are held out already, and asking again would wait
// for ever behind a writer that waits for the overlay.
func (s *Store) readLock(ctx context.Context) (unlock func()) {
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil && sc.store == s {
		return func() {}
	}
	s.indexMu.RLock()
	return s.indexMu.RUnlock
}

// overlayScope is what a context carries while the graph answers from a
// turn's staged files: the connection whose temp schema shadows the graph's
// tables, the staged files themselves, by path, and the reader that serves the
// content of any other spelling of one.
type overlayScope struct {
	store *Store
	conn  *sql.Conn
	files map[string]StagedFile
	read  func(rel string) ([]byte, bool)
}

type overlayKey struct{}

// q is where a read goes: the overlay connection the context carries, else
// the store's pool.
func (s *Store) q(ctx context.Context) queryer {
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil && sc.conn != nil {
		return sc.conn
	}
	return s.db
}

// overlayRead is the staged content of rel when the context carries an
// overlay that has it.
func overlayRead(ctx context.Context, rel string) ([]byte, bool) {
	sc, ok := ctx.Value(overlayKey{}).(*overlayScope)
	if !ok || sc == nil {
		return nil, false
	}
	if f, ok := sc.files[rel]; ok {
		return f.Content, !f.Gone
	}
	if sc.read == nil {
		return nil, false
	}
	return sc.read(rel)
}

// overlayGone reports a file deleted in the overlay the context carries.
// overlayRead has nothing for one either, but the disk still does.
func overlayGone(ctx context.Context, rel string) bool {
	sc, ok := ctx.Value(overlayKey{}).(*overlayScope)
	return ok && sc != nil && sc.files[rel].Gone
}

// The overlay's schema. SQLite resolves an unqualified table name in the
// temp schema before main, so views named files, nodes, edges, imports and
// file_imports stand in for the graph's tables on the one connection that has
// them: the graph without the replaced files' rows, plus the staged files' own.
// An edge from the graph into a replaced file points at the staged node of the
// same FQN, and at nothing when there is none. The node of a package a file of
// which is staged, gone, or moved to another package is replaced too, whichever
// file holds it: what the package imports is its files' imports taken together.
// A view has every column of its table, in the table's order.
const overlayDDL = `
CREATE TEMP TABLE ov_files (
    id INTEGER PRIMARY KEY, path TEXT NOT NULL, hash TEXT NOT NULL, language TEXT NOT NULL,
    module_path TEXT, package TEXT, updated_at DATETIME NOT NULL,
    mtime_ns INTEGER NOT NULL DEFAULT 0, size INTEGER NOT NULL DEFAULT -1,
    package_fqn TEXT, linked INTEGER NOT NULL DEFAULT 0);
CREATE TEMP TABLE ov_nodes (
    id INTEGER PRIMARY KEY, file_id INTEGER NOT NULL, fqn TEXT NOT NULL, short_name TEXT NOT NULL,
    kind TEXT NOT NULL, line_start INTEGER NOT NULL, line_end INTEGER NOT NULL,
    complexity INTEGER NOT NULL DEFAULT 0, package TEXT NOT NULL DEFAULT '');
CREATE INDEX temp.ov_nodes_fqn ON ov_nodes(fqn);
CREATE INDEX temp.ov_nodes_short ON ov_nodes(short_name);
CREATE INDEX temp.ov_nodes_pkg ON ov_nodes(package, short_name);
CREATE TEMP TABLE ov_edges (
    id INTEGER PRIMARY KEY, source_id INTEGER NOT NULL, target_id INTEGER, target_fqn TEXT NOT NULL,
    relation TEXT NOT NULL, is_external INTEGER NOT NULL DEFAULT 0, called_as TEXT);
CREATE INDEX temp.ov_edges_src ON ov_edges(source_id);
CREATE INDEX temp.ov_edges_tgt ON ov_edges(target_id);
CREATE INDEX temp.ov_edges_tfqn ON ov_edges(target_fqn);
CREATE UNIQUE INDEX temp.ov_edges_unique ON ov_edges(source_id, target_fqn, relation);
CREATE TEMP TABLE ov_imports (
    file_id INTEGER NOT NULL, line INTEGER NOT NULL, raw TEXT NOT NULL, name TEXT NOT NULL DEFAULT '',
    type_only INTEGER NOT NULL DEFAULT 0, lazy INTEGER NOT NULL DEFAULT 0);
CREATE INDEX temp.ov_imports_file ON ov_imports(file_id);
CREATE TEMP TABLE ov_file_imports (
    file_id INTEGER NOT NULL, target_fqn TEXT NOT NULL, is_external INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (file_id, target_fqn)) WITHOUT ROWID;
CREATE TEMP TABLE ov_replaced_files (id INTEGER PRIMARY KEY);
CREATE TEMP TABLE ov_replaced_nodes (id INTEGER PRIMARY KEY);
CREATE TEMP VIEW files AS
  SELECT id, path, hash, language, module_path, package, updated_at, mtime_ns, size, package_fqn, linked FROM main.files
   WHERE id NOT IN (SELECT id FROM temp.ov_replaced_files)
  UNION ALL
  SELECT id, path, hash, language, module_path, package, updated_at, mtime_ns, size, package_fqn, linked FROM temp.ov_files;
CREATE TEMP VIEW nodes AS
  SELECT id, file_id, fqn, short_name, kind, line_start, line_end, complexity, package FROM main.nodes
   WHERE id NOT IN (SELECT id FROM temp.ov_replaced_nodes)
  UNION ALL
  SELECT id, file_id, fqn, short_name, kind, line_start, line_end, complexity, package FROM temp.ov_nodes;
CREATE TEMP VIEW edges AS
  SELECT id, source_id, target_id, target_fqn, relation, is_external, called_as FROM main.edges
   WHERE source_id NOT IN (SELECT id FROM temp.ov_replaced_nodes)
     AND (target_id IS NULL OR target_id NOT IN (SELECT id FROM temp.ov_replaced_nodes))
  UNION ALL
  SELECT id, source_id, target_id, target_fqn, relation, is_external, called_as FROM temp.ov_edges;
CREATE TEMP VIEW imports AS
  SELECT file_id, line, raw, name, type_only, lazy FROM main.imports
   WHERE file_id NOT IN (SELECT id FROM temp.ov_replaced_files)
  UNION ALL
  SELECT file_id, line, raw, name, type_only, lazy FROM temp.ov_imports;
CREATE TEMP VIEW file_imports AS
  SELECT file_id, target_fqn, is_external FROM main.file_imports
   WHERE file_id NOT IN (SELECT id FROM temp.ov_replaced_files)
  UNION ALL
  SELECT file_id, target_fqn, is_external FROM temp.ov_file_imports;
`

const overlayDropDDL = `
DROP VIEW IF EXISTS temp.file_imports;
DROP VIEW IF EXISTS temp.imports;
DROP VIEW IF EXISTS temp.edges;
DROP VIEW IF EXISTS temp.nodes;
DROP VIEW IF EXISTS temp.files;
DROP TABLE IF EXISTS temp.ov_file_imports;
DROP TABLE IF EXISTS temp.ov_imports;
DROP TABLE IF EXISTS temp.ov_edges;
DROP TABLE IF EXISTS temp.ov_nodes;
DROP TABLE IF EXISTS temp.ov_files;
DROP TABLE IF EXISTS temp.ov_replaced_files;
DROP TABLE IF EXISTS temp.ov_replaced_nodes;
`

// OverlayContext gives ctx a view of the graph in which the staged files
// stand for their paths (LLM-11): the graph used to answer explore from the
// disk while the model's edits sat in the turn's overlay, so a symbol the
// model had just written was unknown and the one it had just removed was
// still there. Every read under the returned context goes through a
// connection of its own whose temp schema shadows the graph's tables;
// nothing is written to the graph, and no other connection sees the staged
// rows. read serves the staged content for the snippets the answers quote.
// release ends it: the temp schema is dropped before the connection returns
// to the pool, since a pooled connection that kept the views would shadow
// the graph for whoever got it next. A file the parser does not know, or
// cannot parse, stays as the graph has it; one the graph would leave out once
// it was written (ignored, over the size limit) is left out.
//
// The settings imports are read by (go.mod, package.json, tsconfig.json and
// what it extends) are looked at in their staged form too, also when nothing
// else is staged. A staged go.mod names the staged files alone: one that
// renames its module does not move the files the edits left alone into the new
// module, which the graph does only once the go.mod is on disk.
//
// The store is one connection (NewStore), and the overlay holds it until
// release, with the graph's writers kept out: a read under the returned
// context goes through it, a read with any other context waits for it. Answer
// the whole question under the one context, then release; never read the
// disk's graph beside a held overlay on the same goroutine.
func (o *Orchestrator) OverlayContext(ctx context.Context, files []StagedFile, read func(rel string) ([]byte, bool)) (context.Context, func(), error) {
	none := func() {}
	if o == nil || o.store == nil {
		return ctx, none, nil
	}
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil && sc.store == o.store {
		return ctx, none, errors.New("graph overlay: the context has one already") // which holds the connection
	}
	byPath := make(map[string]StagedFile, len(files))
	for _, f := range files {
		f.Path = strings.TrimPrefix(filepath.ToSlash(f.Path), "./")
		if f.Gone {
			f.Content = nil
		}
		byPath[f.Path] = f
	}
	var code []StagedFile
	settings := false
	modules := map[string]string{} // the staged go.mod files' own, by directory
	for _, p := range slices.Sorted(maps.Keys(byPath)) {
		f := byPath[p]
		switch {
		case Indexable(filepath.Ext(p)):
			f.Gone = f.Gone || len(f.Content) > maxFileBytes || o.scanner.ignores.ignored(p, false)
			code = append(code, f)
		case path.Base(p) == "go.mod":
			settings = true
			if module, err := parseModuleDirective(bytes.NewReader(f.Content)); err == nil {
				modules[parentDir(p)] = module
			}
		case path.Ext(p) == ".json": // a tsconfig may extend one of any name
			settings = true
		}
	}
	if len(code) == 0 && !settings {
		return ctx, none, nil
	}
	unlock := o.store.readLock(ctx)
	if o.store.db == nil {
		unlock()
		return ctx, none, nil
	}
	conn, err := o.store.db.Conn(ctx)
	if err != nil {
		unlock()
		return ctx, none, fmt.Errorf("graph overlay: %w", err)
	}
	release := sync.OnceFunc(func() {
		_, _ = conn.ExecContext(context.Background(), overlayDropDDL)
		_ = conn.Close()
		unlock()
	})
	if err := o.buildOverlay(ctx, conn, code, modules); err != nil {
		release()
		return ctx, none, fmt.Errorf("graph overlay: %w", err)
	}
	return context.WithValue(ctx, overlayKey{}, &overlayScope{store: o.store, conn: conn, files: byPath, read: read}), release, nil
}

// buildOverlay fills the temp schema on conn: the staged files parsed, their
// paths' rows in the graph set aside with those of the files that are gone,
// their edges resolved against the graph as the views now show it.
//
// In one transaction: a statement on its own is one too, and a file has
// hundreds of edges.
func (o *Orchestrator) buildOverlay(ctx context.Context, conn *sql.Conn, files []StagedFile, modules map[string]string) error {
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return err
	}
	err := o.fillOverlay(ctx, conn, files, modules)
	if err == nil {
		_, err = conn.ExecContext(ctx, "COMMIT")
	}
	if err != nil {
		_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
	}
	return err
}

func (o *Orchestrator) fillOverlay(ctx context.Context, conn *sql.Conn, files []StagedFile, modules map[string]string) error {
	if _, err := conn.ExecContext(ctx, overlayDDL); err != nil {
		return err
	}
	b := &overlayBuild{conn: conn, nextID: -1, packages: map[string]bool{}}
	for _, f := range files {
		var p parsedFile
		if !f.Gone {
			var err error
			if p, err = o.parseSource(ctx, f.Path, f.Content, modules); err != nil {
				continue
			}
			p.stamp = FileStamp{Hash: ContentHash(f.Content), Size: int64(len(f.Content))}
		}
		if err := b.setAside(ctx, f.Path); err != nil {
			return err
		}
		if !f.Gone {
			if err := b.addFile(ctx, p); err != nil {
				return err
			}
		}
	}
	// The packages' nodes go before any is added: every file's nodes, then the
	// edges, which resolve against them.
	packages := slices.Sorted(maps.Keys(b.packages))
	for _, pkg := range packages {
		if _, err := conn.ExecContext(ctx, `INSERT OR IGNORE INTO temp.ov_replaced_nodes SELECT id FROM main.nodes WHERE kind = 'package' AND fqn = ?`, pkg); err != nil {
			return err
		}
	}
	if err := b.addNodes(ctx); err != nil {
		return err
	}
	for _, pkg := range packages {
		if err := b.keepPackage(ctx, pkg); err != nil {
			return err
		}
	}
	// First of the edges: they keep the ids they have in the graph.
	if err := b.redirectEdges(ctx); err != nil {
		return err
	}
	for _, pkg := range packages {
		if err := b.addPackageImports(ctx, pkg); err != nil {
			return err
		}
	}
	return b.addEdges(ctx)
}

// overlayBuild is an overlay being filled. Its files and nodes get negative
// ids, so they never collide with the graph's.
type overlayBuild struct {
	conn   *sql.Conn
	parsed []parsedFile       // the i-th one's file id is -(i+1)
	ids    []map[string]int64 // of the i-th one's nodes, by FQN
	nextID int64              // the next node's
	// packages are those that lose or gain a file, whose nodes are replaced.
	packages map[string]bool
}

// setAside hides what the graph has of a file.
func (b *overlayBuild) setAside(ctx context.Context, rel string) error {
	var id int64
	var pkg sql.NullString
	err := b.conn.QueryRowContext(ctx, `SELECT id, package_fqn FROM main.files WHERE path = ?`, rel).Scan(&id, &pkg)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if pkg.Valid {
		b.packages[pkg.String] = true
	}
	if _, err := b.conn.ExecContext(ctx, `INSERT INTO temp.ov_replaced_files VALUES (?)`, id); err != nil {
		return err
	}
	_, err = b.conn.ExecContext(ctx, `INSERT OR IGNORE INTO temp.ov_replaced_nodes SELECT id FROM main.nodes WHERE file_id = ?`, id)
	return err
}

// addFile adds a staged file and what it imports, as Store.saveFile writes it.
func (b *overlayBuild) addFile(ctx context.Context, p parsedFile) error {
	b.parsed = append(b.parsed, p)
	id := -len(b.parsed)
	pkg := p.packageFQN()
	if pkg.Valid {
		b.packages[pkg.String] = true
	}
	if _, err := b.conn.ExecContext(ctx,
		`INSERT INTO temp.ov_files (id, path, hash, language, module_path, package, updated_at, mtime_ns, size, package_fqn, linked) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?, 1)`,
		id, p.rel, p.stamp.Hash, p.lang, p.module, p.pkgName, time.Now(), p.stamp.Size, pkg); err != nil {
		return err
	}
	for _, i := range p.imports {
		if _, err := b.conn.ExecContext(ctx, `INSERT INTO temp.ov_imports (file_id, line, raw, name, type_only, lazy) VALUES (?, ?, ?, ?, ?, ?)`,
			id, i.Line, i.Raw, i.Name, i.TypeOnly, i.Lazy); err != nil {
			return err
		}
	}
	for _, e := range p.edges {
		if !p.ofPackage(e) {
			continue
		}
		if _, err := b.conn.ExecContext(ctx, `INSERT OR IGNORE INTO temp.ov_file_imports (file_id, target_fqn, is_external) VALUES (?, ?, ?)`,
			id, e.TargetFQN, e.IsExternal || isExternalTarget(e.TargetFQN, p.module)); err != nil {
			return err
		}
	}
	return nil
}

// addNodes adds the staged files' symbols.
func (b *overlayBuild) addNodes(ctx context.Context) error {
	find, err := b.conn.PrepareContext(ctx, `SELECT id FROM nodes WHERE fqn = ? LIMIT 1`)
	if err != nil {
		return err
	}
	defer find.Close()
	add, err := b.conn.PrepareContext(ctx,
		`INSERT INTO temp.ov_nodes (id, file_id, fqn, short_name, kind, line_start, line_end, complexity, package) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer add.Close()
	b.ids = make([]map[string]int64, len(b.parsed))
	for i, p := range b.parsed {
		b.ids[i] = make(map[string]int64, len(p.nodes))
		for _, n := range p.nodes {
			// A node another file declares too (a package's) stays that
			// file's row: the graph keeps one row per FQN.
			var existing int64
			err := find.QueryRowContext(ctx, n.FQN).Scan(&existing)
			if err == nil {
				b.ids[i][n.FQN] = existing
				continue
			}
			if err != sql.ErrNoRows {
				return err
			}
			pkg := n.Package
			if pkg == "" {
				pkg = p.pkgName
			}
			if _, err := add.ExecContext(ctx, b.nextID, -(i + 1), n.FQN, n.ShortName, n.Kind, n.LineStart, n.LineEnd, n.Complexity, pkg); err != nil {
				return err
			}
			b.ids[i][n.FQN] = b.nextID
			b.nextID--
		}
	}
	return nil
}

// keepPackage gives a replaced package its node back when only files the edits
// left alone are in it (handOverPackage). One with no file left stays away.
func (b *overlayBuild) keepPackage(ctx context.Context, pkg string) error {
	res, err := b.conn.ExecContext(ctx, `
		INSERT INTO temp.ov_nodes (id, file_id, fqn, short_name, kind, line_start, line_end, complexity, package)
		SELECT ?1, (SELECT MIN(id) FROM files WHERE package_fqn = ?2), fqn, short_name, kind, line_start, line_end, complexity, package
		  FROM main.nodes
		 WHERE fqn = ?2 AND kind = 'package' AND EXISTS (SELECT 1 FROM files WHERE package_fqn = ?2)
		   AND NOT EXISTS (SELECT 1 FROM nodes WHERE fqn = ?2)`, b.nextID, pkg)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n > 0 {
		b.nextID--
	}
	return nil
}

// addPackageImports gives a replaced package the imports of all its files
// (syncPackageImports). The tables are asked, not the views: a join of views
// is a scan of all that is behind them.
func (b *overlayBuild) addPackageImports(ctx context.Context, pkg string) error {
	_, err := b.conn.ExecContext(ctx, `
		INSERT OR IGNORE INTO temp.ov_edges (source_id, target_id, target_fqn, relation, is_external)
		SELECT source, target, fqn, 'imports', CASE WHEN target IS NULL THEN external ELSE 0 END
		FROM (SELECT p.id AS source, (SELECT id FROM nodes WHERE fqn = i.fqn) AS target, i.fqn, MIN(i.external) AS external
		      FROM temp.ov_nodes p JOIN (
		        SELECT i.target_fqn AS fqn, i.is_external AS external FROM main.files f JOIN main.file_imports i ON i.file_id = f.id
		         WHERE f.package_fqn = ?1 AND f.id NOT IN (SELECT id FROM temp.ov_replaced_files)
		        UNION ALL
		        SELECT i.target_fqn, i.is_external FROM temp.ov_files f JOIN temp.ov_file_imports i ON i.file_id = f.id
		         WHERE f.package_fqn = ?1) i
		      WHERE p.fqn = ?1 GROUP BY i.fqn)`, pkg)
	return err
}

// redirectEdges points the edges from the graph into what was set aside at the
// nodes that stand for it now. They are moved, not worked out in the view: a
// target the view computes is one no index finds, and every hop of a traversal
// scanned every edge.
func (b *overlayBuild) redirectEdges(ctx context.Context) error {
	_, err := b.conn.ExecContext(ctx, `
		INSERT INTO temp.ov_edges (id, source_id, target_id, target_fqn, relation, is_external, called_as)
		SELECT e.id, e.source_id, (SELECT o.id FROM temp.ov_nodes o WHERE o.fqn = e.target_fqn LIMIT 1),
		       e.target_fqn, e.relation, e.is_external, e.called_as
		  FROM temp.ov_replaced_nodes r CROSS JOIN main.edges e ON e.target_id = r.id
		 WHERE e.source_id NOT IN (SELECT id FROM temp.ov_replaced_nodes)`)
	return err
}

// addEdges adds what the staged files' symbols call and use.
func (b *overlayBuild) addEdges(ctx context.Context) error {
	sel, err := b.conn.PrepareContext(ctx, selExactTarget)
	if err != nil {
		return err
	}
	defer sel.Close()
	add, err := b.conn.PrepareContext(ctx,
		`INSERT OR IGNORE INTO temp.ov_edges (source_id, target_id, target_fqn, relation, is_external, called_as) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer add.Close()
	l, err := newLinker(ctx, b.conn)
	if err != nil {
		return err
	}
	defer l.close()
	for i, p := range b.parsed {
		site := callSite{lang: p.lang, path: p.rel, pkg: p.pkgName}
		for _, e := range p.edges {
			if e.Relation == "imports" {
				site.imports = append(site.imports, e.TargetFQN)
			}
		}
		for _, e := range p.edges {
			sourceID, ok := b.ids[i][e.SourceFQN]
			if !ok || p.ofPackage(e) {
				continue
			}
			targetID, err := exactTarget(ctx, sel, e, p.lang)
			if err != nil {
				return err
			}
			targetFQN := e.TargetFQN
			var calledAs sql.NullString
			if isCall(e.Relation) && !qualified(targetFQN) && !(p.lang == "go" && e.IsExternal) {
				target, err := l.resolve(ctx, targetFQN, site)
				if err != nil {
					return err
				}
				if target != nil {
					calledAs = sql.NullString{String: targetFQN, Valid: true}
					targetID, targetFQN = &target.id, target.fqn
				}
			}
			ext := 0
			if targetID == nil && (e.IsExternal || isExternalTarget(targetFQN, p.module)) {
				ext = 1
			}
			if _, err := add.ExecContext(ctx, sourceID, targetID, targetFQN, e.Relation, ext, calledAs); err != nil {
				return err
			}
		}
	}
	return nil
}
