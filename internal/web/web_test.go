package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/ai"
	"github.com/SyedAli9135/hiregopher/internal/app"
	"github.com/SyedAli9135/hiregopher/internal/config"
	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/linkedin"
	"github.com/SyedAli9135/hiregopher/internal/resume"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

const testDraft = `{"summary":"Developer","cover_letter":"Dear hiring team,\n\nI worked at Google.","skills":["Go"],
	"experience":[{"ref":"E1","bullets":[{"source":"E1.1","text":"Wrote services in Go"}]}],"gaps":["Kubernetes"]}`

type fakeAsker struct{}

func (fakeAsker) Ask(_ context.Context, r ai.Request, out any) (string, error) {
	answer := `{"score":81,"summary":"Good fit"}`
	if strings.Contains(r.Schema, "cover_letter") {
		answer = testDraft
	}
	if strings.Contains(r.Schema, "headline") {
		answer = `{"headline":"Go Developer","about":"I led a team at Google.","experience":[{"ref":"E1","text":"Wrote Go"},{"ref":"E9","text":"Invented"}],"skills":["Go","Rust"]}`
	}
	if strings.Contains(r.Schema, "warning") {
		answer = `{"text":"Hi, <b>I write Go</b>.","warning":"Asks for money"}`
	}
	return "fake", json.Unmarshal([]byte(answer), out)
}

type client struct {
	t     testing.TB
	h     http.Handler
	s     *server
	store *store.Store
}

func newClient(t testing.TB, jobs ...job.Job) *client {
	t.Helper()
	dir := t.TempDir()
	paths := config.Paths{ConfigDir: dir, DataDir: dir}
	if err := os.WriteFile(paths.ConfigFile(), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	master := resume.Resume{Name: "Test Person", Email: "test@example.com", Skills: []string{"Go"},
		Experience: []resume.Experience{{Company: "Example Ltd", Title: "Developer", Start: "2024", End: "Present", Bullets: []string{"Wrote Go"}}}}
	if _, err := resume.Save(paths.ResumeFile(), master); err != nil {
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
	a := &app.App{DB: db, Paths: paths, NewAsker: func(config.Config) ai.Asker { return fakeAsker{} }}
	s := &server{app: a, log: slog.New(slog.NewTextHandler(io.Discard, nil)), tasks: &tasks{ctx: context.Background()}}
	return &client{t: t, h: s.handler(), s: s, store: db}
}

func (c *client) send(r *http.Request) *httptest.ResponseRecorder {
	r.Host = "127.0.0.1:8787"
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}

func (c *client) get(path string) string {
	c.t.Helper()
	w := c.send(httptest.NewRequest("GET", path, nil))
	if w.Code != http.StatusOK {
		c.t.Fatalf("GET %s = %d: %s", path, w.Code, w.Body)
	}
	return w.Body.String()
}

func (c *client) post(path string, form url.Values, want int) string {
	c.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := c.send(r)
	c.s.tasks.wait()
	if w.Code != want {
		c.t.Fatalf("POST %s = %d, want %d: %s", path, w.Code, want, w.Body)
	}
	return w.Body.String()
}

func contains(t *testing.T, page string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(page, part) {
			t.Errorf("page does not contain %q", part)
		}
	}
}

func testJob(id string) job.Job {
	return job.Job{Source: "remotive", ExternalID: id, URL: "https://example.com/" + id, Title: "Go Developer " + id, Company: "Example " + id,
		Description: `<script>alert(1)</script> Build services`}
}

// This is the "done when" test for milestone 3: a job goes from new to applied
// without the terminal.
func TestFromNewToApplied(t *testing.T) {
	c := newClient(t, testJob("1"))
	contains(t, c.get("/"), "Go Developer 1", "Not scored")

	c.post("/score", nil, http.StatusSeeOther)
	contains(t, c.get("/"), "<b>81</b> strong", "Scored 1 jobs")

	c.post("/jobs/1/draft", nil, http.StatusSeeOther)
	// The false claim is flagged, and the gap is shown.
	contains(t, c.get("/jobs/1/draft"), "<mark>Google</mark>", "Kubernetes", "Wrote Go", "Approve documents")

	form := url.Values{"draft_id": {"1"}, "cover_letter": {"Dear hiring team,\r\n\r\nI write Go."}, "summary": {"Developer"},
		"E1.0": {"Wrote services in Go"}, "skills": {"Go"}}
	c.post("/jobs/1/draft/save", form, http.StatusSeeOther)
	contains(t, c.get("/jobs/1/draft?saved"), "Your changes are saved", "No unsupported claims")

	c.post("/jobs/1/status", url.Values{"to": {"approved"}}, http.StatusSeeOther)
	contains(t, c.get("/jobs/1/resume"), "Test Person", "test@example.com", "Developer, Example Ltd", "Wrote services in Go")
	contains(t, c.get("/jobs/1/letter"), "I write Go.", "Kind regards")

	c.post("/jobs/1/status", url.Values{"to": {"applied"}}, http.StatusSeeOther)
	contains(t, c.get("/?tab=applied"), "Go Developer 1")
	j, err := c.store.Job(t.Context(), 1)
	if err != nil || j.FollowUp != time.Now().AddDate(0, 0, 7).Format(time.DateOnly) {
		t.Errorf("follow-up = %q, %v; want one week from now", j.FollowUp, err)
	}

	// The documents of a sent application cannot change.
	c.post("/jobs/1/draft/save", form, http.StatusConflict)

	c.post("/jobs/1/tracking", url.Values{"follow_up": {"2020-01-01"}, "contact": {"Sam"}, "notes": {"Called"}}, http.StatusSeeOther)
	contains(t, c.get("/"), "Time to follow up")
	contains(t, c.get("/jobs/1"), "Sam", "Called", "approved", "applied")
}

func TestSkipManualJobAndBadInput(t *testing.T) {
	c := newClient(t, testJob("1"))
	c.post("/jobs/1/status", url.Values{"to": {"skipped"}, "detail": {"Too senior"}}, http.StatusSeeOther)
	contains(t, c.get("/?tab=closed"), "Go Developer 1")
	contains(t, c.get("/jobs/1"), "Too senior")

	manual := url.Values{"url": {"https://example.com/linkedin"}, "title": {"My find"}, "description": {"Text"}}
	c.post("/jobs", manual, http.StatusSeeOther)
	c.post("/jobs", manual, http.StatusSeeOther) // sent twice by mistake
	if n, err := c.store.CountJobs(t.Context()); err != nil || n != 2 {
		t.Errorf("%d jobs, %v; want 2", n, err)
	}
	contains(t, c.get("/?q=my+FIND"), "My find")

	page := c.post("/jobs", url.Values{"url": {"javascript:alert(1)"}, "title": {"Bad"}, "description": {"Keep this"}}, http.StatusBadRequest)
	contains(t, page, "Keep this") // the user's text is not lost

	c.post("/jobs/2/status", url.Values{"to": {"offer"}}, http.StatusConflict)
	c.post("/jobs/2/status", url.Values{"to": {"drafted"}}, http.StatusNotFound) // there is no draft
	c.post("/jobs/2/tracking", url.Values{"follow_up": {"soon"}}, http.StatusBadRequest)
	c.post("/jobs/99/status", url.Values{"to": {"skipped"}}, http.StatusNotFound)
	c.post("/jobs/abc/score", nil, http.StatusNotFound)
}

func TestOldOrUnsupportedEditsAreRejected(t *testing.T) {
	c := newClient(t, testJob("1"))
	c.post("/jobs/1/draft", nil, http.StatusSeeOther)
	c.post("/jobs/1/draft", nil, http.StatusSeeOther) // version 2
	contains(t, c.post("/jobs/1/draft/save", url.Values{"draft_id": {"1"}}, http.StatusBadRequest), "newer version")
	contains(t, c.post("/jobs/1/draft/save", url.Values{"draft_id": {"2"}, "skills": {"Go, Rust"}}, http.StatusBadRequest), "Rust")
}

func TestProgress(t *testing.T) {
	c := newClient(t, testJob("1"))
	finish := make(chan struct{})
	err := c.s.tasks.start("Working hard", "/jobs/1", func(context.Context, func(string)) (string, error) {
		<-finish
		return "All done", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	contains(t, c.get("/progress"), "Working hard", `http-equiv="refresh"`)
	// The user may be typing notes here, so this page must not reload.
	if strings.Contains(c.get("/jobs/1"), `http-equiv="refresh"`) {
		t.Error("the job page reloads itself")
	}
	r := httptest.NewRequest("POST", "/score", nil)
	if w := c.send(r); w.Code != http.StatusBadRequest {
		t.Errorf("a second task = %d, want 400", w.Code)
	}
	close(finish)
	c.s.tasks.wait()

	if w := c.send(httptest.NewRequest("GET", "/progress", nil)); w.Header().Get("Location") != "/jobs/1" {
		t.Errorf("finished task leads to %q", w.Header().Get("Location"))
	}
	contains(t, c.get("/jobs/1"), "All done")
	if strings.Contains(c.get("/jobs/1"), "All done") {
		t.Error("the message is shown again")
	}
}

func TestExportAndDelete(t *testing.T) {
	c := newClient(t, testJob("1"), testJob("2"))
	c.post("/jobs/1/draft", nil, http.StatusSeeOther)
	c.post("/jobs/1/tracking", url.Values{"notes": {"Private note"}}, http.StatusSeeOther)

	var export struct {
		Resume resume.Resume
		Jobs   []store.ExportedJob
	}
	if err := json.Unmarshal([]byte(c.get("/data/export")), &export); err != nil {
		t.Fatal(err)
	}
	if export.Resume.Name != "Test Person" || len(export.Jobs) != 2 {
		t.Fatalf("export = %+v", export)
	}
	for _, j := range export.Jobs {
		if j.ID == 1 && (j.Notes != "Private note" || len(j.Drafts) != 1 || len(j.History) != 1 || j.Description == "") {
			t.Errorf("incomplete job: %+v", j)
		}
	}

	c.post("/jobs/2/delete", nil, http.StatusBadRequest) // not confirmed
	c.post("/data/delete", url.Values{"word": {"delete"}}, http.StatusBadRequest)
	if n, _ := c.store.CountJobs(t.Context()); n != 2 {
		t.Fatalf("%d jobs left without a confirmation, want 2", n)
	}
	c.post("/jobs/2/delete", url.Values{"sure": {"yes"}}, http.StatusSeeOther)
	if n, _ := c.store.CountJobs(t.Context()); n != 1 {
		t.Fatalf("%d jobs left, want 1", n)
	}

	master, err := c.s.app.Resume()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resume.Save(c.s.app.Paths.ResumeFile(), master); err != nil { // creates an older version
		t.Fatal(err)
	}
	c.post("/data/delete", url.Values{"word": {deleteWord}}, http.StatusSeeOther)
	files, err := filepath.Glob(filepath.Join(c.s.app.Paths.DataDir, "resume*"))
	if n, _ := c.store.CountJobs(t.Context()); n != 0 || err != nil || len(files) != 0 {
		t.Errorf("%d jobs and files %v are left, %v", n, files, err)
	}
	db, err := os.ReadFile(filepath.Join(c.s.app.Paths.DataDir, "test.db"))
	if err != nil || strings.Contains(string(db), "Private note") {
		t.Errorf("deleted text is still in the database file, %v", err)
	}
	contains(t, c.get("/"), "No new jobs")
}

func TestProtection(t *testing.T) {
	c := newClient(t, testJob("1"))
	page := c.get("/jobs/1")
	if strings.Contains(page, "<script>") {
		t.Error("text from a job post was not escaped")
	}

	// Another website must not be able to act for the user.
	r := httptest.NewRequest("POST", "/jobs/1/status", strings.NewReader("to=skipped"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("Origin", "https://evil.example")
	if w := c.send(r); w.Code != http.StatusForbidden {
		t.Errorf("cross-site request = %d, want 403", w.Code)
	}
	if j, _ := c.store.Job(t.Context(), 1); j.Status != job.StatusNew {
		t.Error("another website changed a job")
	}

	r = httptest.NewRequest("GET", "/", nil)
	r.Host = "evil.example:8787"
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("unknown host = %d, want 403", w.Code)
	}
	if csp := c.send(httptest.NewRequest("GET", "/", nil)).Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("policy = %q", csp)
	}
}

func TestServeStops(t *testing.T) {
	c := newClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	err := Serve(ctx, c.s.app, c.s.log, 0, func(url string) {
		resp, err := http.Get(url)
		if err != nil {
			t.Error(err)
		} else {
			resp.Body.Close()
		}
		cancel()
	})
	if err != nil {
		t.Errorf("Serve() = %v", err)
	}
}

// The target in docs/QUALITY.md is 300 ms with 10,000 jobs.
func BenchmarkListWith10000Jobs(b *testing.B) {
	jobs := make([]job.Job, 10_000)
	for i := range jobs {
		jobs[i] = testJob(fmt.Sprint(i))
		jobs[i].Description = strings.Repeat("Build services in Go. ", 250)
	}
	c := newClient(b, jobs...)
	for b.Loop() {
		c.get("/")
	}
}

func TestLinkedInReview(t *testing.T) {
	c := newClient(t)
	contains(t, c.get("/linkedin"), "Import your profile")
	if err := linkedin.Save(c.s.app.Paths.LinkedInFile(), linkedin.Profile{Text: "<i>Current</i> profile"}); err != nil {
		t.Fatal(err)
	}
	c.post("/linkedin/review", nil, http.StatusSeeOther)
	page := c.get("/linkedin")
	contains(t, page, "Go Developer", "Developer, Example Ltd", "Check these claims", "Google", "&lt;i&gt;Current")
	for _, invented := range []string{"Invented", "Rust"} { // not in the master resume
		if strings.Contains(page, invented) {
			t.Errorf("page shows %q", invented)
		}
	}
	c.post("/data/delete", url.Values{"word": {deleteWord}}, http.StatusSeeOther)
	contains(t, c.get("/linkedin"), "Import your profile")
}

func TestMessages(t *testing.T) {
	c := newClient(t, testJob("1"))
	c.post("/jobs/1/message", url.Values{"kind": {"reply"}}, http.StatusBadRequest) // nothing to answer
	c.post("/jobs/1/message", url.Values{"kind": {"other"}}, http.StatusBadRequest)
	c.post("/jobs/1/message", url.Values{"kind": {"reply"}, "received": {"Secret text"}}, http.StatusSeeOther)
	page := c.get("/jobs/1")
	contains(t, page, "Hi, &lt;b&gt;I write Go", "Asks for money")
	if strings.Contains(page, "Secret text") {
		t.Error("the received message was kept")
	}
}

func TestJobWithoutDescription(t *testing.T) {
	j := testJob("1")
	j.Description = ""
	c := newClient(t, j)
	contains(t, c.get("/"), "needs a description")
	contains(t, c.get("/jobs/1"), "paste its text here")
	c.post("/jobs/1/description", url.Values{"description": {" "}}, http.StatusBadRequest)
	c.post("/jobs/1/description", url.Values{"description": {"<b>Write Go</b>"}}, http.StatusSeeOther)
	contains(t, c.get("/jobs/1"), "&lt;b&gt;Write Go")
}
