package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

// SaveScore stores a score, replacing an older one for the same job.
func (s *Store) SaveScore(ctx context.Context, jobID int64, score job.Score) error {
	details, err := json.Marshal(score)
	if err != nil {
		return fmt.Errorf("encode score: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO scores (job_id, value, details, prompt_version, model, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (job_id) DO UPDATE SET value = excluded.value, details = excluded.details,
			prompt_version = excluded.prompt_version, model = excluded.model, created_at = excluded.created_at`,
		jobID, score.Value, string(details), score.PromptVersion, score.Model, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("save score for job %d: %w", jobID, err)
	}
	return nil
}

// Scores returns every score by job ID.
func (s *Store) Scores(ctx context.Context) (map[int64]job.Score, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT job_id, details, prompt_version, model FROM scores")
	if err != nil {
		return nil, fmt.Errorf("list scores: %w", err)
	}
	defer rows.Close()

	scores := map[int64]job.Score{}
	for rows.Next() {
		var id int64
		var details string
		var score job.Score
		if err := rows.Scan(&id, &details, &score.PromptVersion, &score.Model); err != nil {
			return nil, fmt.Errorf("read score: %w", err)
		}
		if err := json.Unmarshal([]byte(details), &score); err != nil {
			return nil, fmt.Errorf("decode score for job %d: %w", id, err)
		}
		scores[id] = score
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list scores: %w", err)
	}
	return scores, nil
}
