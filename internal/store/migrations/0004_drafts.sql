CREATE TABLE drafts (
    id             INTEGER PRIMARY KEY,
    job_id         INTEGER NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    content        TEXT    NOT NULL, -- JSON
    notes          TEXT    NOT NULL, -- JSON list of what the program removed
    prompt_version TEXT    NOT NULL,
    model          TEXT    NOT NULL,
    created_at     INTEGER NOT NULL, -- Unix seconds
    updated_at     INTEGER NOT NULL  -- Unix seconds
) STRICT;

CREATE INDEX drafts_by_job ON drafts (job_id, id);
