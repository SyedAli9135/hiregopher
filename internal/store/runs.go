package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	maxRunTime = 2 * time.Hour       // after this, an unfinished run has crashed
	keepRuns   = 30 * 24 * time.Hour // how long the history is kept
)

// ErrRunning means that another run has not finished yet.
var ErrRunning = errors.New("another run is still in progress")

// Run is one round of the daily work.
type Run struct {
	Started  time.Time
	Finished time.Time // zero while it is running
	Added    int
	Scored   int
	Problem  string
}

// StartRun records a new run. Only one can be active at a time.
func (s *Store) StartRun(ctx context.Context) (id int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("start run: %w", err)
	}
	defer tx.Rollback() // does nothing after a successful commit

	now := time.Now()
	for _, step := range []struct {
		query string
		args  []any
	}{
		{"UPDATE runs SET finished_at = ?, problem = 'interrupted' WHERE finished_at IS NULL AND started_at < ?",
			[]any{now.Unix(), now.Add(-maxRunTime).Unix()}},
		{"DELETE FROM runs WHERE started_at < ?", []any{now.Add(-keepRuns).Unix()}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return 0, fmt.Errorf("start run: %w", err)
		}
	}
	var active int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM runs WHERE finished_at IS NULL").Scan(&active); err != nil {
		return 0, fmt.Errorf("start run: %w", err)
	}
	if active > 0 {
		return 0, ErrRunning
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO runs (started_at) VALUES (?)", now.Unix())
	if err != nil {
		return 0, fmt.Errorf("start run: %w", err)
	}
	if id, err = result.LastInsertId(); err != nil {
		return 0, fmt.Errorf("start run: %w", err)
	}
	return id, tx.Commit()
}

// FinishRun records the result of a run.
func (s *Store) FinishRun(ctx context.Context, id int64, added, scored int, problem string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE runs SET finished_at = ?, added = ?, scored = ?, problem = ? WHERE id = ?",
		time.Now().Unix(), added, scored, problem, id)
	if err != nil {
		return fmt.Errorf("finish run: %w", err)
	}
	return nil
}

// Runs returns the history, newest first.
func (s *Store) Runs(ctx context.Context) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT started_at, finished_at, added, scored, problem FROM runs ORDER BY id DESC")
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()
	var runs []Run
	for rows.Next() {
		var r Run
		var started int64
		var finished sql.NullInt64
		if err := rows.Scan(&started, &finished, &r.Added, &r.Scored, &r.Problem); err != nil {
			return nil, fmt.Errorf("read run: %w", err)
		}
		r.Started = time.Unix(started, 0)
		if finished.Valid {
			r.Finished = time.Unix(finished.Int64, 0)
		}
		runs = append(runs, r)
	}
	return runs, rows.Err()
}
