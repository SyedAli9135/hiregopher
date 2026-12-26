package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
)

// Migrations are numbered SQL files that run once, in order. Never edit one
// that has been released. Add a new file instead.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrate applies the migrations this database has not seen. SQLite's
// user_version records how many have run. Everything happens in one
// transaction, so a failure leaves the database unchanged.
func migrate(ctx context.Context, db *sql.DB, files fs.FS) error {
	names, err := fs.Glob(files, "migrations/*.sql") // sorted by name
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // does nothing after a successful commit

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(names) {
		return fmt.Errorf("database version %d is newer than this program supports (%d)", version, len(names))
	}

	for _, name := range names[version:] {
		query, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(query)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	// PRAGMA does not accept query parameters. The value is our own integer.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(names))); err != nil {
		return err
	}
	return tx.Commit()
}
