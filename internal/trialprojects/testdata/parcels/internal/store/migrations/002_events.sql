CREATE TABLE events (
    id        INTEGER PRIMARY KEY,
    parcel_id INTEGER NOT NULL REFERENCES parcels (id) ON DELETE CASCADE,
    state     TEXT NOT NULL,
    at        INTEGER NOT NULL
);

CREATE INDEX events_parcel ON events (parcel_id, at);
