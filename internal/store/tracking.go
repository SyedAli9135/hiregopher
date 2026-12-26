package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

// followUpAfter is when the user is reminded to follow up on an application.
const followUpAfter = 7 // days

// ErrNotAllowed means that a job cannot change to the requested status.
var ErrNotAllowed = errors.New("this change is not possible from the job's current status")

// Event is one change of status.
type Event struct {
	Status job.Status
	Detail string
	At     time.Time
}

// SetStatus moves a job to another status and records the change.
func (s *Store) SetStatus(ctx context.Context, id int64, to job.Status, detail string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("change status: %w", err)
	}
	defer tx.Rollback() // does nothing after a successful commit

	var from job.Status
	err = tx.QueryRowContext(ctx, "SELECT status FROM jobs WHERE id = ?", id).Scan(&from)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read status of job %d: %w", id, err)
	}
	if !from.CanMoveTo(to) {
		return fmt.Errorf("%s to %s: %w", from, to, ErrNotAllowed)
	}

	now := time.Now()
	if _, err := tx.ExecContext(ctx, "UPDATE jobs SET status = ? WHERE id = ?", to, id); err != nil {
		return fmt.Errorf("change status of job %d: %w", id, err)
	}
	if to == job.StatusApplied {
		if _, err := tx.ExecContext(ctx, "UPDATE jobs SET follow_up = ? WHERE id = ? AND follow_up = ''",
			now.AddDate(0, 0, followUpAfter).Format(time.DateOnly), id); err != nil {
			return fmt.Errorf("set follow-up date of job %d: %w", id, err)
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO events (job_id, status, detail, created_at) VALUES (?, ?, ?, ?)",
		id, to, detail, now.Unix()); err != nil {
		return fmt.Errorf("record change of job %d: %w", id, err)
	}
	return tx.Commit()
}

// Events returns the history of a job, newest first.
func (s *Store) Events(ctx context.Context, id int64) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT status, detail, created_at FROM events WHERE job_id = ? ORDER BY id DESC", id)
	if err != nil {
		return nil, fmt.Errorf("list history of job %d: %w", id, err)
	}
	defer rows.Close()
	var events []Event
	for rows.Next() {
		var e Event
		var at int64
		if err := rows.Scan(&e.Status, &e.Detail, &at); err != nil {
			return nil, fmt.Errorf("read history of job %d: %w", id, err)
		}
		e.At = time.Unix(at, 0)
		events = append(events, e)
	}
	return events, rows.Err()
}

// SetTracking saves the user's own notes about a job.
func (s *Store) SetTracking(ctx context.Context, id int64, notes, contact, followUp string) error {
	if followUp != "" {
		if _, err := time.Parse(time.DateOnly, followUp); err != nil {
			return errors.New("the follow-up date is not valid")
		}
	}
	result, err := s.db.ExecContext(ctx, "UPDATE jobs SET notes = ?, contact = ?, follow_up = ? WHERE id = ?",
		notes, contact, followUp, id)
	if err != nil {
		return fmt.Errorf("save notes of job %d: %w", id, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// AddManualJob saves a job the user entered. If its link is already known as a
// manual job, that job is returned instead.
func (s *Store) AddManualJob(ctx context.Context, j job.Job) (id int64, err error) {
	j.Source, j.ExternalID = job.SourceManual, j.URL
	if _, err := s.AddJobs(ctx, []job.Job{j}); err != nil {
		return 0, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT id FROM jobs WHERE source = ? AND external_id = ?", j.Source, j.ExternalID).Scan(&id)
	return id, err
}
