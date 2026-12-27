package ai

import (
	"encoding/json"
	"os"
	"sync"
	"testing"

	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
)

const wantAgreement = 0.8 // the target in docs/QUALITY.md

// TestEvaluateScoring compares the real Claude with 34 jobs labeled by hand. It
// uses your Claude allowance, so it only runs when asked:
//
//	HIREGOPHER_EVAL=sonnet go test ./internal/ai -run Evaluate -v
func TestEvaluateScoring(t *testing.T) {
	model := os.Getenv("HIREGOPHER_EVAL")
	if model == "" {
		t.Skip("set HIREGOPHER_EVAL to a model name to run")
	}
	data, err := os.ReadFile("testdata/eval.json")
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Resume resume.Resume
		Search job.Search
		Jobs   []struct {
			Want, Title, Location, Salary, Description string
			RelocateTo                                 []string `json:"relocate_to"`
		}
	}
	if err := json.Unmarshal(data, &set); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	limit := make(chan struct{}, 5)
	agreed := 0
	for _, c := range set.Jobs {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			j := job.Job{Title: c.Title, Company: "Example Ltd", Location: c.Location, Salary: c.Salary, Description: c.Description}
			search := set.Search
			search.RelocateTo = c.RelocateTo
			score, err := Score(t.Context(), Claude{Program: "claude", Model: model}, set.Resume, search, j)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("%s: %v", c.Title, err)
				return
			}
			got := score.Verdict()
			if got == c.Want {
				agreed++
			}
			// A good job called poor, or the reverse, is a serious mistake.
			if (got == "strong" && c.Want == "poor") || (got == "poor" && c.Want == "strong") {
				t.Errorf("serious mistake: %s", c.Title)
			}
			t.Logf("%-5v want %-8s got %3d %-8s %s | %s | %s", got == c.Want, c.Want, score.Value, got, c.Title, score.Model, score.Summary)
		})
	}
	wg.Wait()
	agreement := float64(agreed) / float64(len(set.Jobs))
	t.Logf("%s: agreement %d of %d (%.0f%%)", ScorePromptVersion, agreed, len(set.Jobs), agreement*100)
	if agreement < wantAgreement {
		t.Errorf("agreement is below %.0f%%", wantAgreement*100)
	}
}
