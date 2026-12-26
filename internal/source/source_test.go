package source

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

// The samples copy the structure of the real feeds, with invented content.
func TestParsers(t *testing.T) {
	posted := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name  string
		parse func([]byte) ([]job.Job, error)
		data  string
		want  job.Job
	}{
		{"remotive", parseRemotive,
			`{"0-legal-notice":"x","jobs":[{"id":7,"url":"https://example.com/7","title":"Go Developer ","company_name":"Example Ltd",
			"candidate_required_location":"Worldwide","salary":"$1","publication_date":"2026-01-02T03:04:05","description":"<p>Build &amp; run</p>"}]}`,
			job.Job{ExternalID: "7", URL: "https://example.com/7", Title: "Go Developer", Company: "Example Ltd",
				Location: "Worldwide", Salary: "$1", Description: "Build & run", PostedAt: posted}},
		{"remoteok", parseRemoteOK,
			`[{"legal":"notice"},{"id":"8","url":"https://example.com/8","position":"Go Developer","company":"Example Ltd","location":"Asia",
			"epoch":1767323045,"salary_min":10,"salary_max":20,"description":"You\u00e2\u0080\u0099ll build"}]`,
			job.Job{ExternalID: "8", URL: "https://example.com/8", Title: "Go Developer", Company: "Example Ltd",
				Location: "Asia", Salary: "$10 - $20", Description: "You’ll build", PostedAt: posted}},
		{"weworkremotely", parseWeWorkRemotely,
			`<rss><channel><title>Feed</title><item><title>Example Ltd: Lead: Go</title><region>Anywhere in the World</region>
			<description>&lt;p&gt;Build&lt;/p&gt;</description><pubDate>Fri, 02 Jan 2026 03:04:05 +0000</pubDate>
			<guid>https://example.com/9</guid></item></channel></rss>`,
			job.Job{ExternalID: "https://example.com/9", URL: "https://example.com/9", Title: "Lead: Go", Company: "Example Ltd",
				Location: "Anywhere in the World", Description: "Build", PostedAt: posted}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.parse([]byte(tt.data))
			if err != nil || len(got) != 1 {
				t.Fatalf("got %d jobs, %v; want 1", len(got), err)
			}
			if got[0] != tt.want {
				t.Errorf("got  %+v\nwant %+v", got[0], tt.want)
			}
			if _, err := tt.parse([]byte("not a feed <")); err == nil {
				t.Error("broken data accepted")
			}
		})
	}
}

func TestText(t *testing.T) {
	got := htmlToText("<h2>Role</h2><ul><li>Write <b>Go</b></li><li></li></ul><script>bad()</script><style>x</style>a<br>b\x1b[31m\u200b")
	if want := "Role\n- Write Go\na\nb[31m"; got != want {
		t.Errorf("htmlToText = %q, want %q", got, want)
	}
	for in, want := range map[string]string{
		"café":                   "café",
		"plain":                  "plain",
		"caf\u00c3\u00a9 … déjà": "café … déjà",
	} {
		if got := fixEncoding(in); got != want {
			t.Errorf("fixEncoding(%q) = %q, want %q", in, got, want)
		}
	}
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestFetchAll(t *testing.T) {
	var requests atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/good", func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Write([]byte(`{"jobs":[{"id":1,"url":"https://example.com/1","title":"Go"},{"id":2,"url":"javascript:x","title":"Bad link"}]}`))
	})
	mux.HandleFunc("/empty", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) })
	server := httptest.NewServer(mux)
	defer server.Close()

	sources := []Source{
		{Name: "good", URL: server.URL + "/good", Interval: time.Hour, Parse: parseRemotive},
		{Name: "missing", URL: server.URL + "/missing", Interval: time.Hour, Parse: parseRemotive},
		{Name: "empty", URL: server.URL + "/empty", Interval: time.Hour, Parse: parseRemotive},
	}
	db := openStore(t)
	r := FetchAll(t.Context(), server.Client(), db, sources)
	if r[0].Err != nil || r[0].Added != 1 || r[0].Invalid != 1 {
		t.Errorf("good source = %+v", r[0])
	}
	if r[1].Err == nil || !strings.Contains(r[1].Err.Error(), "404") {
		t.Errorf("missing source error = %v", r[1].Err)
	}
	if r[2].Err == nil {
		t.Error("an empty feed should be reported")
	}

	// A second run must respect the interval.
	again := FetchAll(t.Context(), server.Client(), db, sources)
	if again[0].WaitTil.IsZero() || requests.Load() != 1 {
		t.Errorf("second run = %+v with %d requests; want it to wait", again[0], requests.Load())
	}
}

func TestOfflineFetchCanBeRetried(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	s := Source{Name: "offline", URL: server.URL, Interval: time.Hour, Parse: parseRemotive}
	server.Close() // nothing listens here any more

	db := openStore(t)
	for range 2 {
		r := FetchAll(t.Context(), http.DefaultClient, db, []Source{s})[0]
		if r.Err == nil || !r.WaitTil.IsZero() {
			t.Fatalf("result = %+v; want a connection error each time", r)
		}
	}
}
