CREATE TABLE events (type TEXT, status TEXT, date TEXT, key TEXT, value TEXT, hash TEXT, action TEXT,
    begin TEXT, "end" TEXT, comment TEXT, enum TEXT, range TEXT, year INTEGER, position INTEGER,
    UNIQUE (type, key) ON CONFLICT REPLACE, CHECK (value <> ',' AND (length(key) > 0)));
CREATE INDEX events_type ON events (type, "date");
CREATE TABLE drops (a TEXT REFERENCES events (type) , b TEXT DEFAULT "text", c TEXT NOT NULL ON CONFLICT IGNORE UNIQUE ON CONFLICT REPLACE);
CREATE TABLE gone (a);
DROP TABLE gone;
DROP TABLE IF EXISTS never;
