package job

import "slices"

// Status is a job's place in the application process.
type Status string

// The normal path is new, drafted, approved, applied, interview, offer.
const (
	StatusNew       Status = "new"
	StatusDrafted   Status = "drafted"
	StatusApproved  Status = "approved" // documents are ready, but not sent
	StatusApplied   Status = "applied"  // the user has sent the application
	StatusInterview Status = "interview"
	StatusOffer     Status = "offer"
	StatusRejected  Status = "rejected"
	StatusSkipped   Status = "skipped"
)

// moves lists where a job can go from each status. Most steps can be undone,
// because everyone presses the wrong button sometimes.
var moves = map[Status][]Status{
	StatusNew:       {StatusDrafted, StatusApplied, StatusSkipped},
	StatusDrafted:   {StatusApproved, StatusSkipped},
	StatusApproved:  {StatusApplied, StatusDrafted, StatusSkipped},
	StatusApplied:   {StatusInterview, StatusOffer, StatusRejected, StatusApproved},
	StatusInterview: {StatusOffer, StatusRejected, StatusApplied},
	StatusOffer:     {StatusRejected, StatusInterview},
	StatusRejected:  {StatusApplied},
	StatusSkipped:   {StatusNew},
}

// CanMoveTo reports whether a job may change from s to next.
func (s Status) CanMoveTo(next Status) bool { return slices.Contains(moves[s], next) }

// Moves returns the possible next statuses.
func (s Status) Moves() []Status { return moves[s] }
