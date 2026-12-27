package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
)

func openTest(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func testJob(id string) job.Job {
	return job.Job{
		Source: "example", ExternalID: id, URL: "https://example.com/jobs/" + id,
		Title: "Go Developer", Company: "Example Ltd", Location: "Worldwide",
		Salary: "$1", Description: "Build things.",
		PostedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
}

func checkCount(t *testing.T, s *Store, want int) {
	t.Helper()
	got, err := s.CountJobs(t.Context())
	if err != nil || got != want {
		t.Fatalf("CountJobs() = %d, %v; want %d", got, err, want)
	}
}

func TestJobsAreSavedOnceAndSurviveReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a folder?with#odd%20characters.db")
	s := openTest(t, path)
	first := testJob("1")
	undated := testJob("2")
	undated.PostedAt = time.Time{}

	// The same job twice in one batch must also be saved only once.
	if n, err := s.AddJobs(t.Context(), []job.Job{first, undated, first}); err != nil || n != 2 {
		t.Fatalf("first AddJobs() = %d, %v; want 2", n, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database is not at the requested path: %v", err)
	}

	s = openTest(t, path)
	changed := first
	changed.Title = "Changed"
	if n, err := s.AddJobs(t.Context(), []job.Job{changed, undated}); err != nil || n != 0 {
		t.Fatalf("second AddJobs() = %d, %v; want 0", n, err)
	}

	got, err := s.ListJobs(t.Context())
	if err != nil || len(got) != 2 {
		t.Fatalf("ListJobs() = %d jobs, %v; want 2", len(got), err)
	}
	if !got[0].PostedAt.IsZero() {
		t.Errorf("unknown posting date became %v", got[0].PostedAt)
	}
	saved := got[1]
	if saved.ID == 0 || saved.FirstSeenAt.IsZero() || saved.Status != job.StatusNew {
		t.Errorf("database fields are not set: %+v", saved)
	}
	if saved, err = s.Job(t.Context(), saved.ID); err != nil {
		t.Fatal(err)
	}
	saved.ID, saved.FirstSeenAt, saved.Status = 0, time.Time{}, ""
	if saved != first {
		t.Errorf("saved job = %+v, want %+v", saved, first)
	}
}

func TestAddJobsSavesAllOrNothing(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "test.db"))
	bad := testJob("2")
	bad.URL = "javascript:alert(1)"
	if _, err := s.AddJobs(t.Context(), []job.Job{testJob("1"), bad}); err == nil {
		t.Fatal("invalid job accepted")
	}
	checkCount(t, s, 0)
}

func TestDatabaseFileIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	openTest(t, path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("permissions = %o, want 600", mode)
	}
}

// Two copies of the program may start together, such as the dashboard and a
// scheduled fetch.
func TestConcurrentUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			s, err := Open(context.Background(), path)
			if err != nil {
				t.Error(err)
				return
			}
			defer s.Close()
			jobs := []job.Job{testJob("shared"), testJob(fmt.Sprint(i))}
			if _, err := s.AddJobs(context.Background(), jobs); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	checkCount(t, openTest(t, path), 9)
}

func TestFailedMigrationChangesNothing(t *testing.T) {
	db, err := sql.Open("sqlite", dataSource(filepath.Join(t.TempDir(), "test.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files := fstest.MapFS{"migrations/0001_first.sql": {Data: []byte("CREATE TABLE first (id INTEGER);")}}
	if err := migrate(t.Context(), db, files); err != nil {
		t.Fatal(err)
	}

	files["migrations/0002_good.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE extra (id INTEGER);")}
	files["migrations/0003_bad.sql"] = &fstest.MapFile{Data: []byte("NOT SQL;")}
	if err := migrate(t.Context(), db, files); err == nil || !strings.Contains(err.Error(), "0003_bad.sql") {
		t.Fatalf("error = %v, want it to name the broken file", err)
	}
	var version, tables int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name = 'extra'").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if version != 1 || tables != 0 {
		t.Errorf("version = %d, extra tables = %d; want 1 and 0", version, tables)
	}
}

func TestDrafts(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "test.db"))
	if _, err := s.AddJobs(t.Context(), []job.Job{testJob("1")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LatestDraft(t.Context(), 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
	for _, text := range []string{"old", "new"} {
		if _, err := s.AddDraft(t.Context(), SavedDraft{JobID: 1, Draft: resume.Draft{Summary: text}, Model: "m", PromptVersion: "v"}); err != nil {
			t.Fatal(err)
		}
	}
	d, err := s.LatestDraft(t.Context(), 1)
	if err != nil || d.Draft.Summary != "new" || d.JobID != 1 || d.Model != "m" {
		t.Fatalf("LatestDraft() = %+v, %v", d, err)
	}
	d.Draft.Summary = "edited"
	if err := s.UpdateDraft(t.Context(), d.ID, d.Draft); err != nil {
		t.Fatal(err)
	}
	if d, err := s.LatestDraft(t.Context(), 1); err != nil || d.Draft.Summary != "edited" {
		t.Errorf("after editing: %+v, %v", d, err)
	}
	if err := s.UpdateDraft(t.Context(), 99, resume.Draft{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestScoresAreReplaced(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "test.db"))
	if _, err := s.AddJobs(t.Context(), []job.Job{testJob("1")}); err != nil {
		t.Fatal(err)
	}
	want := job.Score{Value: 60, Summary: "New", Gaps: []string{"Kubernetes"}, Model: "m", PromptVersion: "v2"}
	for _, score := range []job.Score{{Value: 10, Summary: "Old"}, want} {
		if err := s.SaveScore(t.Context(), 1, score); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Scores(t.Context())
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[1], want) {
		t.Errorf("Scores() = %+v, %v", got, err)
	}
	if err := s.SaveScore(t.Context(), 99, want); err == nil {
		t.Error("saved a score for a job that does not exist")
	}
}

func TestNewerDatabaseIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s := openTest(t, path)
	if _, err := s.db.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(t.Context(), path); err == nil {
		other.Close()
		t.Error("a database from a newer version should be rejected")
	}
}

func TestRelocationIsFilledForOlderJobs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	j := job.Job{Source: "x", ExternalID: "1", Title: "Go Developer", URL: "https://example.com/1", Description: "We offer visa sponsorship."}
	if _, err := s.AddJobs(t.Context(), []job.Job{j}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE jobs SET relocation = NULL"); err != nil { // as saved by an older version
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if jobs, err := s.ListJobs(t.Context()); err != nil || len(jobs) != 1 || !jobs[0].Relocation {
		t.Errorf("ListJobs() = %+v, %v; want relocation to be true", jobs, err)
	}
}
