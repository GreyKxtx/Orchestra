-- A graph of schema 5, as the programs of the time made one.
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
    fqn         TEXT UNIQUE NOT NULL,
    short_name  TEXT NOT NULL,
    kind        TEXT NOT NULL,
    line_start  INTEGER NOT NULL,
    line_end    INTEGER NOT NULL,
    complexity  INTEGER NOT NULL DEFAULT 0,
    package     TEXT NOT NULL DEFAULT '',
    FOREIGN KEY(file_id) REFERENCES files(id) ON DELETE CASCADE
);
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

CREATE TABLE traces (
    id          TEXT PRIMARY KEY,
    service     TEXT,
    started_at  DATETIME,
    duration_ms INTEGER
);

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

CREATE TABLE node_embeddings (
    node_id      INTEGER PRIMARY KEY,
    model        TEXT NOT NULL,
    dim          INTEGER NOT NULL,
    vector       BLOB NOT NULL,
    content_hash TEXT NOT NULL DEFAULT '',
    FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
);
CREATE INDEX idx_node_embeddings_model ON node_embeddings(model);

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
CREATE INDEX IF NOT EXISTS idx_edges_called_as ON edges(called_as) WHERE called_as IS NOT NULL;

CREATE TABLE ckg_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
INSERT INTO ckg_meta VALUES ('parser_version', '4');
PRAGMA user_version = 5;
