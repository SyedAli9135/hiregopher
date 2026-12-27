package store

import (
	"context"
	"fmt"
	"time"
)

// Message is a drafted message about a job.
type Message struct {
	Kind          string
	Text          string
	Warning       string
	PromptVersion string
	CreatedAt     time.Time
}

// SaveMessage keeps a drafted message with its job.
func (s *Store) SaveMessage(ctx context.Context, jobID int64, m Message) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO messages (job_id, kind, content, warning, prompt_version, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		jobID, m.Kind, m.Text, m.Warning, m.PromptVersion, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("save message for job %d: %w", jobID, err)
	}
	return nil
}

// Messages returns the drafted messages of a job, newest first.
func (s *Store) Messages(ctx context.Context, jobID int64) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT kind, content, warning, prompt_version, created_at FROM messages WHERE job_id = ? ORDER BY id DESC", jobID)
	if err != nil {
		return nil, fmt.Errorf("list messages of job %d: %w", jobID, err)
	}
	defer rows.Close()
	var messages []Message
	for rows.Next() {
		var m Message
		var at int64
		if err := rows.Scan(&m.Kind, &m.Text, &m.Warning, &m.PromptVersion, &at); err != nil {
			return nil, fmt.Errorf("read message of job %d: %w", jobID, err)
		}
		m.CreatedAt = time.Unix(at, 0)
		messages = append(messages, m)
	}
	return messages, rows.Err()
}
