CREATE TABLE g (
    a INTEGER,
    b INTEGER GENERATED ALWAYS AS (a * 2) STORED,
    c TEXT AS (a || ', ' || b) VIRTUAL NOT NULL,
    d TEXT DEFAULT ('x' || 'y')
);
CREATE INDEX g_b ON g (b);
