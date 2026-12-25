package ckg

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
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
	// gaps is what OverlayGaps says.
	gaps []string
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

// GapStagedModule: a staged go.mod changes the module some files are in, and
// those the turn left alone stay under their old names until it is written.
const GapStagedModule = "staged_module_file"

// OverlayGaps names, by fixed codes, where the graph under the overlay ctx
// carries is not the one its files will make once they are written. There is
// none without an overlay.
func OverlayGaps(ctx context.Context) []string {
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil {
		return slices.Clone(sc.gaps)
	}
	return nil
}

// The overlay's schema. SQLite resolves an unqualified table name in the
// temp schema before main, so views named files, nodes, edges, imports and
// file_imports stand in for the graph's tables on the one connection that has
// them: the graph without the replaced files' rows, plus the staged files' own.
// An edge of a file left alone that the staged ones give another target is moved
// to ov_edges (moveEdges). The node of a package a file of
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
CREATE TEMP TABLE ov_moved_edges (id INTEGER PRIMARY KEY);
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
     AND id NOT IN (SELECT id FROM temp.ov_moved_edges)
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
DROP TABLE IF EXISTS temp.ov_moved_edges;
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
// module, which the graph does only once the go.mod is on disk (OverlayGaps
// says so). In all else the graph under an overlay is the one its files make.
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
	var gaps []string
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
			was, from := o.scanner.modules.of(parentDir(p), nil)
			if is, at := o.scanner.modules.of(parentDir(p), modules); (is != was || at != from) && len(gaps) == 0 {
				gaps = append(gaps, GapStagedModule)
			}
		case path.Ext(p) == ".json": // a tsconfig may extend one of any name
			settings = true
		}
	}
	if len(code) == 0 && !settings {
		return ctx, none, nil
	}
	unlock := o.store.readLock(ctx)
	var conn *sql.Conn
	built := false
	// The one way out, whatever ended the build: an error, a cancelled context
	// or a panic, which the tools' runner survives.
	release := sync.OnceFunc(func() {
		defer unlock()
		if conn == nil {
			return
		}
		defer conn.Close()
		if !built {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK") // an error where there is none to roll back
		}
		if _, err := conn.ExecContext(context.Background(), overlayDropDDL); err != nil {
			// Whoever got this one next would read our views for the graph.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	})
	defer func() {
		if !built {
			release()
		}
	}()
	if o.store.db == nil {
		return ctx, none, nil
	}
	var err error
	if conn, err = o.store.db.Conn(ctx); err != nil {
		return ctx, none, fmt.Errorf("graph overlay: %w", err)
	}
	octx := context.WithValue(ctx, overlayKey{}, &overlayScope{store: o.store, conn: conn, files: byPath, read: read, gaps: gaps})
	// In one transaction: a statement on its own is one too, and a file has
	// hundreds of edges. It begins and ends whatever becomes of ctx: the driver
	// says "cancelled" of a statement that has run to its end, too.
	if _, err = conn.ExecContext(context.WithoutCancel(ctx), "BEGIN"); err == nil {
		if err = o.fillOverlay(octx, conn, code, modules); err == nil {
			_, err = conn.ExecContext(context.WithoutCancel(ctx), "COMMIT")
		}
	}
	if err != nil {
		return ctx, none, fmt.Errorf("graph overlay: %w", err)
	}
	built = true
	return octx, release, nil
}

// fillOverlay fills the temp schema on conn: the staged files parsed, their
// paths' rows in the graph set aside with those of the files that are gone,
// the edges, theirs and those into them, resolved against the graph as the
// views now show it. ctx carries the overlay: a page is parsed with the
// stylesheets as they are staged.
func (o *Orchestrator) fillOverlay(ctx context.Context, conn *sql.Conn, files []StagedFile, modules map[string]string) error {
	if _, err := conn.ExecContext(ctx, overlayDDL); err != nil {
		return err
	}
	b := &overlayBuild{conn: conn, nextID: -1, packages: map[string]bool{}, names: map[string]bool{}}
	pages, err := o.pagesOf(ctx, conn, files)
	if err != nil {
		return err
	}
	for _, f := range append(files, pages...) {
		var p parsedFile
		if !f.Gone {
			if p, err = o.parseSource(ctx, f.Path, f.Content, modules); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				continue
			}
			p.stamp = FileStamp{Hash: ContentHash(f.Content), Size: int64(len(f.Content))}
		}
		if err := b.setAside(ctx, f.Path, symbolsOf(p)); err != nil {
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
	l, err := newLinker(ctx, conn)
	if err != nil {
		return err
	}
	defer l.close()
	// First of the edges: they keep the ids they have in the graph.
	if err := b.moveEdges(ctx, l); err != nil {
		return err
	}
	for _, pkg := range packages {
		if err := b.addPackageImports(ctx, pkg); err != nil {
			return err
		}
	}
	return b.addEdges(ctx, l)
}

// pagesOf are the files the edits leave alone that a staged stylesheet, or one
// that is gone, styles: what is styled in them is worked out when they are
// parsed (pagesLinking).
func (o *Orchestrator) pagesOf(ctx context.Context, conn *sql.Conn, files []StagedFile) ([]StagedFile, error) {
	staged := map[string]bool{}
	for _, f := range files {
		staged[f.Path] = true
	}
	var out []StagedFile
	for _, f := range files {
		if !strings.EqualFold(path.Ext(f.Path), ".css") {
			continue
		}
		pages, err := pagesWith(ctx, conn, f.Path)
		if err != nil {
			return nil, err
		}
		for _, p := range pages {
			if staged[p] {
				continue
			}
			staged[p] = true
			// One that cannot be read stays as the graph has it.
			if src, err := o.scanner.readFile(filepath.Join(o.root, filepath.FromSlash(p))); err == nil {
				out = append(out, StagedFile{Path: p, Content: src})
			}
		}
	}
	return out, nil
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
	// names are those a symbol got or lost: calls to them may mean another.
	names map[string]bool
}

// setAside hides what the graph has of a file, which has the symbols after
// now.
func (b *overlayBuild) setAside(ctx context.Context, rel string, after map[symbolKey]bool) error {
	before, err := symbolsOfFile(ctx, b.conn, "main.", rel)
	if err != nil {
		return err
	}
	maps.Copy(b.names, renamed(before, after))
	var id int64
	var pkg sql.NullString
	err = b.conn.QueryRowContext(ctx, `SELECT id, package_fqn FROM main.files WHERE path = ?`, rel).Scan(&id, &pkg)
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
			id, e.TargetFQN, isExternal(e, p.lang, p.module)); err != nil {
			return err
		}
	}
	return nil
}

// addNodes adds the staged files' symbols.
func (b *overlayBuild) addNodes(ctx context.Context) error {
	find, err := b.conn.PrepareContext(ctx, `SELECT id FROM nodes WHERE fqn = ? AND kind = 'package'`)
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
		own := map[string]int64{} // the rows the file has
		for _, n := range p.nodes {
			// A package has one row, whatever files it is in: one that another
			// file has stays that file's.
			if n.Kind == "package" {
				var existing int64
				err := find.QueryRowContext(ctx, n.FQN).Scan(&existing)
				if err == nil {
					b.ids[i][n.FQN] = existing
					continue
				}
				if err != sql.ErrNoRows {
					return err
				}
			}
			pkg := n.Package
			if pkg == "" {
				pkg = p.pkgName
			}
			if had, ok := own[n.FQN]; ok { // declared twice in the file: the last
				if _, err := b.conn.ExecContext(ctx,
					`UPDATE temp.ov_nodes SET short_name = ?, kind = ?, line_start = ?, line_end = ?, complexity = ?, package = ? WHERE id = ?`,
					n.ShortName, n.Kind, n.LineStart, n.LineEnd, n.Complexity, pkg, had); err != nil {
					return err
				}
				continue
			}
			if _, err := add.ExecContext(ctx, b.nextID, -(i + 1), n.FQN, n.ShortName, n.Kind, n.LineStart, n.LineEnd, n.Complexity, pkg); err != nil {
				return err
			}
			b.ids[i][n.FQN], own[n.FQN] = b.nextID, b.nextID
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
		   AND NOT EXISTS (SELECT 1 FROM nodes WHERE fqn = ?2 AND kind = 'package')`, b.nextID, pkg)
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
		FROM (SELECT p.id AS source, (SELECT id FROM nodes WHERE fqn = i.fqn`+firstOfName+`) AS target, i.fqn, MIN(i.external) AS external
		      FROM temp.ov_nodes p JOIN (
		        SELECT i.target_fqn AS fqn, i.is_external AS external FROM main.files f JOIN main.file_imports i ON i.file_id = f.id
		         WHERE f.package_fqn = ?1 AND f.id NOT IN (SELECT id FROM temp.ov_replaced_files)
		        UNION ALL
		        SELECT i.target_fqn, i.is_external FROM temp.ov_files f JOIN temp.ov_file_imports i ON i.file_id = f.id
		         WHERE f.package_fqn = ?1) i
		      WHERE p.fqn = ?1 AND p.kind = 'package' GROUP BY i.fqn)`, pkg)
	return err
}

// moveEdges gives the edges of the files left alone the targets they have now:
// those into what was set aside, those that waited for a symbol a staged file
// has, and the calls to a name that a symbol got or lost (reopenCalls). They
// are moved, not worked out in the view: a target the view computes is one no
// index finds, and every hop of a traversal scanned every edge.
func (b *overlayBuild) moveEdges(ctx context.Context, l *linker) error {
	const alone = ` e.source_id NOT IN (SELECT id FROM temp.ov_replaced_nodes)`
	const move = `INSERT OR IGNORE INTO temp.ov_edges (id, source_id, target_id, target_fqn, relation, is_external, called_as) `
	if _, err := b.conn.ExecContext(ctx, move+`
		SELECT e.id, e.source_id, (SELECT id FROM nodes WHERE fqn = e.target_fqn`+firstOfName+`),
		       e.target_fqn, e.relation, e.is_external, e.called_as
		  FROM temp.ov_replaced_nodes r CROSS JOIN main.edges e ON e.target_id = r.id
		 WHERE`+alone); err != nil {
		return err
	}
	for i, p := range b.parsed { // as Store.saveFile resolves them
		if _, err := b.conn.ExecContext(ctx, move+`
			SELECT e.id, e.source_id, o.id, e.target_fqn, e.relation, 0, e.called_as
			  FROM temp.ov_nodes o CROSS JOIN main.edges e ON e.target_fqn = o.fqn
			 WHERE o.file_id = ? AND e.target_id IS NULL AND`+alone+`
			   AND (e.relation NOT IN ('calls', 'instantiates') OR (instr(o.fqn, '.') OR instr(o.fqn, '/') OR instr(o.fqn, '::')) AND
			        (SELECT f.language FROM main.nodes n JOIN main.files f ON f.id = n.file_id WHERE n.id = e.source_id) IN (`+familySQL(p.lang)+`))`,
			-(i + 1)); err != nil {
			return err
		}
	}
	// A staged file that comes before the one the edges into a name point at
	// (pointAtFirst). In the languages other than Go the linker prefers a file of
	// the caller's own, which is not looked at here: the row may be another of the
	// name than an index would take. Readers go by the name.
	if _, err := b.conn.ExecContext(ctx, move+`
		SELECT e.id, e.source_id, o.id, e.target_fqn, e.relation, e.is_external, e.called_as
		  FROM temp.ov_nodes o CROSS JOIN temp.ov_files f ON f.id = o.file_id
		  CROSS JOIN main.nodes n ON n.fqn = o.fqn CROSS JOIN main.files nf ON nf.id = n.file_id CROSS JOIN main.edges e ON e.target_id = n.id
		 WHERE o.kind <> 'package' AND n.kind <> 'package' AND f.path < nf.path AND n.id NOT IN (SELECT id FROM temp.ov_replaced_nodes) AND`+alone+`
		 ORDER BY f.path`); err != nil {
		return err
	}
	names := slices.Sorted(maps.Keys(b.names))
	for _, name := range names {
		if _, err := b.conn.ExecContext(ctx, move+`
			SELECT e.id, e.source_id, NULL, ?1, e.relation, e.is_external, NULL FROM main.edges e WHERE e.called_as = ?1 AND`+alone+`
			UNION ALL
			SELECT e.id, e.source_id, NULL, ?1, e.relation, e.is_external, NULL FROM main.edges e
			 WHERE e.target_fqn = ?1 AND e.target_id IS NULL AND e.relation IN ('calls', 'instantiates') AND`+alone, name); err != nil {
			return err
		}
		// Those moved above for their target.
		if _, err := b.conn.ExecContext(ctx, `UPDATE OR REPLACE temp.ov_edges SET target_id = NULL, target_fqn = called_as, called_as = NULL WHERE called_as = ?`, name); err != nil {
			return err
		}
	}
	if _, err := b.conn.ExecContext(ctx, `INSERT INTO temp.ov_moved_edges SELECT id FROM temp.ov_edges`); err != nil {
		return err
	}
	for _, name := range names {
		if err := b.relink(ctx, l, name); err != nil {
			return err
		}
	}
	return nil
}

// relink links the moved calls to a name (linkCalls).
func (b *overlayBuild) relink(ctx context.Context, l *linker, name string) error {
	rows, err := b.conn.QueryContext(ctx, `
		SELECT e.id, f.id, f.path, f.language, COALESCE(f.package, '')
		  FROM temp.ov_edges e CROSS JOIN main.nodes n ON n.id = e.source_id CROSS JOIN main.files f ON f.id = n.file_id
		 WHERE e.target_fqn = ? AND e.target_id IS NULL AND e.relation IN ('calls', 'instantiates') AND (e.is_external = 0 OR f.language <> 'go')`, name)
	if err != nil {
		return err
	}
	type call struct {
		id, file int64
		site     callSite
	}
	var calls []call
	for rows.Next() {
		var c call
		if err := rows.Scan(&c.id, &c.file, &c.site.path, &c.site.lang, &c.site.pkg); err != nil {
			rows.Close()
			return err
		}
		calls = append(calls, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range calls {
		imports, err := namedRows(b.conn.QueryContext(ctx, `SELECT target_fqn FROM main.file_imports WHERE file_id = ?`, c.file))
		if err != nil {
			return err
		}
		for _, i := range imports {
			c.site.imports = append(c.site.imports, i.name)
		}
		target, err := l.resolve(ctx, name, c.site)
		if err != nil {
			return err
		}
		if target == nil {
			continue
		}
		// Not where the caller names the symbol in full too (linkCalls).
		if _, err := b.conn.ExecContext(ctx, `
			UPDATE temp.ov_edges SET target_id = ?1, target_fqn = ?2, called_as = ?3, is_external = 0 WHERE id = ?4 AND NOT EXISTS (
				SELECT 1 FROM edges e WHERE e.source_id = ov_edges.source_id AND e.target_fqn = ?2 AND e.relation = ov_edges.relation)`,
			target.id, target.fqn, name, c.id); err != nil {
			return err
		}
	}
	return nil
}

// addEdges adds what the staged files' symbols call and use.
func (b *overlayBuild) addEdges(ctx context.Context, l *linker) error {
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
	for i, p := range b.parsed {
		site := callSite{lang: p.lang, path: p.rel, pkg: p.pkgName}
		for _, e := range p.edges {
			if e.Relation == "imports" {
				site.imports = append(site.imports, e.TargetFQN)
			}
		}
		type key struct{ source, target, relation string }
		written := map[key]bool{}
		for _, e := range p.edges {
			written[key{e.SourceFQN, e.TargetFQN, e.Relation}] = true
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
				if target != nil && !written[key{e.SourceFQN, target.fqn, e.Relation}] { // as linkCalls has it
					calledAs = sql.NullString{String: targetFQN, Valid: true}
					targetID, targetFQN = &target.id, target.fqn
				}
			}
			ext := 0
			if targetID == nil && isExternal(e, p.lang, p.module) {
				ext = 1
			}
			if _, err := add.ExecContext(ctx, sourceID, targetID, targetFQN, e.Relation, ext, calledAs); err != nil {
				return err
			}
		}
	}
	return nil
}
