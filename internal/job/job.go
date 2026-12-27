// Package job defines the core job type shared by the rest of the program.
package job

import (
	"errors"
	"net/url"
	"time"
)

// Job is one posting from one source.
type Job struct {
	ID          int64  // set by the database
	Source      string // for example "remotive"
	ExternalID  string // the source's own ID for this posting
	URL         string // link to the original posting
	Title       string
	Company     string
	Location    string
	Salary      string // as written by the source
	Description string
	Relocation  bool      // set by the database, see OffersRelocation
	NoText      bool      // set by the database if there is no description
	PostedAt    time.Time // zero if the source does not say
	Status      Status    // set by the database for new jobs
	FirstSeenAt time.Time // set by the database

	// Written by the user while applying.
	Notes    string
	Contact  string // for example the recruiter
	FollowUp string // date such as 2026-01-31, or empty
}

const (
	// SourceManual marks jobs that the user added by hand.
	SourceManual = "manual"
	// SourceLinkedIn marks jobs from LinkedIn's alert emails, which do not
	// contain a description.
	SourceLinkedIn = "linkedin"
)

// Validate checks the fields every job needs. Job data comes from other
// websites, so it is not trusted.
func (j Job) Validate() error {
	var errs []error
	if j.Source == "" {
		errs = append(errs, errors.New("source is missing"))
	}
	if j.ExternalID == "" {
		errs = append(errs, errors.New("external ID is missing"))
	}
	if j.Title == "" {
		errs = append(errs, errors.New("title is missing"))
	}
	u, err := url.Parse(j.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		errs = append(errs, errors.New("URL must be a full web address"))
	}
	return errors.Join(errs...)
}
