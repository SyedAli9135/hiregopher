CREATE TABLE scores (
    job_id         INTEGER PRIMARY KEY REFERENCES jobs (id) ON DELETE CASCADE,
    value          INTEGER NOT NULL CHECK (value BETWEEN 0 AND 100),
    details        TEXT    NOT NULL, -- JSON: summary, matches, gaps and concerns
    prompt_version TEXT    NOT NULL,
    model          TEXT    NOT NULL,
    created_at     INTEGER NOT NULL  -- Unix seconds
) STRICT;
