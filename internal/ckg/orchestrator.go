package ckg

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

// Orchestrator ties together the Store, Scanner, and Parser to keep the
// Code Knowledge Graph up-to-date with the filesystem.
type Orchestrator struct {
	store     *Store
	scanner   *Scanner
	root      string
	crateName string // Rust crate name (from Cargo.toml)
	// afterScan, when set, runs between the scan and the writes of a pass:
	// how a test makes the writes fail after the scan succeeded.
	afterScan func()
	// afterParse, when set, is told of every file Impact parses to look for names
	// in it: how a test counts them.
	afterParse func(file string)
}

// NewOrchestrator creates a new Orchestrator.
func NewOrchestrator(store *Store, root string) *Orchestrator {
	return NewOrchestratorWithIgnores(store, root, nil)
}

// NewOrchestratorWithIgnores creates an Orchestrator whose scanner also
// applies project-configured exclude_dirs.
func NewOrchestratorWithIgnores(store *Store, root string, ignores []string) *Orchestrator {
	cn, _ := ParseCrateName(root)
	return &Orchestrator{
		store:     store,
		scanner:   NewScannerWithIgnores(store, root, ignores),
		root:      root,
		crateName: cn,
	}
}

// parseSource parses a file's content under the name the graph has for it:
// a Go file's symbols go by its module's path and its place in that module, a
// Rust file's by the crate's name, any other's by its path in the workspace.
// staged is as goModules.of takes it.
func (o *Orchestrator) parseSource(ctx context.Context, rel string, src []byte, staged map[string]string) (parsedFile, error) {
	ext := strings.ToLower(filepath.Ext(rel))
	module, root := "", o.root
	switch ext {
	case ".go":
		var dir string
		module, dir = o.scanner.modules.of(parentDir(rel), staged)
		root = filepath.Join(o.root, filepath.FromSlash(dir))
	case ".rs":
		module = o.crateName
	}
	f, err := parseSource(ctx, module, root, filepath.Join(o.root, filepath.FromSlash(rel)), src)
	f.rel, f.lang, f.module = rel, LanguageFromExt(ext), module
	return f, err
}

// UpdateGraph runs an incremental scan and parses any changed files,
// updating the database transactionally.
//
// Refreshes are serialized with each other (refreshMu). The walk and the
// parsing run without the graph's write lock; readers are held out only
// while the changed files are written and relinked, and not at all on an
// unchanged tree (DATA-3: every explore and every child agent used to wait
// for a full scan under the lock).
func (o *Orchestrator) UpdateGraph(ctx context.Context) error {
	if o == nil || o.store == nil {
		return nil
	}
	err := func() error {
		o.store.refreshMu.Lock()
		defer o.store.refreshMu.Unlock()
		return o.updateGraph(ctx, false)
	}()
	o.afterPass(err)
	return err
}

// RefreshFile takes one file of the tree into the graph as it is now, without
// looking at the others: for an answer that found the file changed since the
// pass that read it. A file the pass cannot read or parse stays as it was.
func (o *Orchestrator) RefreshFile(ctx context.Context, rel string) error {
	if o == nil || o.store == nil {
		return nil
	}
	err := func() error {
		o.store.refreshMu.Lock()
		defer o.store.refreshMu.Unlock()
		return o.updateGraph(ctx, false, rel)
	}()
	o.afterPass(err)
	return err
}

// afterPass runs the store's refresh hooks once a pass that changed the
// graph has released its locks.
func (o *Orchestrator) afterPass(err error) {
	if err != nil {
		o.store.noteDamage(err)
		return
	}
	if st := o.store.LastRefresh(); st.Parsed > 0 || st.Deleted > 0 || st.Owed {
		o.store.fireRefresh(st)
	}
}

// UpdateGraphAsync reserves the store's locks before returning, then runs
// the scan in a goroutine. Reserving synchronously closes the race where a
// status request could read stale/partial counters before warmup starts.
func (o *Orchestrator) UpdateGraphAsync(ctx context.Context) <-chan error {
	done := make(chan error, 1)
	if o == nil || o.store == nil {
		done <- nil
		close(done)
		return done
	}
	o.store.refreshMu.Lock()
	o.store.indexMu.Lock()
	go func() {
		defer close(done)
		err := func() error {
			defer o.store.refreshMu.Unlock()
			defer o.store.indexMu.Unlock()
			return o.updateGraph(ctx, true)
		}()
		o.afterPass(err)
		done <- err
	}()
	return done
}

// RefreshInBackground starts UpdateGraph in a goroutine unless a background
// pass is already running, and returns at once: the caller reads the graph
// as it is now. Step-1 context is fetched this way — once per agent run,
// children included — so a run no longer pays a scan before its first step.
func (o *Orchestrator) RefreshInBackground(ctx context.Context) {
	if o == nil || o.store == nil {
		return
	}
	if !o.store.refreshing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer o.store.refreshing.Store(false)
		_ = o.UpdateGraph(ctx)
	}()
}

// parsedFile is one changed file, parsed before the write lock is taken.
type parsedFile struct {
	rel     string
	stamp   FileStamp
	lang    string
	module  string
	pkgName string
	nodes   []Node
	edges   []Edge
	imports []Import
}

// packageFQN is the node that stands for the file, or for the package it is
// part of.
func (f *parsedFile) packageFQN() sql.NullString {
	for _, n := range f.nodes {
		if n.Kind == "package" {
			return sql.NullString{String: n.FQN, Valid: true}
		}
	}
	return sql.NullString{}
}

// ofPackage reports an import that is its package's edge, not the file's
// alone: the graph works it out from what all the package's files import.
func (f *parsedFile) ofPackage(e Edge) bool {
	pkg := f.packageFQN()
	return e.Relation == "imports" && pkg.Valid && e.SourceFQN == pkg.String
}

// updateGraph is one pass, over what changed or, with only, over those paths
// and no others. Called with refreshMu held; with locked, the
// caller holds indexMu for the whole pass (the warmup does, so index.status
// never reads a half-built graph), otherwise it is taken for the writes only.
func (o *Orchestrator) updateGraph(ctx context.Context, locked bool, only ...string) error {
	start := time.Now()
	var st RefreshStats

	if !locked {
		o.store.indexMu.RLock()
	}
	var changes *ScanResult
	var err error
	if len(only) > 0 {
		changes, err = o.scanner.ScanFiles(ctx, only)
	} else {
		changes, err = o.scanner.ScanChanges(ctx)
	}
	if !locked {
		o.store.indexMu.RUnlock()
	}
	if err != nil {
		return err
	}
	// A page's links to a stylesheet's rules are worked out when the page is
	// parsed (web.go): a stylesheet that changed alone would leave them
	// pointing at rules that are gone, so its pages are parsed again.
	if !locked {
		o.store.indexMu.RLock()
	}
	changes.ToParse = append(changes.ToParse, o.pagesLinking(ctx, changes)...)
	changes.ToParse = append(changes.ToParse, o.filesOfAnotherModule(ctx, changes)...)
	if !locked {
		o.store.indexMu.RUnlock()
	}
	if o.afterScan != nil {
		o.afterScan()
	}
	st.Seen = len(changes.Stamps)
	st.Hashed = changes.Hashed
	st.Walked = changes.Walked

	var parsed []parsedFile
	for _, relPath := range changes.ToParse {
		absPath := filepath.Join(o.root, filepath.FromSlash(relPath))
		src, stamp, err := o.scanner.readStamped(absPath)
		if err != nil {
			// The scan could read it; the graph keeps what it had until the
			// next pass can.
			changes.unread(relPath, err)
			continue
		}
		f, err := o.parseSource(ctx, relPath, src, nil)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			changes.unread(relPath, err)
			continue
		}
		f.stamp = stamp
		parsed = append(parsed, f)
	}

	owed := false
	unchanged := len(parsed) == 0 && len(changes.ToDelete) == 0 && len(changes.Restamp) == 0
	if unchanged {
		// A pass cut short after its files were saved left their calls to
		// this one, and nothing on the disk tells of them.
		if !locked {
			o.store.indexMu.RLock()
		}
		owed, err = o.store.owesLinks(ctx)
		if !locked {
			o.store.indexMu.RUnlock()
		}
		if err != nil {
			return err
		}
		unchanged = !owed
	}
	if unchanged {
		st.Elapsed = time.Since(start)
		o.store.setLastRefresh(st)
		changes.ack()
		return nil
	}

	lockedAt := time.Now()
	if !locked {
		o.store.indexMu.Lock()
		defer o.store.indexMu.Unlock()
	}
	if o.store.db == nil {
		return errStoreClosed
	}
	defer func() {
		st.Locked = time.Since(lockedAt)
		st.Elapsed = time.Since(start)
		o.store.setLastRefresh(st)
	}()

	for _, relPath := range changes.ToDelete {
		if err := o.store.deleteFile(ctx, relPath); err != nil {
			return err
		}
		st.Deleted++
	}

	for _, f := range parsed {
		if err := o.store.saveFile(ctx, f); err != nil {
			return err
		}
		st.Parsed++
	}
	if err := o.store.restampFiles(ctx, changes.Restamp); err != nil {
		return err
	}

	st.Owed = owed

	// Once everything is saved, so that a call to a name finds every symbol
	// that has it.
	st.Candidates, st.Relinked, err = o.store.linkCalls(ctx)
	if err != nil {
		return err
	}
	// The feed hears of the pass only now that the graph holds it: a pass
	// that failed above leaves its changes for the next one.
	changes.ack()
	if st.Deleted > 0 || st.Parsed > 0 {
		o.store.shrinkIfSparse(ctx)
	}
	return nil
}

// filesOfAnotherModule returns the indexed Go files that belong to another
// module than the one they were parsed for, and that the pass would not parse
// anyway: a go.mod came, went or was renamed, and every symbol of theirs is
// under a name that is no longer its own.
func (o *Orchestrator) filesOfAnotherModule(ctx context.Context, changes *ScanResult) []string {
	if !changes.Modules || o.store.db == nil {
		return nil
	}
	rows, err := o.store.db.QueryContext(ctx, `SELECT path, COALESCE(module_path, '') FROM files WHERE language = 'go'`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	busy := map[string]bool{}
	for _, list := range [][]string{changes.ToParse, changes.ToDelete} {
		for _, p := range list {
			busy[p] = true
		}
	}
	var out []string
	for rows.Next() {
		var path, had string
		if rows.Scan(&path, &had) != nil || busy[path] {
			continue
		}
		if module, _ := o.scanner.modules.of(parentDir(path), nil); module != had {
			out = append(out, path)
		}
	}
	return out
}

// pagesLinking returns the indexed pages that link a stylesheet this pass
// parses or deletes, and that the pass would not parse anyway.
func (o *Orchestrator) pagesLinking(ctx context.Context, changes *ScanResult) []string {
	if o.store.db == nil {
		return nil
	}
	busy := map[string]bool{}
	var sheets []string
	for _, p := range changes.ToParse {
		busy[p] = true
		if strings.EqualFold(filepath.Ext(p), ".css") {
			sheets = append(sheets, p)
		}
	}
	for _, p := range changes.ToDelete {
		busy[p] = true
		if strings.EqualFold(filepath.Ext(p), ".css") {
			sheets = append(sheets, p)
		}
	}
	var out []string
	for _, sheet := range sheets {
		pages, err := pagesWith(ctx, o.store.db, sheet)
		if err != nil {
			continue
		}
		for _, page := range pages {
			if !busy[page] {
				busy[page] = true
				out = append(out, page)
			}
		}
	}
	return out
}

// pagesWith returns the indexed files that link a stylesheet. The graph's own
// tables are asked, also on an overlay's connection.
func pagesWith(ctx context.Context, q queryer, sheet string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT DISTINCT f.path FROM main.edges e
		JOIN main.nodes n ON n.id = e.source_id
		JOIN main.files f ON f.id = n.file_id
		WHERE e.relation = 'imports' AND e.target_fqn = ? ORDER BY f.path`, sheet)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var page string
		if err := rows.Scan(&page); err != nil {
			return nil, err
		}
		out = append(out, page)
	}
	return out, rows.Err()
}
