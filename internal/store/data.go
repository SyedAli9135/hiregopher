package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
)

// ExportedJob is everything stored about one job.
type ExportedJob struct {
	job.Job
	Score    *job.Score
	History  []Event
	Drafts   []resume.Draft // oldest first
	Messages []Message
}

// Export returns every job with its score, history and documents.
func (s *Store) Export(ctx context.Context) ([]ExportedJob, error) {
	jobs, err := s.ListJobs(ctx)
	if err != nil {
		return nil, err
	}
	scores, err := s.Scores(ctx)
	if err != nil {
		return nil, err
	}
	exported := make([]ExportedJob, len(jobs))
	for i, j := range jobs {
		e := &exported[i]
		if e.Job, err = s.Job(ctx, j.ID); err != nil { // adds the description and notes
			return nil, err
		}
		if score, ok := scores[j.ID]; ok {
			e.Score = &score
		}
		if e.History, err = s.Events(ctx, j.ID); err != nil {
			return nil, err
		}
		if e.Drafts, err = s.drafts(ctx, j.ID); err != nil {
			return nil, err
		}
		if e.Messages, err = s.Messages(ctx, j.ID); err != nil {
			return nil, err
		}
	}
	return exported, nil
}

func (s *Store) drafts(ctx context.Context, jobID int64) ([]resume.Draft, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT content FROM drafts WHERE job_id = ? ORDER BY id", jobID)
	if err != nil {
		return nil, fmt.Errorf("list drafts of job %d: %w", jobID, err)
	}
	defer rows.Close()
	var drafts []resume.Draft
	for rows.Next() {
		var content string
		var d resume.Draft
		if err := rows.Scan(&content); err != nil {
			return nil, fmt.Errorf("read draft of job %d: %w", jobID, err)
		}
		if err := json.Unmarshal([]byte(content), &d); err != nil {
			return nil, fmt.Errorf("decode draft of job %d: %w", jobID, err)
		}
		drafts = append(drafts, d)
	}
	return drafts, rows.Err()
}

// DeleteJob removes a job with its score, history and documents.
func (s *Store) DeleteJob(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM jobs WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete job %d: %w", id, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// ForgetOldJobs deletes the description of jobs that were found before a time
// and never used. The rest stays, so the same job is not added again.
func (s *Store) ForgetOldJobs(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET description = ''
		WHERE status IN (?, ?) AND source != ? AND first_seen_at < ? AND description != ''`,
		job.StatusNew, job.StatusSkipped, job.SourceManual, before.Unix())
	if err != nil {
		return fmt.Errorf("clean up old jobs: %w", err)
	}
	return nil
}

// CopyTo writes a complete copy of the database to a new file.
func (s *Store) CopyTo(ctx context.Context, path string) error {
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	return nil
}

// DeleteAllJobs removes every job and everything linked to it. The times of the
// last fetches stay, so the limits of the job sources are still respected.
func (s *Store) DeleteAllJobs(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM jobs"); err != nil {
		return fmt.Errorf("delete all jobs: %w", err)
	}
	// Rebuild the file, so the deleted text does not stay in unused space.
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return fmt.Errorf("clean the database file: %w", err)
	}
	return nil
}
