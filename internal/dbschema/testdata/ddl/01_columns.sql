-- Types, defaults and what is required.
CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email TEXT NOT NULL UNIQUE,
    name varchar(80) COLLATE NOCASE DEFAULT '',
    note TEXT DEFAULT 'it''s, (a) note',
    score REAL NOT NULL DEFAULT -1.5,
    created_at INTEGER NOT NULL DEFAULT (strftime('%s', 'now')),
    seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    price decimal(10, 2) NULL DEFAULT NULL,
    anything,
    flag BOOLEAN DEFAULT TRUE CHECK (flag IN (0, 1))
);
