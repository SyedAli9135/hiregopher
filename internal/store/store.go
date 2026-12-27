// Package store saves HireGopher's data in a local SQLite database.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"

	_ "modernc.org/sqlite" // registers the "sqlite" database driver
)

// Store provides access to the database.
type Store struct {
	db *sql.DB
}

// Open opens the database, creating it if needed, and applies new migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	// Create the file first so that it is private from the start. SQLite gives
	// its temporary files the same permissions.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open database file: %w", err)
	}
	if err := errors.Join(f.Chmod(0o600), f.Close()); err != nil {
		return nil, fmt.Errorf("protect database file: %w", err)
	}

	db, err := sql.Open("sqlite", dataSource(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		return nil, errors.Join(fmt.Errorf("update database: %w", err), db.Close())
	}
	s := &Store{db: db}
	if err := s.fillRelocation(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("update database: %w", err), db.Close())
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// dataSource adds the settings that every database connection needs.
//
// It keeps SQLite's default journal mode. Switching a new database to WAL mode
// can fail with "database is locked" when several programs open it together.
func dataSource(path string) string {
	settings := url.Values{
		"_pragma": {
			"busy_timeout(5000)", // wait up to 5 seconds if the database is busy
			"foreign_keys(1)",    // enforce links between tables
		},
		"_txlock": {"immediate"}, // take the write lock when a transaction starts
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: settings.Encode()}
	return u.String()
}
