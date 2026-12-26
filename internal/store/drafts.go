package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/resume"
)

// SavedDraft is a draft with the details of how it was made.
type SavedDraft struct {
	ID            int64
	JobID         int64
	Draft         resume.Draft
	Notes         []string // what the program removed from Claude's answer
	PromptVersion string
	Model         string
}

// AddDraft stores a new version of the documents for a job. Older versions are
// kept. It returns the ID of the new one.
func (s *Store) AddDraft(ctx context.Context, d SavedDraft) (int64, error) {
	content, err := json.Marshal(d.Draft)
	if err != nil {
		return 0, fmt.Errorf("encode draft: %w", err)
	}
	notes, err := json.Marshal(d.Notes)
	if err != nil {
		return 0, fmt.Errorf("encode draft notes: %w", err)
	}
	now := time.Now().Unix()
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO drafts (job_id, content, notes, prompt_version, model, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.JobID, string(content), string(notes), d.PromptVersion, d.Model, now, now)
	if err != nil {
		return 0, fmt.Errorf("save draft for job %d: %w", d.JobID, err)
	}
	return result.LastInsertId()
}

// UpdateDraft saves the user's edits.
func (s *Store) UpdateDraft(ctx context.Context, id int64, d resume.Draft) error {
	content, err := json.Marshal(d)
	if err != nil {
		return fmt.Errorf("encode draft: %w", err)
	}
	result, err := s.db.ExecContext(ctx, "UPDATE drafts SET content = ?, updated_at = ? WHERE id = ?",
		string(content), time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("update draft %d: %w", id, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// LatestDraft returns the newest version for a job, or ErrNotFound.
func (s *Store) LatestDraft(ctx context.Context, jobID int64) (SavedDraft, error) {
	d := SavedDraft{JobID: jobID}
	var content, notes string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, content, notes, prompt_version, model FROM drafts
		WHERE job_id = ? ORDER BY id DESC LIMIT 1`, jobID).
		Scan(&d.ID, &content, &notes, &d.PromptVersion, &d.Model)
	if errors.Is(err, sql.ErrNoRows) {
		return SavedDraft{}, ErrNotFound
	}
	if err != nil {
		return SavedDraft{}, fmt.Errorf("read draft for job %d: %w", jobID, err)
	}
	if err := errors.Join(json.Unmarshal([]byte(content), &d.Draft), json.Unmarshal([]byte(notes), &d.Notes)); err != nil {
		return SavedDraft{}, fmt.Errorf("decode draft %d: %w", d.ID, err)
	}
	return d, nil
}
