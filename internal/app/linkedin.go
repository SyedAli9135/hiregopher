package app

import (
	"context"
	"fmt"

	"github.com/SyedAli9135/hiregopher/internal/ai"
	"github.com/SyedAli9135/hiregopher/internal/linkedin"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

// ReviewLinkedIn compares the imported profile with the master resume and
// saves suggestions.
func (a *App) ReviewLinkedIn(ctx context.Context) error {
	cfg, err := a.Config()
	if err != nil {
		return err
	}
	r, err := a.Resume()
	if err != nil {
		return err
	}
	p, err := linkedin.Load(a.Paths.LinkedInFile())
	if err != nil {
		return err
	}
	review, err := ai.ReviewProfile(ctx, a.NewAsker(cfg), r, p, cfg.Search.Roles)
	if err != nil {
		return err
	}
	p.Review = &review
	return linkedin.Save(a.Paths.LinkedInFile(), p)
}

// WriteMessage drafts a message about a job. The user sends it.
func (a *App) WriteMessage(ctx context.Context, id int64, kind, received string) error {
	cfg, err := a.Config()
	if err != nil {
		return err
	}
	r, err := a.Resume()
	if err != nil {
		return err
	}
	j, err := a.DB.Job(ctx, id)
	if err != nil {
		return fmt.Errorf("job %d: %w", id, err)
	}
	m, err := ai.WriteMessage(ctx, a.NewAsker(cfg), r, j, kind, received)
	if err != nil {
		return err
	}
	return a.DB.SaveMessage(ctx, id, store.Message{Kind: kind, Text: m.Text, Warning: m.Warning, PromptVersion: ai.MessagePromptVersion})
}
