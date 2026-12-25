package ckg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
	// path is the database's file when OpenOrRebuild opened it.
	path string
	// indexMu holds readers (traversals, stats, step-1 context) out while a
	// refresh writes the graph. Do not lock it inside SaveFileNodes /
	// GetAllFiles — the orchestrator holds it around them.
	indexMu sync.RWMutex
	// refreshMu serializes refreshes with each other. A refresh scans and
	// parses under it alone, and takes indexMu only to write, so readers
	// wait for the writes and not for the walk (DATA-3).
	refreshMu sync.Mutex
	// refreshing is set while RefreshInBackground has a pass in flight, so
	// concurrent callers do not queue up passes behind it.
	refreshing atomic.Bool
	// feed, when set, names the paths that changed since the last pass so
	// the scanner looks at those alone (a Watcher); nil means every pass
	// walks the tree.
	feedMu sync.Mutex
	feed   ChangeFeed

	statsMu     sync.Mutex
	lastRefresh RefreshStats
	// refreshHooks run after a pass that changed the graph, outside its
	// locks: the embeddings pass re-indexes what changed (DATA-5).
	hooksMu      sync.Mutex
	refreshHooks []func(RefreshStats)

	// The semantic index: the model's vectors in memory, normalized, rebuilt
	// when embedGen moves (a vector saved or cleared, a file's nodes
	// rewritten). embedLoads counts the rebuilds, for tests.
	embedGen   atomic.Uint64
	embedMu    sync.Mutex
	embedIdx   *embedIndex
	embedLoads atomic.Int64

	// What FileSizes read last, by path. A published map is never changed.
	sizeMu sync.Mutex
	sizes  map[string]sizedFile
}

// SetChangeFeed gives the scanner a source of changed paths (a Watcher);
// nil takes it away, and every pass walks again.
func (s *Store) SetChangeFeed(f ChangeFeed) {
	if s == nil {
		return
	}
	s.feedMu.Lock()
	s.feed = f
	s.feedMu.Unlock()
}

// ChangeFeed is the change feed the scanner consults, or nil.
func (s *Store) ChangeFeed() ChangeFeed {
	if s == nil {
		return nil
	}
	s.feedMu.Lock()
	defer s.feedMu.Unlock()
	return s.feed
}

// Watching says a change feed follows the tree for the store: a refresh on
// an unchanged tree then costs no walk.
func (s *Store) Watching() bool { return s.ChangeFeed() != nil }

// OnRefresh registers fn to run after every pass that changed the graph
// (parsed or deleted a file, or finished a pass that did), once the pass has released its locks.
func (s *Store) OnRefresh(fn func(RefreshStats)) {
	if s == nil || fn == nil {
		return
	}
	s.hooksMu.Lock()
	s.refreshHooks = append(s.refreshHooks, fn)
	s.hooksMu.Unlock()
}

func (s *Store) fireRefresh(st RefreshStats) {
	s.hooksMu.Lock()
	hooks := make([]func(RefreshStats), len(s.refreshHooks))
	copy(hooks, s.refreshHooks)
	s.hooksMu.Unlock()
	for _, fn := range hooks {
		fn(st)
	}
}

// RefreshStats describes the last UpdateGraph pass.
type RefreshStats struct {
	// Seen is how many indexable files the walk found.
	Seen int
	// Hashed is how many of them had to be read and hashed: their stamp
	// (mtime, size) was unknown or had changed.
	Hashed int
	// Parsed and Deleted are the files whose graph rows changed.
	Parsed  int
	Deleted int
	// Candidates is how many calls known by a bare name the pass looked at,
	// Relinked how many it linked to a symbol. Both are 0 on an empty pass.
	Candidates int
	Relinked   int
	// Owed says the pass finished what one cut short had saved: no file changed
	// since, and nobody was told of those that had.
	Owed bool
	// Elapsed is the whole pass; Locked is how long readers were held out.
	Elapsed time.Duration
	Locked  time.Duration
	// Walked says the pass walked the tree. It is false when the store's
	// change feed named the changes (Watcher) and nothing else was looked at.
	Walked bool
}

// LastRefresh is what the last UpdateGraph pass did.
func (s *Store) LastRefresh() RefreshStats {
	if s == nil {
		return RefreshStats{}
	}
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	return s.lastRefresh
}

func (s *Store) setLastRefresh(st RefreshStats) {
	s.statsMu.Lock()
	s.lastRefresh = st
	s.statsMu.Unlock()
}

// FileStamp is what the scanner keeps about an indexed file: the content
// hash the graph was built from, and the mtime and size it had, which say
// whether the file has to be read again (DATA-3: every pass hashed every
// file).
type FileStamp struct {
	Hash    string
	MTimeNS int64
	Size    int64
}

type Node struct {
	ID         int64
	FileID     int64
	FQN        string // "github.com/x/y/internal/agent.Agent.Run"
	ShortName  string // "Run" or "Agent.Run" for methods
	Kind       string // "func" | "method" | "struct" | "interface" | "type" | "package" | "external"
	LineStart  int
	LineEnd    int
	Complexity int
	Package    string // package/module short or import path; indexed for FQN linking
	RelPath    string // file path; filled by traversal queries, not a DB column
	// Others are the other files that declare the name, by path; filled by the
	// traversals.
	Others []NodePlace

	start, end uint32 // where the parser found it, in bytes of the file
}

// NodePlace is where a file declares a symbol.
type NodePlace struct {
	RelPath            string
	LineStart, LineEnd int
}

// Edge represents a directed relation in the graph.
// SourceFQN must reference a node within the same file as it's saved (resolved
// inside SaveFileNodes). TargetFQN may reference any node (internal or external),
// in full or, for a call, by its bare name (linkCalls).
type Edge struct {
	SourceFQN string
	TargetFQN string
	Relation  string // "calls" | "imports" | "instantiates"
	// IsExternal is the parser's guess that the target is the standard
	// library's or another module's. A target the graph turns out to have is
	// not external: a workspace's modules may be named without a dot.
	IsExternal bool
}

// NewStore initializes the SQLite database with the given path.
func NewStore(dbPath string) (*Store, error) {
	// In a URI, what follows a "#" is not part of the path: the graph of a
	// project under "C#" went to a file called C beside it.
	if strings.HasPrefix(dbPath, "file:") {
		dbPath = strings.ReplaceAll(dbPath, "#", "%23")
	}
	// Enable foreign keys via connection string for modernc.org/sqlite
	sep := "?"
	if strings.Contains(dbPath, "?") {
		sep = "&"
	}
	// WAL lets the TUI, the extension and ckg-ui read while a refresh
	// writes, instead of queueing on the rollback journal's lock; NORMAL
	// syncs the WAL at checkpoints rather than at every file's commit — the
	// graph is a cache rebuilt from the tree, a lost last transaction costs a
	// rescan. A memory database ignores both. (DATA-7) The cache holds a large
	// project's graph: linking its calls looks all over it, and SQLite's
	// default of 2 MB went back to the disk for most of the pages.
	db, err := sql.Open("sqlite", dbPath+sep+"_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=cache_size(-32768)")
	if err != nil {
		return nil, err
	}
	// Closed on failure: an open handle would keep OpenOrRebuild from moving
	// the file away.
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	// One connection: SQLite writers and the in-process RWMutex stay aligned.
	// Concurrent TraverseBFS calls queue here instead of hitting SQLITE_BUSY.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// schemaVersion is the user_version of the databases this binary makes; bump
// it for each new schema.
const schemaVersion = 6

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("migrate: read user_version: %w", err)
	}

	if version > schemaVersion {
		return fmt.Errorf("ckg store: %w: schema version %d, supported %d; upgrade the binary", errNewerSchema, version, schemaVersion)
	}

	// memory_embeddings is created outside the versioned block, and never
	// dropped by it, because it is not part of the code graph. The graph is a
	// local cache whose rebuild costs only CPU; memory vectors cost real calls
	// to the embedding endpoint, and their key is the chunk's content hash, so
	// nothing about a graph rebuild invalidates them. See memory_embed_store.go.
	if err := s.ensureMemoryEmbeddings(); err != nil {
		return err
	}

	// The embedding cache is keyed by content, not by node id, so it is
	// created beside the versioned schema and never dropped by it: a graph
	// rebuild renumbers every node, and the vectors cost real calls.
	if err := s.ensureEmbeddingCache(); err != nil {
		return err
	}

	if version >= schemaVersion {
		s.dropRepeatedIndexes()
		if err := s.ensureColumns(); err != nil {
			return err
		}
		if err := s.ensureLinkTables(); err != nil {
			return err
		}
		if err := s.ensureEmbeddingHashColumn(); err != nil {
			return err
		}
		return s.ensureParserVersion()
	}

	// Local cache: the graph of any older user_version is drop+recreate.
	// Incremental scan rebuilds it on the next UpdateGraph; do not try in-place
	// ALTER. The traces are no cache: what was recorded cannot be made again.
	// Those of schema 5 stay, each span with the name of its symbol, to be tied
	// to it when its file is in the graph again (saveFile).
	const dropTraces = `
        DROP TABLE IF EXISTS spans;
        DROP TABLE IF EXISTS traces;
`
	const keepTraces = `
        ALTER TABLE spans ADD COLUMN node_fqn TEXT;
        UPDATE spans SET node_fqn = (SELECT fqn FROM nodes WHERE id = spans.ckg_node_id), ckg_node_id = NULL;
`
	drop := `
        DROP TABLE IF EXISTS node_embeddings;
        DROP TABLE IF EXISTS edges;
        DROP TABLE IF EXISTS nodes;
        DROP TABLE IF EXISTS file_imports;
        DROP TABLE IF EXISTS imports;
        DROP TABLE IF EXISTS files;
    `
	ddl := `
    CREATE TABLE files (
        id          INTEGER PRIMARY KEY,
        path        TEXT UNIQUE NOT NULL,
        hash        TEXT NOT NULL,
        language    TEXT NOT NULL,
        module_path TEXT,
        package     TEXT,
        updated_at  DATETIME NOT NULL,
        mtime_ns    INTEGER NOT NULL DEFAULT 0,
        size        INTEGER NOT NULL DEFAULT -1,
        package_fqn TEXT,
        linked      INTEGER NOT NULL DEFAULT 0
    );

    CREATE TABLE nodes (
        id          INTEGER PRIMARY KEY,
        file_id     INTEGER NOT NULL,
        fqn         TEXT NOT NULL,
        short_name  TEXT NOT NULL,
        kind        TEXT NOT NULL,
        line_start  INTEGER NOT NULL,
        line_end    INTEGER NOT NULL,
        complexity  INTEGER NOT NULL DEFAULT 0,
        package     TEXT NOT NULL DEFAULT '',
        FOREIGN KEY(file_id) REFERENCES files(id) ON DELETE CASCADE
    );
    -- A name can be declared in several files, of which a build takes one. A
    -- package has one row, whatever files it is in.
    CREATE UNIQUE INDEX idx_nodes_fqn_file    ON nodes(fqn, file_id);
    CREATE UNIQUE INDEX idx_nodes_package_fqn ON nodes(fqn) WHERE kind = 'package';
    CREATE INDEX idx_nodes_short_name ON nodes(short_name);
    CREATE INDEX idx_nodes_file_id    ON nodes(file_id);
    CREATE INDEX idx_nodes_package    ON nodes(package, short_name);

    CREATE TABLE edges (
        id          INTEGER PRIMARY KEY,
        source_id   INTEGER NOT NULL,
        target_id   INTEGER,
        target_fqn  TEXT NOT NULL,
        relation    TEXT NOT NULL,
        is_external INTEGER NOT NULL DEFAULT 0,
        called_as   TEXT,
        FOREIGN KEY(source_id) REFERENCES nodes(id) ON DELETE CASCADE,
        FOREIGN KEY(target_id) REFERENCES nodes(id) ON DELETE SET NULL
    );
    CREATE INDEX idx_edges_target_id  ON edges(target_id);
    -- source_id stands in for source_fqn: edges always originate at a node row.
    CREATE INDEX idx_edges_source_rel ON edges(source_id, relation);
    CREATE INDEX idx_edges_target_rel ON edges(target_fqn, relation);
    CREATE UNIQUE INDEX idx_edges_unique ON edges(source_id, target_fqn, relation);

    CREATE TABLE node_embeddings (
        node_id      INTEGER PRIMARY KEY,
        model        TEXT NOT NULL,
        dim          INTEGER NOT NULL,
        vector       BLOB NOT NULL,
        content_hash TEXT NOT NULL DEFAULT '',
        FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
    );
    CREATE INDEX idx_node_embeddings_model ON node_embeddings(model);
    `
	if err := s.upgrade(func(version int) string {
		if version == 5 {
			return keepTraces + drop + ddl
		}
		return dropTraces + drop + tracesDDL + ddl
	}); err != nil {
		return fmt.Errorf("migrate v%d: %w", schemaVersion, err)
	}
	if err := s.ensureLinkTables(); err != nil {
		return err
	}
	return s.ensureParserVersion()
}

// upgrade runs the statements for the version the database has, and gives it
// this one's number, all or nothing. The version is read under the write lock:
// two programs can start on an older graph at once, and the second has nothing
// left to do.
func (s *Store) upgrade(statements func(version int) string) error {
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()
	var version int
	if err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= schemaVersion {
		return nil
	}
	if _, err := conn.ExecContext(ctx, statements(version)+fmt.Sprintf("; PRAGMA user_version = %d", schemaVersion)); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	done = true
	return nil
}

const tracesDDL = `
    CREATE TABLE traces (
        id          TEXT PRIMARY KEY,
        service     TEXT,
        started_at  DATETIME,
        duration_ms INTEGER
    );

    -- node_fqn is what ckg_node_id is found by again when the file of the span
    -- (code_file) gets new rows: see saveFile.
    CREATE TABLE spans (
        id             INTEGER PRIMARY KEY AUTOINCREMENT,
        span_id        TEXT NOT NULL,
        trace_id       TEXT NOT NULL,
        parent_span_id TEXT,
        name           TEXT NOT NULL,
        service        TEXT,
        code_file      TEXT,
        code_lineno    INTEGER,
        code_func      TEXT,
        ckg_node_id    INTEGER,
        node_fqn       TEXT,
        resolve_status TEXT,
        started_at     DATETIME,
        duration_ms    INTEGER,
        status         TEXT,
        error_msg      TEXT,
        attributes     TEXT,
        FOREIGN KEY(trace_id)    REFERENCES traces(id),
        FOREIGN KEY(ckg_node_id) REFERENCES nodes(id) ON DELETE SET NULL,
        UNIQUE(trace_id, span_id)
    );
    CREATE INDEX idx_spans_ckg_node_id ON spans(ckg_node_id);
    CREATE INDEX idx_spans_code_file   ON spans(code_file);
`

// ParserVersion is the version of what the parsers find in a file. Bump it
// when a parser starts to see something new in files it already read (pages
// and stylesheets, React classNames): the schema is the same, but a graph made
// by the older parser lacks what the new one would add, and an unchanged file
// is otherwise never parsed again.
const ParserVersion = 5

// ensureParserVersion clears every file's stamp once when the graph was made
// by another parser version, so the next pass hashes and parses each file
// again; the tables and everything not derived from parsing stay.
func (s *Store) ensureParserVersion() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS ckg_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("ckg store: create ckg_meta: %w", err)
	}
	var stored string
	err := s.db.QueryRow(`SELECT value FROM ckg_meta WHERE key = 'parser_version'`).Scan(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("ckg store: read parser_version: %w", err)
	}
	want := strconv.Itoa(ParserVersion)
	if stored == want {
		return nil
	}
	if _, err := s.db.Exec(`UPDATE files SET hash = '', mtime_ns = 0`); err != nil {
		return fmt.Errorf("ckg store: reset file stamps: %w", err)
	}
	if _, err := s.db.Exec(`INSERT INTO ckg_meta(key, value) VALUES('parser_version', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, want); err != nil {
		return fmt.Errorf("ckg store: write parser_version: %w", err)
	}
	return nil
}

// ensureColumns adds the columns that tables from before them lack. Additive,
// so a database of this schema keeps its graph; rows from before carry a zero
// stamp and
// are hashed once more, then restamped, and have no package node on record
// until they are parsed again (ParserVersion sees to that).
func (s *Store) ensureColumns() error {
	for _, c := range []struct{ table, name, ddl string }{
		{"files", "mtime_ns", "INTEGER NOT NULL DEFAULT 0"},
		{"files", "size", "INTEGER NOT NULL DEFAULT -1"},
		// The node of the package the file is part of.
		{"files", "package_fqn", "TEXT"},
		// Whether linkCalls has been through the file's calls.
		{"files", "linked", "INTEGER NOT NULL DEFAULT 0"},
		// The bare name the parser had for a call that linkCalls linked.
		{"edges", "called_as", "TEXT"},
	} {
		has, err := s.columnExists(c.table, c.name)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := s.db.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.name + " " + c.ddl); err != nil {
			return fmt.Errorf("ckg store: add %s.%s: %w", c.table, c.name, err)
		}
	}
	return nil
}

// repeatedIndexes are the ones earlier builds made at this schema version whose
// columns another index of the same table begins with: every query they served
// is served by that one, and they took a fifth of the file.
var repeatedIndexes = []string{
	"idx_files_path", "idx_nodes_fqn", "idx_edges_source_id",
	"idx_edges_target_fqn", "idx_spans_trace_id", "idx_memory_embeddings_model",
}

// dropRepeatedIndexes removes them from an older database. The graph is right
// with them too, so a database another process is writing to keeps them until
// it is opened again.
func (s *Store) dropRepeatedIndexes() {
	for _, name := range repeatedIndexes {
		if _, err := s.db.Exec("DROP INDEX IF EXISTS " + name); err != nil {
			return
		}
	}
}

// ensureLinkTables creates what the relations between files are worked out
// from. file_imports is what each file imports: the graph has one node per
// package, whatever its files, and its import edges are the union of these
// rows (syncPackageImports). imports is the same as written, line by line
// (ImportLinks).
func (s *Store) ensureLinkTables() error {
	if _, err := s.db.Exec(`
        CREATE TABLE IF NOT EXISTS file_imports (
            file_id     INTEGER NOT NULL,
            target_fqn  TEXT NOT NULL,
            is_external INTEGER NOT NULL DEFAULT 0,
            PRIMARY KEY (file_id, target_fqn),
            FOREIGN KEY(file_id) REFERENCES files(id) ON DELETE CASCADE
        ) WITHOUT ROWID;
        CREATE TABLE IF NOT EXISTS imports (
            file_id   INTEGER NOT NULL,
            line      INTEGER NOT NULL,
            raw       TEXT NOT NULL,
            name      TEXT NOT NULL DEFAULT '',
            type_only INTEGER NOT NULL DEFAULT 0,
            lazy      INTEGER NOT NULL DEFAULT 0,
            FOREIGN KEY(file_id) REFERENCES files(id) ON DELETE CASCADE
        );
        CREATE INDEX IF NOT EXISTS idx_imports_file_id ON imports(file_id);
        CREATE INDEX IF NOT EXISTS idx_files_package_fqn ON files(package_fqn);
        CREATE INDEX IF NOT EXISTS idx_edges_called_as ON edges(called_as) WHERE called_as IS NOT NULL`); err != nil {
		return fmt.Errorf("ckg store: file_imports: %w", err)
	}
	return nil
}

func (s *Store) columnExists(table, column string) (bool, error) {
	rows, err := s.db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, fmt.Errorf("ckg store: table_info %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// ensureEmbeddingCache creates the content-hash vector cache if absent.
func (s *Store) ensureEmbeddingCache() error {
	_, err := s.db.Exec(`
        CREATE TABLE IF NOT EXISTS embedding_cache (
            model        TEXT NOT NULL,
            content_hash TEXT NOT NULL,
            dim          INTEGER NOT NULL,
            vector       BLOB NOT NULL,
            PRIMARY KEY (model, content_hash)
        )`)
	if err != nil {
		return fmt.Errorf("ckg store: embedding_cache: %w", err)
	}
	return nil
}

// ensureEmbeddingHashColumn adds content_hash to a node_embeddings table from
// before it existed; those rows keep their vectors and carry no hash.
func (s *Store) ensureEmbeddingHashColumn() error {
	has, err := s.columnExists("node_embeddings", "content_hash")
	if err != nil || has {
		return err
	}
	if _, err := s.db.Exec("ALTER TABLE node_embeddings ADD COLUMN content_hash TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("ckg store: add node_embeddings.content_hash: %w", err)
	}
	return nil
}

// ensureMemoryEmbeddings creates the memory vector table if it is absent.
// Idempotent and additive: it runs on every open, whatever the graph's schema
// version, so an old database gains the table without losing its vectors and a
// current one is untouched.
func (s *Store) ensureMemoryEmbeddings() error {
	// A table from a build before scopes existed cannot be pruned correctly,
	// and it is a pure cache, so it is dropped rather than migrated in place:
	// rebuilding costs one pass of embedding calls, keeping it costs silently
	// wrong eviction between sessions.
	var hasScope bool
	rows, err := s.db.Query(`PRAGMA table_info(memory_embeddings)`)
	if err == nil {
		existed := false
		for rows.Next() {
			var cid int
			var name, typ string
			var notNull, pk int
			var dflt any
			if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
				break
			}
			existed = true
			if name == "scope" {
				hasScope = true
			}
		}
		rows.Close()
		if existed && !hasScope {
			if _, err := s.db.Exec(`DROP TABLE memory_embeddings`); err != nil {
				return fmt.Errorf("migrate: drop pre-scope memory_embeddings: %w", err)
			}
		}
	}

	const ddl = `
    CREATE TABLE IF NOT EXISTS memory_embeddings (
        chunk_hash TEXT NOT NULL,
        model      TEXT NOT NULL,
        scope      TEXT NOT NULL DEFAULT '',
        dim        INTEGER NOT NULL,
        vector     BLOB NOT NULL,
        PRIMARY KEY (chunk_hash, model)
    );
    CREATE INDEX IF NOT EXISTS idx_memory_embeddings_scope ON memory_embeddings(model, scope);
    `
	if _, err := s.db.Exec(ddl); err != nil {
		return fmt.Errorf("migrate: memory_embeddings: %w", err)
	}
	return nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

// LockIndex / UnlockIndex wrap the graph write lock for callers that mutate
// the store outside Orchestrator.UpdateGraph (eval seeding). Do not call from
// SaveFileNodes — UpdateGraph already holds the lock.
func (s *Store) LockIndex() {
	if s == nil {
		return
	}
	s.indexMu.Lock()
}

func (s *Store) UnlockIndex() {
	if s == nil {
		return
	}
	s.indexMu.Unlock()
}

// DB returns the underlying *sql.DB for advanced queries (e.g. runtime.query tool).
func (s *Store) DB() *sql.DB { return s.db }

// GetFileHash returns the hash of the file if it exists, otherwise an empty string.
func (s *Store) GetFileHash(ctx context.Context, path string) (string, error) {
	var hash string
	err := s.q(ctx).QueryRowContext(ctx, "SELECT hash FROM files WHERE path = ?", path).Scan(&hash)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return hash, nil
}

// GetAllFiles returns a map of path -> hash for all files currently in the database.
func (s *Store) GetAllFiles(ctx context.Context) (map[string]string, error) {
	rows, err := s.q(ctx).QueryContext(ctx, "SELECT path, hash FROM files")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	m := make(map[string]string)
	for rows.Next() {
		var path, hash string
		if err := rows.Scan(&path, &hash); err != nil {
			return nil, err
		}
		m[path] = hash
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return m, nil
}

// FileStamps returns every indexed file's stamp, keyed by path. It takes
// the read lock: the scanner runs outside the write lock now, and Close
// must not pull the database from under it.
func (s *Store) FileStamps(ctx context.Context) (map[string]FileStamp, error) {
	defer s.readLock(ctx)()
	return s.fileStampsUnlocked(ctx)
}

func (s *Store) fileStampsUnlocked(ctx context.Context) (map[string]FileStamp, error) {
	if s.db == nil {
		return nil, errStoreClosed
	}
	rows, err := s.q(ctx).QueryContext(ctx, "SELECT path, hash, mtime_ns, size FROM files")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string]FileStamp)
	for rows.Next() {
		var path string
		var st FileStamp
		if err := rows.Scan(&path, &st.Hash, &st.MTimeNS, &st.Size); err != nil {
			return nil, err
		}
		m[path] = st
	}
	return m, rows.Err()
}

// errStoreClosed is what a refresh gets when Close won the race.
var errStoreClosed = fmt.Errorf("ckg store is closed")

// restampFiles records the stamps of files whose content the pass found
// unchanged but whose mtime or size moved (a touch, a checkout of the same
// bytes, a row from before stamps existed), so the next pass does not hash
// them again.
func (s *Store) restampFiles(ctx context.Context, stamps map[string]FileStamp) error {
	if len(stamps) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("restamp: begin tx: %w", err)
	}
	defer tx.Rollback()
	upd, err := tx.PrepareContext(ctx, `UPDATE files SET mtime_ns = ?, size = ? WHERE path = ? AND hash = ?`)
	if err != nil {
		return fmt.Errorf("restamp: prepare: %w", err)
	}
	defer upd.Close()
	for path, st := range stamps {
		if _, err := upd.ExecContext(ctx, st.MTimeNS, st.Size, path, st.Hash); err != nil {
			return fmt.Errorf("restamp %s: %w", path, err)
		}
	}
	return tx.Commit()
}

// SaveFileNodes upserts a single file's nodes/edges atomically, with no
// stamp: the next scan hashes the file once and restamps it. The
// orchestrator uses SaveFileNodesStamped.
//
// Edges may target symbols not yet indexed; their target_id will be NULL until
// the matching FQN is indexed (then a follow-up UPDATE in this same call
// resolves any previously-NULL edges whose target_fqn matches a freshly-inserted
// node — see step 6 below).
func (s *Store) SaveFileNodes(ctx context.Context, path, hash, lang, modulePath, pkgName string, nodes []Node, edges []Edge) error {
	if err := s.saveFile(ctx, parsedFile{
		rel: path, stamp: FileStamp{Hash: hash, Size: -1}, lang: lang, module: modulePath, pkgName: pkgName, nodes: nodes, edges: edges,
	}); err != nil {
		return err
	}
	_, _, err := s.linkCalls(ctx)
	return err
}

// saveFile writes a parsed file's rows. The calls the parser has only a name
// for are left to linkCalls, once the pass has saved every file.
func (s *Store) saveFile(ctx context.Context, f parsedFile) error {
	if s.db == nil {
		return errStoreClosed
	}
	path, modulePath, pkgName, nodes, edges := f.rel, f.module, f.pkgName, f.nodes, f.edges
	pkgFQN := f.packageFQN()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save file nodes: begin tx: %w", err)
	}
	defer tx.Rollback()
	before, err := symbolsOfFile(ctx, tx, "", path)
	if err != nil {
		return err
	}
	hadPkg, err := handOverPackage(ctx, tx, path)
	if err != nil {
		return err
	}

	if err := handOverSymbols(ctx, tx, path); err != nil {
		return err
	}

	// 1. Cascading delete of the old file row clears its nodes and every edge
	//    whose source_id pointed at those nodes (ON DELETE CASCADE). Incoming
	//    edges keep the row with target_id NULL until step 6.
	if _, err := tx.ExecContext(ctx, "DELETE FROM files WHERE path = ?", path); err != nil {
		return fmt.Errorf("delete old file: %w", err)
	}

	// 2. Insert new files row.
	res, err := tx.ExecContext(ctx,
		`INSERT INTO files (path, hash, language, module_path, package, updated_at, mtime_ns, size, package_fqn)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		path, f.stamp.Hash, f.lang, modulePath, pkgName, time.Now(), f.stamp.MTimeNS, f.stamp.Size, pkgFQN)
	if err != nil {
		return fmt.Errorf("insert file: %w", err)
	}
	fileID, err := res.LastInsertId()
	if err != nil {
		return err
	}

	// 3. Insert nodes. A package's row goes to the file saved last; a symbol has
	//    one in each file, and one declared twice in a file is its last there.
	fqnToID := make(map[string]int64, len(nodes))
	if len(nodes) > 0 {
		stmt, err := tx.PrepareContext(ctx,
			`INSERT INTO nodes (file_id, fqn, short_name, kind, line_start, line_end, complexity, package)
             VALUES (?, ?, ?, ?, ?, ?, ?, ?)
             ON CONFLICT(fqn) WHERE kind = 'package' DO UPDATE SET
                 file_id    = excluded.file_id,
                 short_name = excluded.short_name,
                 line_start = excluded.line_start,
                 line_end   = excluded.line_end,
                 package    = excluded.package
             ON CONFLICT(fqn, file_id) DO UPDATE SET
                 short_name = excluded.short_name,
                 kind       = excluded.kind,
                 line_start = excluded.line_start,
                 line_end   = excluded.line_end,
                 complexity = excluded.complexity,
                 package    = excluded.package
             RETURNING id`)
		if err != nil {
			return fmt.Errorf("prepare insert node: %w", err)
		}
		defer stmt.Close()

		for i := range nodes {
			pkg := nodes[i].Package
			if pkg == "" {
				pkg = pkgName
			}
			nodes[i].Package = pkg
			var newID int64
			err := stmt.QueryRowContext(ctx,
				fileID, nodes[i].FQN, nodes[i].ShortName, nodes[i].Kind,
				nodes[i].LineStart, nodes[i].LineEnd, nodes[i].Complexity, pkg,
			).Scan(&newID)
			if err != nil {
				return fmt.Errorf("insert node %s: %w", nodes[i].FQN, err)
			}
			nodes[i].ID = newID
			fqnToID[nodes[i].FQN] = newID
		}
	}

	// 4. Insert edges. SourceFQN must match a node we just inserted (in this file).
	//    TargetFQN may resolve to any node (same file, other file, or external/unknown).
	if len(edges) > 0 {
		ins, err := tx.PrepareContext(ctx,
			`INSERT OR IGNORE INTO edges (source_id, target_id, target_fqn, relation, is_external)
             VALUES (?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare insert edge: %w", err)
		}
		defer ins.Close()

		sel, err := tx.PrepareContext(ctx, selExactTarget)
		if err != nil {
			return fmt.Errorf("prepare select target: %w", err)
		}
		defer sel.Close()

		for _, e := range edges {
			sourceID, ok := fqnToID[e.SourceFQN]
			if !ok {
				// Source was not in our nodes — likely a parser bug; skip silently.
				continue
			}
			if f.ofPackage(e) {
				// The package's edge, not this file's alone: step 5.
				external := isExternal(e, f.lang, modulePath)
				if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO file_imports (file_id, target_fqn, is_external) VALUES (?, ?, ?)`,
					fileID, e.TargetFQN, external); err != nil {
					return fmt.Errorf("insert import %s→%s: %w", e.SourceFQN, e.TargetFQN, err)
				}
				continue
			}
			targetID, err := exactTarget(ctx, sel, e, f.lang)
			if err != nil {
				return err
			}
			ext := 0
			if targetID == nil && isExternal(e, f.lang, modulePath) {
				ext = 1
			}
			if _, err := ins.ExecContext(ctx, sourceID, targetID, e.TargetFQN, e.Relation, ext); err != nil {
				return fmt.Errorf("insert edge %s→%s: %w", e.SourceFQN, e.TargetFQN, err)
			}
		}
	}

	if len(f.imports) > 0 {
		ins, err := tx.PrepareContext(ctx, `INSERT INTO imports (file_id, line, raw, name, type_only, lazy) VALUES (?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare insert import: %w", err)
		}
		defer ins.Close()
		for _, i := range f.imports {
			if _, err := ins.ExecContext(ctx, fileID, i.Line, i.Raw, i.Name, i.TypeOnly, i.Lazy); err != nil {
				return fmt.Errorf("insert import %s: %w", i.Raw, err)
			}
		}
	}

	// 5. The import edges of the package the file is in now, and of the one it
	//    left.
	for i, pkg := range []sql.NullString{pkgFQN, hadPkg} {
		if !pkg.Valid || (i == 1 && pkg == pkgFQN) {
			continue
		}
		if err := syncPackageImports(ctx, tx, pkg.String); err != nil {
			return err
		}
	}

	// 6. Lazy-resolve previously-dangling edges: any edges whose target_fqn matches
	//    a node we just inserted should now have target_id pointed at it, as
	//    exactTarget would point it.
	if len(fqnToID) > 0 {
		upd, err := tx.PrepareContext(ctx, `
			UPDATE edges SET target_id = ?1, is_external = 0
			WHERE target_fqn = ?2 AND target_id IS NULL AND (relation NOT IN ('calls', 'instantiates') OR ?3 AND
				(SELECT f.language FROM nodes n JOIN files f ON f.id = n.file_id WHERE n.id = edges.source_id) IN (`+familySQL(f.lang)+`))`)
		if err != nil {
			return fmt.Errorf("prepare lazy resolve: %w", err)
		}
		defer upd.Close()
		for fqn, id := range fqnToID {
			if _, err := upd.ExecContext(ctx, id, fqn, qualified(fqn)); err != nil {
				return fmt.Errorf("lazy resolve %s: %w", fqn, err)
			}
		}
	}

	if err := settleEdges(ctx, tx, fileID, f.lang); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE spans SET ckg_node_id = (SELECT id FROM nodes WHERE fqn = spans.node_fqn AND file_id = ?)
		WHERE code_file = ? AND node_fqn IS NOT NULL`, fileID, path); err != nil {
		return fmt.Errorf("spans of %s: %w", path, err)
	}

	// 7. The calls, here and elsewhere, this save gives another meaning.
	if err := reopenCalls(ctx, tx, before, symbolsOf(f)); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	// The file's old nodes took their vectors with them (ON DELETE CASCADE).
	s.embedGen.Add(1)
	return nil
}

// DeleteFile deletes a file and cascades its deletion to nodes and edges.
func (s *Store) DeleteFile(ctx context.Context, path string) error {
	if err := s.deleteFile(ctx, path); err != nil {
		return err
	}
	_, _, err := s.linkCalls(ctx)
	return err
}

// deleteFile is DeleteFile that leaves the calls to linkCalls, as saveFile does.
func (s *Store) deleteFile(ctx context.Context, path string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("delete %s: begin tx: %w", path, err)
	}
	defer tx.Rollback()
	before, err := symbolsOfFile(ctx, tx, "", path)
	if err != nil {
		return err
	}
	pkg, err := handOverPackage(ctx, tx, path)
	if err != nil {
		return err
	}
	if err := handOverSymbols(ctx, tx, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM files WHERE path = ?", path); err != nil {
		return fmt.Errorf("delete %s: %w", path, err)
	}
	if pkg.Valid {
		if err := syncPackageImports(ctx, tx, pkg.String); err != nil {
			return err
		}
	}
	if err := reopenCalls(ctx, tx, before, nil); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("delete %s: commit: %w", path, err)
	}
	s.embedGen.Add(1)
	return nil
}

// handOverPackage gives the package node a file holds to another file of the
// package, before the file's row goes and takes its nodes with it. The files
// of a package share one node, held by the one saved last: deleted with that
// file, it took along what the others import and every edge into the package.
// It returns the FQN of the package the file was part of.
func handOverPackage(ctx context.Context, tx *sql.Tx, path string) (sql.NullString, error) {
	var pkg sql.NullString
	var fileID int64
	err := tx.QueryRowContext(ctx, `SELECT id, package_fqn FROM files WHERE path = ?`, path).Scan(&fileID, &pkg)
	if errors.Is(err, sql.ErrNoRows) {
		return pkg, nil
	}
	if err != nil {
		return pkg, fmt.Errorf("package of %s: %w", path, err)
	}
	if !pkg.Valid {
		return pkg, nil
	}
	// OR IGNORE: the other file may have a symbol of the package's name.
	if _, err := tx.ExecContext(ctx, `
		UPDATE OR IGNORE nodes SET file_id = (SELECT MIN(id) FROM files WHERE package_fqn = ? AND id <> ?)
		WHERE fqn = ? AND kind = 'package' AND file_id = ? AND EXISTS (SELECT 1 FROM files WHERE package_fqn = ? AND id <> ?)`,
		pkg.String, fileID, pkg.String, fileID, pkg.String, fileID); err != nil {
		return pkg, fmt.Errorf("hand over package %s: %w", pkg.String, err)
	}
	return pkg, nil
}

// The edges into a symbol that several files declare point at the row of the
// first of them by path: one row, so that a call is one edge, and the same one
// however the files came to the graph. Who wants the others asks for the rows
// of the name.

// handOverSymbols points the edges into a file's symbols at those of the same
// name in other files, before the file's row goes and takes its own with it.
func handOverSymbols(ctx context.Context, tx *sql.Tx, path string) error {
	var fileID int64
	var lang string
	err := tx.QueryRowContext(ctx, `SELECT id, language FROM files WHERE path = ?`, path).Scan(&fileID, &lang)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("symbols of %s: %w", path, err)
	}
	return pointAtFirst(ctx, tx, fileID, lang, ` AND o.file_id <> n.file_id`)
}

// settleEdges points the edges into the names a file shares with others at the
// first of them.
func settleEdges(ctx context.Context, tx *sql.Tx, fileID int64, lang string) error {
	return pointAtFirst(ctx, tx, fileID, lang, "")
}

// pointAtFirst points the edges into the names that a file shares with others,
// of languages that call each other, at the first of their rows by path, among
// those (o) that the condition lets through.
func pointAtFirst(ctx context.Context, tx *sql.Tx, fileID int64, lang, among string) error {
	family := familySQL(lang)
	rows, err := tx.QueryContext(ctx, `
		SELECT n.fqn, (SELECT o.id FROM nodes o CROSS JOIN files f ON f.id = o.file_id
			WHERE o.fqn = n.fqn AND o.kind <> 'package' AND f.language IN (`+family+`)`+among+` ORDER BY f.path LIMIT 1)
		FROM nodes n WHERE n.file_id = ?1 AND n.kind <> 'package'
			AND EXISTS (SELECT 1 FROM nodes t WHERE t.fqn = n.fqn AND t.file_id <> ?1)`, fileID)
	if err != nil {
		return fmt.Errorf("names in several files: %w", err)
	}
	type name struct {
		fqn   string
		first sql.NullInt64
	}
	var names []name
	for rows.Next() {
		var n name
		if err := rows.Scan(&n.fqn, &n.first); err != nil {
			rows.Close()
			return fmt.Errorf("names in several files: %w", err)
		}
		if n.first.Valid {
			names = append(names, n)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("names in several files: %w", err)
	}
	for _, n := range names {
		if _, err := tx.ExecContext(ctx, `
			UPDATE edges SET target_id = ?1 WHERE target_id IN (
				SELECT o.id FROM nodes o CROSS JOIN files f ON f.id = o.file_id
				WHERE o.fqn = ?2 AND o.id <> ?1 AND o.kind <> 'package' AND f.language IN (`+family+`))`, n.first, n.fqn); err != nil {
			return fmt.Errorf("edges into %s: %w", n.fqn, err)
		}
	}
	return nil
}

// syncPackageImports makes a package node's import edges what its files
// import: an edge goes with the last file that has the import.
func syncPackageImports(ctx context.Context, tx *sql.Tx, pkgFQN string) error {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM edges WHERE relation = 'imports' AND source_id = (SELECT id FROM nodes WHERE fqn = ? AND kind = 'package')
		  AND target_fqn NOT IN (SELECT i.target_fqn FROM files f JOIN file_imports i ON i.file_id = f.id WHERE f.package_fqn = ?)`,
		pkgFQN, pkgFQN); err != nil {
		return fmt.Errorf("imports of %s: %w", pkgFQN, err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO edges (source_id, target_id, target_fqn, relation, is_external)
		SELECT p.id, t.id, i.target_fqn, 'imports', CASE WHEN t.id IS NULL THEN MIN(i.is_external) ELSE 0 END
		FROM nodes p
		JOIN files f ON f.package_fqn = p.fqn
		JOIN file_imports i ON i.file_id = f.id
		LEFT JOIN nodes t ON t.id = (SELECT id FROM nodes WHERE fqn = i.target_fqn`+firstOfName+`)
		WHERE p.fqn = ? AND p.kind = 'package'
		GROUP BY i.target_fqn`, pkgFQN); err != nil {
		return fmt.Errorf("imports of %s: %w", pkgFQN, err)
	}
	return nil
}

// A database is made smaller once at least shrinkMinFree of it is free pages,
// and they are a quarter of it: less than that, the next files take them up.
const (
	shrinkMinFree     = 1 << 20
	shrinkFreePercent = 25
)

// shrinkIfSparse gives the disk back the pages a large removal left empty —
// build output that became ignored, a branch without half the tree. SQLite
// keeps them in the file otherwise. The graph is right either way, so a
// database another process is using just stays as it is until a later pass.
func (s *Store) shrinkIfSparse(ctx context.Context) {
	var free, pages, pageSize int64
	for pragma, dst := range map[string]*int64{"freelist_count": &free, "page_count": &pages, "page_size": &pageSize} {
		if err := s.db.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(dst); err != nil {
			return
		}
	}
	if free*pageSize < shrinkMinFree || free*100 < pages*shrinkFreePercent {
		return
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return
	}
	// The rewritten database is in the WAL until a checkpoint moves it over.
	_, _ = s.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
}

var queryStopwords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "from": true,
	"this": true, "that": true, "are": true, "was": true, "will": true,
	"how": true, "what": true, "when": true, "where": true, "which": true,
	"add": true, "get": true, "set": true, "run": true, "new": true,
	"use": true, "can": true, "not": true, "has": true, "its": true,
}

// tokenizeQuery splits a user query into lowercase tokens (min 3 chars, no stopwords).
func tokenizeQuery(q string) []string {
	words := strings.FieldsFunc(q, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	seen := make(map[string]bool, len(words))
	out := make([]string, 0, len(words))
	for _, w := range words {
		w = strings.ToLower(w)
		if len(w) < 3 || queryStopwords[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// FindRelevantNodes returns up to limit nodes whose FQN or short_name contains
// at least one token from query. Results are ranked by number of matching tokens.
// A name that several files declare is one, the first of them by path: MIN gives
// the row's other columns too.
func (s *Store) FindRelevantNodes(ctx context.Context, query string, limit int) ([]Node, error) {
	defer s.readLock(ctx)()
	if s.db == nil {
		return nil, nil
	}
	tokens := tokenizeQuery(query)
	if len(tokens) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 12
	}

	// Build score expression: sum of per-token CASE matches.
	scoreParts := make([]string, len(tokens))
	whereParts := make([]string, len(tokens))
	// Args: CASE args (for SELECT) come first, then WHERE args, then LIMIT.
	args := make([]interface{}, 0, len(tokens)*4+1)

	for i, tok := range tokens {
		pattern := "%" + tok + "%"
		scoreParts[i] = "(CASE WHEN short_name LIKE ? OR fqn LIKE ? THEN 1 ELSE 0 END)"
		whereParts[i] = "(short_name LIKE ? OR fqn LIKE ?)"
		args = append(args, pattern, pattern) // CASE args
	}
	for _, tok := range tokens {
		pattern := "%" + tok + "%"
		args = append(args, pattern, pattern) // WHERE args
	}
	args = append(args, limit)

	q := fmt.Sprintf(`
		SELECT id, file_id, fqn, short_name, kind, line_start, line_end, complexity
		FROM (
			SELECT id, file_id, fqn, short_name, kind, line_start, line_end, complexity,
			       (%s) AS score, MIN((SELECT path FROM files WHERE id = nodes.file_id))
			FROM nodes
			WHERE %s
			GROUP BY fqn
		)
		ORDER BY score DESC, fqn ASC
		LIMIT ?`,
		strings.Join(scoreParts, " + "),
		strings.Join(whereParts, " OR "),
	)

	rows, err := s.q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("find relevant nodes: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.FileID, &n.FQN, &n.ShortName, &n.Kind, &n.LineStart, &n.LineEnd, &n.Complexity); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

// SearchWords is FindRelevantNodes with the paths, and with the share of the
// query's words that a node's name has.
func (s *Store) SearchWords(ctx context.Context, query string, limit int) ([]EmbeddedNode, error) {
	nodes, err := s.FindRelevantNodes(ctx, query, limit)
	if err != nil || len(nodes) == 0 {
		return nil, err
	}
	words := tokenizeQuery(query)
	defer s.readLock(ctx)()
	hits := make([]EmbeddedNode, 0, len(nodes))
	for _, n := range nodes {
		var path string
		err := s.q(ctx).QueryRowContext(ctx, "SELECT path FROM files WHERE id = ?", n.FileID).Scan(&path)
		if errors.Is(err, sql.ErrNoRows) {
			continue // a refresh came between
		}
		if err != nil {
			return nil, fmt.Errorf("search words: %w", err)
		}
		has, name := 0, strings.ToLower(n.FQN+" "+n.ShortName)
		for _, w := range words {
			if strings.Contains(name, w) {
				has++
			}
		}
		hits = append(hits, EmbeddedNode{Node: n, Path: path, Score: float32(has) / float32(len(words))})
	}
	return hits, nil
}

// FindNodeAtLine returns the innermost CKG node containing the given 1-based line
// in the file identified by its CKG-canonical slash-relative path.
// Returns (0, nil) when no node matches.
func (s *Store) FindNodeAtLine(ctx context.Context, filePath string, lineno int) (int64, error) {
	var id int64
	err := s.q(ctx).QueryRowContext(ctx, `
		SELECT n.id
		FROM nodes n
		JOIN files f ON f.id = n.file_id
		WHERE f.path = ? AND n.line_start <= ? AND n.line_end >= ?
		ORDER BY n.line_start DESC
		LIMIT 1`, filePath, lineno, lineno).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

// FQNAtLine returns the FQN of the innermost (narrowest line range) non-package
// node that contains the given 1-based line number in filePath.
// Returns "" when no node covers the line.
func (s *Store) FQNAtLine(ctx context.Context, filePath string, lineno int) (string, error) {
	var fqn string
	err := s.q(ctx).QueryRowContext(ctx, `
		SELECT n.fqn
		FROM nodes n JOIN files f ON f.id = n.file_id
		WHERE f.path = ? AND n.line_start <= ? AND n.line_end >= ?
		  AND n.kind != 'package'
		ORDER BY (n.line_end - n.line_start) ASC
		LIMIT 1`, filePath, lineno, lineno).Scan(&fqn)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return fqn, err
}

// FileSymbol is a lightweight descriptor of a symbol used for file-level listing.
type FileSymbol struct {
	ShortName string
	Kind      string
	LineStart int
	LineEnd   int
}

// SymbolsInFile returns all non-package symbols in a file, ordered by line.
func (s *Store) SymbolsInFile(ctx context.Context, filePath string) ([]FileSymbol, error) {
	rows, err := s.q(ctx).QueryContext(ctx, `
		SELECT n.short_name, n.kind, n.line_start, n.line_end
		FROM nodes n JOIN files f ON f.id = n.file_id
		WHERE f.path = ? AND n.kind != 'package'
		ORDER BY n.line_start`, filePath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FileSymbol
	for rows.Next() {
		var s FileSymbol
		if err := rows.Scan(&s.ShortName, &s.Kind, &s.LineStart, &s.LineEnd); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
