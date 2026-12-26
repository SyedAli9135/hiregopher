package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ClaimFetch reserves the right to contact a source now. If the source was
// contacted too recently, it returns false and the time it may be used again.
// It is one SQL statement, so two programs cannot both claim the same source.
func (s *Store) ClaimFetch(ctx context.Context, source string, interval time.Duration) (ok bool, next time.Time, err error) {
	now := time.Now()
	var unix int64
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO source_fetches (source, next_allowed) VALUES (?, ?)
		ON CONFLICT (source) DO UPDATE SET next_allowed = excluded.next_allowed
		WHERE next_allowed <= ?
		RETURNING next_allowed`,
		source, now.Add(interval).Unix(), now.Unix()).Scan(&unix)
	if err == nil {
		return true, time.Unix(unix, 0), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, time.Time{}, fmt.Errorf("claim source %q: %w", source, err)
	}
	if err := s.db.QueryRowContext(ctx,
		"SELECT next_allowed FROM source_fetches WHERE source = ?", source).Scan(&unix); err != nil {
		return false, time.Time{}, fmt.Errorf("read next fetch time for %q: %w", source, err)
	}
	return false, time.Unix(unix, 0), nil
}

// ReleaseFetch gives back a claim when the source was never reached, for
// example because the computer is offline.
func (s *Store) ReleaseFetch(ctx context.Context, source string) error {
	if _, err := s.db.ExecContext(ctx,
		"UPDATE source_fetches SET next_allowed = 0 WHERE source = ?", source); err != nil {
		return fmt.Errorf("release source %q: %w", source, err)
	}
	return nil
}
