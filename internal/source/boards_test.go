package source

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

func TestBoard(t *testing.T) {
	for page, want := range map[string]string{
		"https://job-boards.greenhouse.io/example":           "greenhouse:example",
		"https://boards.greenhouse.io/example/jobs/123":      "greenhouse:example",
		"https://jobs.lever.co/example/":                     "lever:example",
		"https://jobs.ashbyhq.com/example.com?utm_source=x":  "ashby:example.com",
		"http://jobs.lever.co/example":                       "",
		"https://jobs.lever.co/":                             "",
		"https://jobs.lever.co/..%2Fadmin":                   "",
		"https://jobs.lever.co/a%3Fmode=x":                   "",
		"https://www.linkedin.com/company/example":           "",
		"https://jobs.lever.co.evil.example/example":         "",
		"https://job-boards.greenhouse.io@evil.example/test": "",
	} {
		s, err := Board(page)
		if s.Name != want || (err != nil) != (want == "") {
			t.Errorf("Board(%q) = %q, %v; want %q", page, s.Name, err, want)
		}
	}
}

func TestParseBoards(t *testing.T) {
	posted := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		page, data string
		want       job.Job
	}{
		{"https://job-boards.greenhouse.io/example", `{"jobs":[
			{"id":1,"absolute_url":"https://example.com/1","title":"Office job","location":{"name":"Berlin"}},
			{"id":2,"absolute_url":"https://example.com/2","title":"Go Developer","company_name":"Example Ltd","location":{"name":"Remote, Kenya"},
			"first_published":"2026-01-01T22:04:05-05:00","content":"&lt;p&gt;Build &amp;amp; run&lt;/p&gt;"}]}`,
			job.Job{ExternalID: "2", URL: "https://example.com/2", Title: "Go Developer", Company: "Example Ltd",
				Location: "Remote, Kenya", Description: "Build & run", PostedAt: posted}},
		{"https://jobs.lever.co/example-labs", `[{"id":"a","text":"Office job","workplaceType":"hybrid"},
			{"id":"b","hostedUrl":"https://example.com/b","text":"Go Developer","workplaceType":"remote","country":"US","createdAt":1767323045000,
			"description":"<p>Intro</p>","additional":"","lists":[{"text":"Needs","content":"<li>Go</li>"}],
			"categories":{"location":"Austin"},"salaryRange":{"min":100000,"max":120000,"currency":"USD","interval":"per-year-salary"}}]`,
			job.Job{ExternalID: "b", URL: "https://example.com/b", Title: "Go Developer", Company: "Example Labs", Location: "United States",
				Salary: "USD 100000 - 120000 per year salary", Description: "Intro\nNeeds\n- Go", PostedAt: posted}},
		{"https://jobs.ashbyhq.com/example", `{"jobs":[{"id":"x","isListed":false,"isRemote":true},{"id":"y","isListed":true,"isRemote":true,"workplaceType":"Hybrid"},
			{"id":"z","jobUrl":"https://example.com/z","title":"Go Developer","isListed":true,"isRemote":true,"workplaceType":"Remote",
			"location":"London HQ","address":{"postalAddress":{"addressCountry":"United Kingdom"}},
			"secondaryLocations":[{"location":"Remote - EMEA","address":{"postalAddress":{"addressCountry":"Spain"}}}],
			"publishedAt":"2026-01-02T03:04:05.000+00:00","descriptionHtml":"<p>Build</p>","compensation":{"compensationTierSummary":"$1"}}]}`,
			job.Job{ExternalID: "z", URL: "https://example.com/z", Title: "Go Developer", Company: "Example",
				Location: "United Kingdom; Remote - EMEA", Salary: "$1", Description: "Build", PostedAt: posted}},
	}
	for _, tt := range tests {
		s, err := Board(tt.page)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Parse([]byte(tt.data))
		if err != nil || len(got) != 1 {
			t.Errorf("%s: %d jobs, %v; want 1", s.Name, len(got), err)
			continue
		}
		if got[0] != tt.want {
			t.Errorf("%s:\ngot  %+v\nwant %+v", s.Name, got[0], tt.want)
		}
		if _, err := s.Parse([]byte(`{"error":"changed"}`)); err == nil {
			t.Errorf("%s: a changed format was accepted", s.Name)
		}
	}
}

func TestBoardWithoutRemoteJobsIsNotAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{"jobs":[]}`)) }))
	defer server.Close()
	s, err := Board("https://job-boards.greenhouse.io/example")
	if err != nil {
		t.Fatal(err)
	}
	s.URL = server.URL
	if r := fetchOne(t.Context(), server.Client(), openStore(t), s); r.Err != nil {
		t.Errorf("error = %v", r.Err)
	}
}

func TestBoardsKeepOfficeJobsThatOfferRelocation(t *testing.T) {
	const want = "On-site: Berlin, Germany"
	for page, data := range map[string]string{
		"https://job-boards.greenhouse.io/example": `{"jobs":[{"id":1,"title":"Go Developer","location":{"name":"Berlin, Germany"},"content":"&lt;p&gt;We offer visa sponsorship&lt;/p&gt;"}]}`,
		"https://jobs.lever.co/example":            `[{"id":"a","text":"Go Developer","workplaceType":"hybrid","country":"DE","description":"<p>We offer visa sponsorship</p>","categories":{"location":"Berlin"}}]`,
		"https://jobs.ashbyhq.com/example": `{"jobs":[{"id":"y","title":"Go Developer","isListed":true,"isRemote":true,"workplaceType":"Hybrid","location":"Berlin",
			"address":{"postalAddress":{"addressCountry":"Germany"}},"descriptionHtml":"<p>We offer visa sponsorship</p>"}]}`,
	} {
		s, err := Board(page)
		if err != nil {
			t.Fatal(err)
		}
		jobs, err := s.Parse([]byte(data))
		if err != nil || len(jobs) != 1 || jobs[0].Location != want || !jobs[0].OnSite() {
			t.Errorf("%s: %+v, %v; want location %q", s.Name, jobs, err, want)
		}
	}
}
