// Package app contains the actions shared by the terminal commands and the
// dashboard.
package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/ai"
	"github.com/SyedAli9135/hiregopher/internal/config"
	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
	"github.com/SyedAli9135/hiregopher/internal/source"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

// scoreWorkers is how many jobs are scored at the same time.
const scoreWorkers = 3

// App gives access to the user's data and to Claude.
type App struct {
	DB       *store.Store
	Paths    config.Paths
	NewAsker func(config.Config) ai.Asker
}

// Open finds the user's files and opens the database.
func Open(ctx context.Context) (*App, error) {
	paths, err := config.DefaultPaths()
	if err != nil {
		return nil, err
	}
	// Opening would create a missing database, so look for the files first.
	for _, file := range []string{paths.ConfigFile(), paths.DatabaseFile()} {
		if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s is missing; run \"hiregopher init\" first", file)
		}
	}
	db, err := store.Open(ctx, paths.DatabaseFile())
	if err != nil {
		return nil, err
	}
	return &App{
		DB: db, Paths: paths,
		NewAsker: func(c config.Config) ai.Asker { return ai.Claude{Program: "claude", Model: c.AI.Model} },
	}, nil
}

// Config reads the settings each time, so edits take effect without a restart.
func (a *App) Config() (config.Config, error) { return config.Load(a.Paths.ConfigFile()) }

// Resume reads the master resume.
func (a *App) Resume() (resume.Resume, error) { return resume.Load(a.Paths.ResumeFile()) }

// Fetch gets new jobs from the job sites and from the companies in the settings.
func (a *App) Fetch(ctx context.Context) ([]source.Result, error) {
	cfg, err := a.Config()
	if err != nil {
		return nil, err
	}
	sources := source.Feeds()
	for _, page := range cfg.Companies {
		board, err := source.Board(page)
		if err != nil {
			return nil, err
		}
		sources = append(sources, board)
	}
	return source.FetchAll(ctx, http.DefaultClient, a.DB, sources), nil
}

// Ranked is a job with its score, which is nil until Claude has read the job.
type Ranked struct {
	job.Job
	Score *job.Score
}

// NewJobs returns the suitable jobs that the user has not acted on, best first.
func (a *App) NewJobs(ctx context.Context) ([]Ranked, job.Selection, error) {
	cfg, err := a.Config()
	if err != nil {
		return nil, job.Selection{}, err
	}
	all, err := a.DB.ListJobs(ctx)
	if err != nil {
		return nil, job.Selection{}, err
	}
	oldest := time.Now().Add(-keepUnused)
	selected := cfg.Search.Select(slices.DeleteFunc(all, func(j job.Job) bool {
		return j.Status != job.StatusNew || (j.Source != job.SourceManual && j.FirstSeenAt.Before(oldest))
	}))
	ranked, err := a.Rank(ctx, selected.Jobs)
	return ranked, selected, err
}

// Rank adds scores and sorts the best first. Jobs without a score keep their
// order and come before poor matches, because they may still be good.
func (a *App) Rank(ctx context.Context, jobs []job.Job) ([]Ranked, error) {
	scores, err := a.DB.Scores(ctx)
	if err != nil {
		return nil, err
	}
	ranked := make([]Ranked, len(jobs))
	for i, j := range jobs {
		ranked[i].Job = j
		if s, ok := scores[j.ID]; ok {
			ranked[i].Score = &s
		}
	}
	value := func(r Ranked) int {
		switch {
		case r.Score == nil:
			return 0
		case r.Score.Verdict() == "poor":
			return r.Score.Value - 100
		default:
			return r.Score.Value
		}
	}
	slices.SortStableFunc(ranked, func(a, b Ranked) int { return cmp.Compare(value(b), value(a)) })
	return ranked, nil
}

// ScoreNew scores the most relevant jobs without a score, up to the limit in
// the settings. It calls progress after each job, one call at a time, and
// returns how many were scored and how many still wait.
func (a *App) ScoreNew(ctx context.Context, progress func(j job.Job, s job.Score, done, total int)) (done, waiting int, err error) {
	cfg, err := a.Config()
	if err != nil {
		return 0, 0, err
	}
	r, err := a.Resume()
	if err != nil {
		return 0, 0, err
	}
	ranked, _, err := a.NewJobs(ctx)
	if err != nil {
		return 0, 0, err
	}
	var queue []job.Job
	for _, j := range ranked {
		if j.Score == nil && !j.NoText && cfg.Search.Relevance(j.Job) > 0 {
			queue = append(queue, j.Job)
		}
	}
	batch := queue[:min(len(queue), cfg.AI.MaxScoresPerRun)]

	// Stop starting new work after a failure, because the cause, such as a
	// usage limit, would probably affect every other job too. Work that has
	// already started uses ctx, so it can still finish and be saved.
	sending, stopSending := context.WithCancel(ctx)
	defer stopSending()
	next := make(chan job.Job)
	asker := a.NewAsker(cfg)
	var wg sync.WaitGroup
	var mu sync.Mutex // protects done, firstErr and progress
	var firstErr error
	for range scoreWorkers {
		wg.Go(func() {
			for j := range next {
				score, err := a.score(ctx, asker, cfg, r, j.ID)
				mu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("score %q: %w", j.Title, err)
					}
					stopSending()
				} else {
					done++
					progress(j, score, done, len(batch))
				}
				mu.Unlock()
			}
		})
	}
send:
	for _, j := range batch {
		select {
		case next <- j:
		case <-sending.Done():
			break send
		}
	}
	close(next)
	wg.Wait()
	if firstErr == nil {
		firstErr = ctx.Err() // stopped by the user
	}
	return done, len(queue) - done, firstErr
}

// ScoreOne scores a single job, even if it already has a score.
func (a *App) ScoreOne(ctx context.Context, id int64) (job.Score, error) {
	cfg, err := a.Config()
	if err != nil {
		return job.Score{}, err
	}
	r, err := a.Resume()
	if err != nil {
		return job.Score{}, err
	}
	return a.score(ctx, a.NewAsker(cfg), cfg, r, id)
}

func (a *App) score(ctx context.Context, asker ai.Asker, cfg config.Config, r resume.Resume, id int64) (job.Score, error) {
	j, err := a.DB.Job(ctx, id)
	if err != nil {
		return job.Score{}, err
	}
	if j.NoText {
		return job.Score{}, ErrNoText
	}
	score, err := ai.Score(ctx, asker, r, cfg.Search, j)
	if err != nil {
		return job.Score{}, err
	}
	// Save a finished answer even if the user has just stopped the program.
	return score, a.DB.SaveScore(context.WithoutCancel(ctx), id, score)
}

// ErrNoText means that Claude has nothing to read.
var ErrNoText = errors.New("this job has no description yet; open the original post and paste its text first")

// ErrAlreadyApplied protects the documents of a sent application.
var ErrAlreadyApplied = errors.New("documents can only be drafted before you apply")

// Draft prepares a new version of the documents for a job.
func (a *App) Draft(ctx context.Context, id int64) (store.SavedDraft, error) {
	cfg, err := a.Config()
	if err != nil {
		return store.SavedDraft{}, err
	}
	r, err := a.Resume()
	if err != nil {
		return store.SavedDraft{}, err
	}
	j, err := a.DB.Job(ctx, id)
	if err != nil {
		return store.SavedDraft{}, fmt.Errorf("job %d: %w", id, err)
	}
	if j.NoText {
		return store.SavedDraft{}, ErrNoText
	}
	if j.Status != job.StatusDrafted && !j.Status.CanMoveTo(job.StatusDrafted) {
		return store.SavedDraft{}, ErrAlreadyApplied
	}

	d, notes, model, err := ai.WriteDraft(ctx, a.NewAsker(cfg), r, j)
	if err != nil {
		return store.SavedDraft{}, err
	}
	saved := store.SavedDraft{JobID: id, Draft: d, Notes: notes, Model: model, PromptVersion: ai.DraftPromptVersion}
	ctx = context.WithoutCancel(ctx) // keep a finished draft
	if saved.ID, err = a.DB.AddDraft(ctx, saved); err != nil {
		return store.SavedDraft{}, err
	}
	return saved, a.markDrafted(ctx, id, "Claude prepared a new version")
}

// EditDraft saves the user's changes. The job must then be approved again.
func (a *App) EditDraft(ctx context.Context, jobID, draftID int64, d resume.Draft) error {
	j, err := a.DB.Job(ctx, jobID)
	if err != nil {
		return err
	}
	if j.Status != job.StatusDrafted && !j.Status.CanMoveTo(job.StatusDrafted) {
		return ErrAlreadyApplied
	}
	if err := a.DB.UpdateDraft(ctx, draftID, d); err != nil {
		return err
	}
	return a.markDrafted(ctx, jobID, "You edited the documents")
}

func (a *App) markDrafted(ctx context.Context, id int64, detail string) error {
	j, err := a.DB.Job(ctx, id)
	if err != nil || j.Status == job.StatusDrafted {
		return err
	}
	return a.DB.SetStatus(ctx, id, job.StatusDrafted, detail)
}
