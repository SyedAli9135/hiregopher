-- When each source may be contacted again. Kept in the database so that
-- restarting the program cannot bypass a source's request limit.
CREATE TABLE source_fetches (
    source       TEXT    PRIMARY KEY,
    next_allowed INTEGER NOT NULL -- Unix seconds
) STRICT;
