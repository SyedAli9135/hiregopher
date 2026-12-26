package job

import "testing"

func TestStatusMoves(t *testing.T) {
	for _, s := range []Status{StatusNew, StatusDrafted, StatusApproved, StatusApplied, StatusInterview, StatusOffer, StatusRejected, StatusSkipped} {
		if len(s.Moves()) == 0 {
			t.Errorf("a job can never leave %q", s)
		}
	}
	if StatusNew.CanMoveTo(StatusApproved) {
		t.Error("documents can be approved before they exist")
	}
	if StatusNew.CanMoveTo(StatusOffer) || StatusSkipped.CanMoveTo(StatusApplied) {
		t.Error("a job can jump over important steps")
	}
}
