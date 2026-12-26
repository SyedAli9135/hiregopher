ALTER TABLE jobs ADD COLUMN notes     TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN contact   TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN follow_up TEXT NOT NULL DEFAULT ''; -- a date such as 2026-01-31

CREATE TABLE events (
    id         INTEGER PRIMARY KEY,
    job_id     INTEGER NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    status     TEXT    NOT NULL, -- the new status
    detail     TEXT    NOT NULL, -- for example the reason for skipping
    created_at INTEGER NOT NULL  -- Unix seconds
) STRICT;

CREATE INDEX events_by_job ON events (job_id, id);
