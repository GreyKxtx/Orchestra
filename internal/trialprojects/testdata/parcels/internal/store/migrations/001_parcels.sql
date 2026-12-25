CREATE TABLE couriers (
    id    INTEGER PRIMARY KEY,
    name  TEXT NOT NULL,
    phone TEXT NOT NULL DEFAULT ''
);

CREATE TABLE parcels (
    id         INTEGER PRIMARY KEY,
    number     TEXT NOT NULL UNIQUE,
    recipient  TEXT NOT NULL,
    address    TEXT NOT NULL,
    grams      INTEGER NOT NULL,
    state      TEXT NOT NULL,
    courier_id INTEGER REFERENCES couriers (id),
    updated_at INTEGER NOT NULL
);

CREATE INDEX parcels_state ON parcels (state, updated_at);
