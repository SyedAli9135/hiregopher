CREATE TABLE runs (
    id          INTEGER PRIMARY KEY,
    started_at  INTEGER NOT NULL, -- Unix seconds
    finished_at INTEGER,          -- NULL while it is running
    added       INTEGER NOT NULL DEFAULT 0,
    scored      INTEGER NOT NULL DEFAULT 0,
    problem     TEXT    NOT NULL DEFAULT '' -- empty if everything worked
) STRICT;
