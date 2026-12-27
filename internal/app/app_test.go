package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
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

type fakeAsker struct {
	calls     atomic.Int32
	failAfter int32
	answer    string
}

func (f *fakeAsker) Ask(_ context.Context, _ ai.Request, out any) (string, error) {
	if f.calls.Add(1) > f.failAfter {
		return "", errors.New("usage limit reached")
	}
	return "fake", json.Unmarshal([]byte(f.answer), out)
}

const goodScore = `{"score":80,"summary":"Good"}`

func testApp(t *testing.T, settings string, jobs ...job.Job) (*App, *fakeAsker) {
	t.Helper()
	dir := t.TempDir()
	paths := config.Paths{ConfigDir: dir, DataDir: dir}
	if err := os.WriteFile(paths.ConfigFile(), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	r := resume.Resume{Name: "Test Person", Experience: []resume.Experience{{Company: "Example Ltd", Title: "Developer", Bullets: []string{"Wrote Go"}}}}
	if _, err := resume.Save(paths.ResumeFile(), r); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.AddJobs(t.Context(), jobs); err != nil {
		t.Fatal(err)
	}
	fake := &fakeAsker{failAfter: 1000, answer: goodScore}
	return &App{DB: db, Paths: paths, NewAsker: func(config.Config) ai.Asker { return fake }}, fake
}

func testJob(id, title string) job.Job {
	return job.Job{Source: "x", ExternalID: id, Title: title, Description: "Write Go", URL: "https://example.com/" + id}
}

func TestScoreNew(t *testing.T) {
	jobs := []job.Job{testJob("other", "Accountant")}
	for i := range 10 {
		jobs = append(jobs, testJob(fmt.Sprint(i), "Go Developer"))
	}
	a, fake := testApp(t, `{"search":{"roles":["Go Developer"]},"ai":{"max_scores_per_run":4}}`, jobs...)
	run := func() (int, int, error) {
		return a.ScoreNew(t.Context(), func(job.Job, job.Score, int, int) {})
	}
	check := func(want int) {
		t.Helper()
		if scores, err := a.DB.Scores(t.Context()); err != nil || len(scores) != want {
			t.Fatalf("%d scores, %v; want %d", len(scores), err, want)
		}
	}

	// The limit is never exceeded.
	if done, waiting, err := run(); err != nil || done != 4 || waiting != 6 || fake.calls.Load() != 4 {
		t.Fatalf("done %d, waiting %d, calls %d, error %v", done, waiting, fake.calls.Load(), err)
	}
	check(4)

	// After a failure, finished work is kept and no new work starts.
	fake.failAfter = 5
	if done, _, err := run(); done != 1 || err == nil || !strings.Contains(err.Error(), "usage limit reached") {
		t.Fatalf("done %d, error %v", done, err)
	}
	if n := fake.calls.Load(); n > 4+scoreWorkers+1 {
		t.Errorf("%d calls in total after a failure", n)
	}
	check(5)

	// Later runs continue, and unrelated jobs are never sent.
	fake.failAfter = 1000
	for range 3 {
		if _, _, err := run(); err != nil {
			t.Fatal(err)
		}
	}
	check(10)
}

func TestDraftStatus(t *testing.T) {
	a, fake := testApp(t, `{}`, testJob("1", "Go Developer"))
	fake.answer = `{"summary":"Developer","cover_letter":"Dear hiring team,","experience":[{"ref":"E1","bullets":[]}]}`
	status := func(want job.Status) {
		t.Helper()
		if j, err := a.DB.Job(t.Context(), 1); err != nil || j.Status != want {
			t.Fatalf("status = %q, %v; want %q", j.Status, err, want)
		}
	}

	d, err := a.Draft(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	status(job.StatusDrafted)
	if err := a.DB.SetStatus(t.Context(), 1, job.StatusApproved, ""); err != nil {
		t.Fatal(err)
	}
	// Changed documents must be approved again.
	if err := a.EditDraft(t.Context(), 1, d.ID, d.Draft); err != nil {
		t.Fatal(err)
	}
	status(job.StatusDrafted)

	// The documents of a sent application can no longer change.
	for _, s := range []job.Status{job.StatusApproved, job.StatusApplied, job.StatusInterview} {
		if err := a.DB.SetStatus(t.Context(), 1, s, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Draft(t.Context(), 1); !errors.Is(err, ErrAlreadyApplied) {
		t.Errorf("Draft() error = %v", err)
	}
	if err := a.EditDraft(t.Context(), 1, d.ID, d.Draft); !errors.Is(err, ErrAlreadyApplied) {
		t.Errorf("EditDraft() error = %v", err)
	}
}

func TestRank(t *testing.T) {
	jobs := []job.Job{testJob("poor", "A"), testJob("unscored", "B"), testJob("possible", "C"), testJob("strong", "D")}
	a, _ := testApp(t, `{}`, jobs...)
	stored, err := a.DB.ListJobs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]int{"poor": 44, "possible": 45, "strong": 90}
	for _, j := range stored {
		if v, ok := values[j.ExternalID]; ok {
			if err := a.DB.SaveScore(t.Context(), j.ID, job.Score{Value: v}); err != nil {
				t.Fatal(err)
			}
		}
	}
	ranked, err := a.Rank(t.Context(), stored)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range ranked {
		got = append(got, r.ExternalID)
	}
	if want := "strong possible unscored poor"; strings.Join(got, " ") != want {
		t.Errorf("order = %v, want %s", got, want)
	}
}

func TestNewJobsKeepsRelocationJobs(t *testing.T) {
	helps, refuses := testJob("1", "Go Developer"), testJob("2", "Go Developer")
	helps.Location, helps.Description = "On-site: Berlin, Germany", "We offer visa sponsorship."
	refuses.Location, refuses.Description = "On-site: Berlin, Germany", "We cannot sponsor visas."
	a, _ := testApp(t, `{"search":{"country":"Kenya","relocate_to":["Europe"]}}`, helps, refuses)
	got, _, err := a.NewJobs(t.Context())
	if err != nil || len(got) != 1 || got[0].ExternalID != "1" {
		t.Errorf("NewJobs() = %+v, %v; want only the job that helps", got, err)
	}
}
