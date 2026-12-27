CREATE TABLE messages (
    id             INTEGER PRIMARY KEY,
    job_id         INTEGER NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    kind           TEXT    NOT NULL, -- note or reply
    content        TEXT    NOT NULL, -- the drafted text; received messages are not kept
    warning        TEXT    NOT NULL,
    prompt_version TEXT    NOT NULL,
    created_at     INTEGER NOT NULL  -- Unix seconds
) STRICT;

CREATE INDEX messages_by_job ON messages (job_id, id);
