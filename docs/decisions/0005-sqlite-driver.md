# 0005: Pure Go SQLite driver

**Status:** Accepted, 2026-12-26

## Context
Go has no built-in SQLite driver, so decision 0002 needs one. The app should be easy to
build and install.

## Decision
Use `modernc.org/sqlite` through Go's standard `database/sql` package.

## Rejected options
- **`mattn/go-sqlite3`:** widely used, but needs a C compiler and makes builds for other
  systems harder.
- **An ORM:** hides the SQL and adds a large dependency for a few simple queries.

## Consequences
`go build` works without a C compiler. The driver brings in several other modules and may
be slower than the C version, which should not matter at this size. Only
`internal/store` imports it, so it can be replaced.
