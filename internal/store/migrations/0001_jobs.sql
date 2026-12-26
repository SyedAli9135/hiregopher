CREATE TABLE jobs (
    id            INTEGER PRIMARY KEY,
    source        TEXT    NOT NULL,
    external_id   TEXT    NOT NULL,
    url           TEXT    NOT NULL,
    title         TEXT    NOT NULL,
    company       TEXT    NOT NULL,
    location      TEXT    NOT NULL,
    salary        TEXT    NOT NULL,
    description   TEXT    NOT NULL,
    posted_at     INTEGER,          -- Unix seconds, NULL if unknown
    status        TEXT    NOT NULL,
    first_seen_at INTEGER NOT NULL, -- Unix seconds
    UNIQUE (source, external_id)
) STRICT;
