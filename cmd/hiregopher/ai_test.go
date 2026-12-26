package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SyedAli9135/hiregopher/internal/ai"
	"github.com/SyedAli9135/hiregopher/internal/config"
	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

type countingAsker struct {
	calls     atomic.Int32
	failAfter int32
}

func (a *countingAsker) Ask(_ context.Context, _ ai.Request, out any) (string, error) {
	if a.calls.Add(1) > a.failAfter {
		return "", errors.New("usage limit reached")
	}
	return "fake", json.Unmarshal([]byte(`{"score":80,"summary":"Good"}`), out)
}

func TestScoreJobs(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	jobs := []job.Job{{Source: "x", ExternalID: "other", Title: "Accountant", URL: "https://example.com"}}
	for i := range 10 {
		jobs = append(jobs, job.Job{Source: "x", ExternalID: fmt.Sprint(i), Title: "Go Developer", URL: "https://example.com"})
	}
	if _, err := db.AddJobs(t.Context(), jobs); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Search.Roles = []string{"Go Developer"}
	cfg.AI.MaxScoresPerRun = 4

	run := func(a *countingAsker) error {
		return scoreJobs(t.Context(), &bytes.Buffer{}, db, a, cfg, resume.Resume{})
	}
	check := func(want int) {
		t.Helper()
		if scores, err := db.Scores(t.Context()); err != nil || len(scores) != want {
			t.Fatalf("%d scores, %v; want %d", len(scores), err, want)
		}
	}

	// The limit is never exceeded.
	a := &countingAsker{failAfter: 100}
	if err := run(a); err != nil || a.calls.Load() != 4 {
		t.Fatalf("%d calls, %v; want 4", a.calls.Load(), err)
	}
	check(4)

	// After a failure, finished work is kept and no new work starts.
	a = &countingAsker{failAfter: 1}
	if err := run(a); err == nil || !strings.Contains(err.Error(), "usage limit reached") {
		t.Fatalf("error = %v", err)
	}
	if n := a.calls.Load(); n > scoreWorkers+1 {
		t.Errorf("%d calls after a failure", n)
	}
	check(5)

	// Later runs continue, and unrelated jobs are never sent.
	for range 3 {
		if err := run(&countingAsker{failAfter: 100}); err != nil {
			t.Fatal(err)
		}
	}
	check(10)
}
