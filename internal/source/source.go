// Package source collects jobs from public job feeds. The rules for each feed
// are recorded in docs/SOURCES.md.
package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

const (
	requestTimeout  = 30 * time.Second
	maxResponseSize = 20 << 20 // 20 MiB
	maxAtOnce       = 4        // requests at the same time
	userAgent       = "personal-job-reader/1.0"
)

// Source is one place to get jobs from.
type Source struct {
	Name     string        // stored with each job
	URL      string        // address of the feed
	Interval time.Duration // shortest time between requests
	Parse    func([]byte) ([]job.Job, error)

	// MayBeEmpty is set for sources that can have no remote jobs. For the
	// others, an empty result means that something is wrong.
	MayBeEmpty bool
}

// Feeds returns the job sites that list jobs from many companies.
func Feeds() []Source {
	return []Source{remotive, remoteOK, weWorkRemotely}
}

// Store is what FetchAll needs from the database.
type Store interface {
	ClaimFetch(ctx context.Context, source string, interval time.Duration) (ok bool, next time.Time, err error)
	ReleaseFetch(ctx context.Context, source string) error
	AddJobs(ctx context.Context, jobs []job.Job) (added int, err error)
}

// Result describes what happened with one source.
type Result struct {
	Source  string
	Found   int       // usable jobs in the feed
	Added   int       // jobs that were not stored before
	Invalid int       // postings without a title, ID or safe link
	WaitTil time.Time // set if the source was contacted too recently
	Err     error
}

// FetchAll fetches several sources at the same time. Each has its own result, so
// one failure does not affect the others.
func FetchAll(ctx context.Context, client *http.Client, db Store, sources []Source) []Result {
	results := make([]Result, len(sources))
	var wg sync.WaitGroup
	slots := make(chan struct{}, maxAtOnce)
	for i, s := range sources {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i] = fetchOne(ctx, client, db, s)
		})
	}
	wg.Wait()
	return results
}

func fetchOne(ctx context.Context, client *http.Client, db Store, s Source) Result {
	r := Result{Source: s.Name}
	ok, next, err := db.ClaimFetch(ctx, s.Name, s.Interval)
	if err != nil {
		r.Err = err
		return r
	}
	if !ok {
		r.WaitTil = next
		return r
	}

	body, err := download(ctx, client, s.URL)
	if err != nil {
		if neverConnected(err) {
			err = errors.Join(err, db.ReleaseFetch(ctx, s.Name))
		}
		r.Err = err
		return r
	}
	found, err := s.Parse(body)
	if err != nil {
		r.Err = fmt.Errorf("read feed: %w", err)
		return r
	}

	var valid []job.Job
	for _, j := range found {
		j.Source = s.Name
		if j.Validate() != nil {
			r.Invalid++
			continue
		}
		valid = append(valid, j)
	}
	r.Found = len(valid)
	if r.Found == 0 && s.MayBeEmpty && r.Invalid == 0 {
		return r
	}
	if r.Found == 0 {
		r.Err = errors.New("no usable jobs in the feed; its format may have changed")
		return r
	}
	r.Added, r.Err = db.AddJobs(ctx, valid)
	return r
}

func download(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server answered %s", resp.Status)
	}
	// Read one byte past the limit to notice a response that is too large.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponseSize {
		return nil, errors.New("response is too large")
	}
	return body, nil
}

// neverConnected reports whether a request failed before reaching the server.
func neverConnected(err error) bool {
	var dns *net.DNSError
	var op *net.OpError
	return errors.As(err, &dns) || (errors.As(err, &op) && op.Op == "dial")
}
