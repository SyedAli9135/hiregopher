package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/SyedAli9135/hiregopher/internal/ai"
	"github.com/SyedAli9135/hiregopher/internal/config"
	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

// scoreWorkers is how many jobs are scored at the same time.
const scoreWorkers = 3

func newAsker(cfg config.Config) ai.Asker {
	return ai.Claude{Program: "claude", Model: cfg.AI.Model}
}

func runResume(ctx context.Context, stdout io.Writer, file string) error {
	cfg, db, err := openApp(ctx)
	if err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	text, err := resume.ReadFile(ctx, file)
	if err != nil {
		return err
	}

	fmt.Fprintln(stdout, "Claude is reading your resume. This can take a minute.")
	r, unsure, err := ai.ImportResume(ctx, newAsker(cfg), text)
	if err != nil {
		return err
	}
	backup, err := resume.Save(paths.ResumeFile(), r)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Saved your master resume: %s\n", paths.ResumeFile())
	fmt.Fprintf(stdout, "Found %d jobs, %d projects, %d education entries and %d skills.\n",
		len(r.Experience), len(r.Projects), len(r.Education), len(r.Skills))
	if backup != "" {
		fmt.Fprintf(stdout, "Your previous one is kept: %s\n", backup)
	}
	if len(unsure) > 0 {
		fmt.Fprintln(stdout, "\nPlease check these values. They do not match your file exactly:")
		for _, fact := range unsure {
			fmt.Fprintf(stdout, "  - %s\n", shorten(fact, 100))
		}
	}
	fmt.Fprintln(stdout, "\nReview the file before you use it, and add anything that is missing.")
	return nil
}

func runScore(ctx context.Context, stdout io.Writer) error {
	cfg, db, err := openApp(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	r, err := resume.Load(paths.ResumeFile())
	if err != nil {
		return err
	}
	return scoreJobs(ctx, stdout, db, newAsker(cfg), cfg, r)
}

// scoreJobs scores the most relevant jobs that have no score yet, up to the
// limit in the settings.
func scoreJobs(ctx context.Context, stdout io.Writer, db *store.Store, asker ai.Asker, cfg config.Config, r resume.Resume) error {
	jobs, err := db.ListJobs(ctx)
	if err != nil {
		return err
	}
	scores, err := db.Scores(ctx)
	if err != nil {
		return err
	}
	var waiting []job.Job
	for _, j := range cfg.Search.Select(jobs).Jobs {
		if _, done := scores[j.ID]; !done && cfg.Search.Relevance(j) > 0 {
			waiting = append(waiting, j)
		}
	}
	batch := waiting[:min(len(waiting), cfg.AI.MaxScoresPerRun)]
	if len(batch) == 0 {
		fmt.Fprintln(stdout, "No new jobs to score.")
		return nil
	}
	fmt.Fprintf(stdout, "Scoring %d of %d waiting jobs with Claude.\n", len(batch), len(waiting))

	// Stop starting new work after a failure, because the cause, such as a
	// usage limit, would probably affect every other job too. Work that has
	// already started uses ctx, so it can still finish and be saved.
	sending, stopSending := context.WithCancel(ctx)
	defer stopSending()
	queue := make(chan job.Job)
	var wg sync.WaitGroup
	var mu sync.Mutex // protects stdout, done and firstErr
	var firstErr error
	done := 0
	for range scoreWorkers {
		wg.Go(func() {
			for j := range queue {
				score, err := scoreOne(ctx, db, asker, cfg, r, j)
				mu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = fmt.Errorf("score %q: %w", j.Title, err)
					}
					stopSending()
				} else {
					done++
					fmt.Fprintf(stdout, "%3d  %-8s  %s, %s\n", score.Value, score.Verdict(), shorten(j.Title, 50), shorten(j.Company, 30))
				}
				mu.Unlock()
			}
		})
	}
send:
	for _, j := range batch {
		select {
		case queue <- j:
		case <-sending.Done():
			break send
		}
	}
	close(queue)
	wg.Wait()

	if firstErr == nil {
		firstErr = ctx.Err() // stopped by the user before all jobs were sent
	}
	if firstErr != nil {
		return errors.Join(fmt.Errorf("stopped after %d of %d jobs; finished scores are saved", done, len(batch)), firstErr)
	}
	fmt.Fprintf(stdout, "Done. Jobs still waiting: %d\n", len(waiting)-len(batch))
	return nil
}

func scoreOne(ctx context.Context, db *store.Store, asker ai.Asker, cfg config.Config, r resume.Resume, j job.Job) (job.Score, error) {
	var err error
	if j.Description, err = db.Description(ctx, j.ID); err != nil {
		return job.Score{}, err
	}
	score, err := ai.Score(ctx, asker, r, cfg.Search, j)
	if err != nil {
		return job.Score{}, err
	}
	// Save a finished answer even if the user has just pressed Ctrl+C.
	return score, db.SaveScore(context.WithoutCancel(ctx), j.ID, score)
}
