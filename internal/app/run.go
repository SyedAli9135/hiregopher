package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

// keepUnused is how long the text of an unused job is kept. Older new jobs are
// hidden, because they are probably filled.
const keepUnused = 90 * 24 * time.Hour

// RunDaily gets new jobs, scores the best ones and cleans up. One failing part
// does not stop the others. The result is kept in the run history.
func (a *App) RunDaily(ctx context.Context) (added, scored int, err error) {
	id, err := a.DB.StartRun(ctx)
	if err != nil {
		return 0, 0, err
	}

	var problems []error
	results, err := a.Fetch(ctx)
	if err != nil {
		problems = append(problems, err)
	}
	if alerts, err := a.FetchAlerts(ctx); err != nil {
		problems = append(problems, fmt.Errorf("alert emails: %w", err))
	} else {
		added += alerts.Added
		if len(alerts.Failed) > 0 {
			problems = append(problems, fmt.Errorf("%d alert emails could not be read", len(alerts.Failed)))
		}
	}
	var failed []string
	for _, r := range results {
		added += r.Added
		if r.Err != nil {
			failed = append(failed, r.Source)
		}
	}
	if len(failed) > 0 {
		problems = append(problems, fmt.Errorf("these sources failed: %s", strings.Join(failed, ", ")))
	}
	scored, _, err = a.ScoreNew(ctx, func(job.Job, job.Score, int, int) {})
	if err != nil {
		problems = append(problems, err)
	}
	if err := a.DB.ForgetOldJobs(ctx, time.Now().Add(-keepUnused)); err != nil {
		problems = append(problems, err)
	}

	err = errors.Join(problems...)
	problem := ""
	if err != nil {
		problem = strings.ReplaceAll(err.Error(), "\n", "; ")
	}
	// Record the result even if the user has just stopped the program.
	return added, scored, errors.Join(err, a.DB.FinishRun(context.WithoutCancel(ctx), id, added, scored, problem))
}
