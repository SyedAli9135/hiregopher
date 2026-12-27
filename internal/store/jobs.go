package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

// ErrNotFound means that the requested item is not in the database.
var ErrNotFound = errors.New("not found")

// AddJobs saves the jobs that are not stored yet and returns how many were
// added. Known jobs are left unchanged, so the user's progress is safe. Either
// every new job is saved or none are.
func (s *Store) AddJobs(ctx context.Context, jobs []job.Job) (added int, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("save jobs: %w", err)
	}
	defer tx.Rollback() // does nothing after a successful commit

	now := time.Now().Unix()
	for _, j := range jobs {
		if err := j.Validate(); err != nil {
			return 0, fmt.Errorf("save job %q from %q: %w", j.ExternalID, j.Source, err)
		}
		posted := sql.NullInt64{Int64: j.PostedAt.Unix(), Valid: !j.PostedAt.IsZero()}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO jobs (source, external_id, url, title, company, location,
				salary, description, posted_at, status, first_seen_at, relocation)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (source, external_id) DO NOTHING`,
			j.Source, j.ExternalID, j.URL, j.Title, j.Company, j.Location,
			j.Salary, j.Description, posted, job.StatusNew, now, job.OffersRelocation(j.Description))
		if err != nil {
			return 0, fmt.Errorf("save job %q from %q: %w", j.ExternalID, j.Source, err)
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("count saved jobs: %w", err)
		}
		added += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("save jobs: %w", err)
	}
	return added, nil
}

// CountJobs returns the number of stored jobs.
func (s *Store) CountJobs(ctx context.Context) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM jobs").Scan(&n); err != nil {
		return 0, fmt.Errorf("count jobs: %w", err)
	}
	return n, nil
}

// ListJobs returns every job, with the most recently found first. Descriptions
// are left out because they are large.
func (s *Store) ListJobs(ctx context.Context) ([]job.Job, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source, external_id, url, title, company, location,
			salary, posted_at, status, first_seen_at, follow_up, coalesce(relocation, 0), description = ''
		FROM jobs ORDER BY first_seen_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	var jobs []job.Job
	for rows.Next() {
		var j job.Job
		var posted sql.NullInt64
		var firstSeen int64
		if err := rows.Scan(&j.ID, &j.Source, &j.ExternalID, &j.URL, &j.Title, &j.Company,
			&j.Location, &j.Salary, &posted, &j.Status, &firstSeen, &j.FollowUp, &j.Relocation, &j.NoText); err != nil {
			return nil, fmt.Errorf("read job: %w", err)
		}
		if posted.Valid {
			j.PostedAt = time.Unix(posted.Int64, 0).UTC()
		}
		j.FirstSeenAt = time.Unix(firstSeen, 0).UTC()
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	return jobs, nil
}

// Job returns one job with its full description.
func (s *Store) Job(ctx context.Context, id int64) (job.Job, error) {
	var j job.Job
	var posted sql.NullInt64
	var firstSeen int64
	err := s.db.QueryRowContext(ctx, `
		SELECT id, source, external_id, url, title, company, location,
			salary, description, posted_at, status, first_seen_at, notes, contact, follow_up, coalesce(relocation, 0), description = ''
		FROM jobs WHERE id = ?`, id).Scan(&j.ID, &j.Source, &j.ExternalID, &j.URL, &j.Title, &j.Company,
		&j.Location, &j.Salary, &j.Description, &posted, &j.Status, &firstSeen, &j.Notes, &j.Contact, &j.FollowUp, &j.Relocation, &j.NoText)
	if errors.Is(err, sql.ErrNoRows) {
		return job.Job{}, ErrNotFound
	}
	if err != nil {
		return job.Job{}, fmt.Errorf("read job %d: %w", id, err)
	}
	if posted.Valid {
		j.PostedAt = time.Unix(posted.Int64, 0).UTC()
	}
	j.FirstSeenAt = time.Unix(firstSeen, 0).UTC()
	return j, nil
}

// fillRelocation works out the relocation column for jobs saved before it
// existed.
func (s *Store) fillRelocation(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, "SELECT id, description FROM jobs WHERE relocation IS NULL")
	if err != nil {
		return err
	}
	defer rows.Close()
	offers := map[int64]bool{}
	for rows.Next() {
		var id int64
		var description string
		if err := rows.Scan(&id, &description); err != nil {
			return err
		}
		offers[id] = job.OffersRelocation(description)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || len(offers) == 0 {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, offer := range offers {
		if _, err := tx.ExecContext(ctx, "UPDATE jobs SET relocation = ? WHERE id = ?", offer, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetDescription saves the text the user pasted for a job without one.
func (s *Store) SetDescription(ctx context.Context, id int64, text string) error {
	result, err := s.db.ExecContext(ctx, "UPDATE jobs SET description = ?, relocation = ? WHERE id = ? AND description = ''",
		text, job.OffersRelocation(text), id)
	if err != nil {
		return fmt.Errorf("save description of job %d: %w", id, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotAllowed)
	}
	return nil
}
