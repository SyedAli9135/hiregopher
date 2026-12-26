package resume

import (
	"slices"
	"strings"
	"testing"
)

var master = Resume{
	Name: "Test Person", Summary: "Backend developer with three years of experience.",
	Experience: []Experience{
		{Company: "Example Payments", Title: "Backend Developer", Start: "Feb 2024", End: "Present",
			Bullets: []string{"Built REST APIs in Go", "Tuned PostgreSQL queries, cutting report time from 40 to 6 seconds"}},
		{Company: "Sample Logistics", Title: "Junior Developer", Start: "Jan 2023", End: "Jan 2024",
			Bullets: []string{"Wrote Python scripts"}},
	},
	Projects:  []Project{{Name: "Queueling", Bullets: []string{"Job queue in Go using Redis"}}},
	Education: []Education{{School: "Example University", Degree: "BSc Computer Science", Start: "2018", End: "2022"}},
	Skills:    []string{"Go", "PostgreSQL", "Python"},
}

var posting = Posting{Title: "Senior Go Engineer", Company: "Hooli",
	Description: "What You Will Do\nYou will run services on Kubernetes and Kafka. We value kindness."}

func goodDraft() Draft {
	return Draft{
		Summary:     "Backend developer with 3 years of experience in Go.",
		Experience:  []Section{{Ref: "E1", Bullets: []Bullet{{"E1.2", "Cut report time from 40 to 6 seconds by tuning PostgreSQL"}}}, {Ref: "E2"}},
		Projects:    []Section{{Ref: "P1", Bullets: []Bullet{{"P1.1", "Built a job queue in Go and Redis"}}}},
		Skills:      []string{"Go", "PostgreSQL"},
		CoverLetter: "Dear hiring team,\n\nI'm applying for the Senior Go Engineer role at Hooli. At Example Payments I build REST APIs. Kindness matters to me.",
	}
}

func TestHonestDraftHasNoWarnings(t *testing.T) {
	d := goodDraft()
	if notes := d.Repair(master); len(notes) > 0 {
		t.Errorf("notes = %q", notes)
	}
	if w := d.Check(master, posting); len(w) > 0 {
		t.Errorf("warnings = %+v", w)
	}
}

func TestEmployerFactsAreNotClaims(t *testing.T) {
	d := goodDraft()
	d.CoverLetter = "Your services run on Kubernetes and Kafka."
	d.Answers = []Answer{{"Rate?", "TODO: add your hourly rate in EUR"}}
	if w := d.Check(master, posting); len(w) > 0 {
		t.Errorf("warnings = %+v", w)
	}
	d.CoverLetter = "I run services on Kubernetes."
	if w := d.Check(master, posting); len(w) != 1 {
		t.Errorf("warnings = %+v, want one", w)
	}
}

// Every kind of false claim named in docs/QUALITY.md must be flagged.
func TestFalseClaimsAreFlagged(t *testing.T) {
	letter := func(s string) func(*Draft) { return func(d *Draft) { d.CoverLetter = s } }
	bullet := func(s string) func(*Draft) { return func(d *Draft) { d.Experience[0].Bullets[0].Text = s } }
	tests := []struct {
		name   string
		change func(*Draft)
		word   string
	}{
		{"employer", letter("Before that I worked at Google on search."), "Google"},
		{"title", letter("I worked as a principal engineer at Example Payments."), "principal"},
		{"date", letter("I have written Go since 2015."), "2015"},
		{"month", letter("I joined Example Payments in March."), "March"},
		{"degree", letter("I hold a master's degree in computing."), "master's"},
		{"doctorate", letter("I finished a PhD last year."), "PhD"},
		{"number", bullet("Tuned PostgreSQL queries for 900 users"), "900"},
		{"percentage", bullet("Cut report time by 85%"), "85%"},
		{"number in words", bullet("Built REST APIs for millions of users"), "millions"},
		{"skill from the job post", bullet("Ran Go services on Kubernetes"), "Kubernetes"},
		{"lower-case skill", bullet("Ran Go services on kafka"), "kafka"},
		{"leadership", bullet("Led the team building REST APIs"), "Led"},
		{"fact from another job", bullet("Wrote Python scripts for reports"), "Python"},
		{"summary", func(d *Draft) { d.Summary = "Developer with ten years of experience." }, "ten"},
		{"answer", func(d *Draft) { d.Answers = []Answer{{"Cloud?", "Yes, I use Azure daily."}} }, "Azure"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := goodDraft()
			tt.change(&d)
			for _, w := range d.Check(master, posting) {
				if slices.Contains(w.Words, tt.word) {
					return
				}
			}
			t.Errorf("%q was not flagged: %+v", tt.word, d.Check(master, posting))
		})
	}
}

func TestRepair(t *testing.T) {
	d := goodDraft()
	d.Experience = []Section{
		{Ref: "E2", Bullets: []Bullet{{"E1.1", "Moved from another job"}, {"E2.9", "No such line"}, {"E2.1", "Wrote Python scripts"}}},
		{Ref: "E7", Bullets: []Bullet{{"E7.1", "Invented job"}}},
		{Ref: "P1"},
	}
	d.Skills = []string{"go", "Rust"}
	notes := d.Repair(master)
	if len(notes) != 5 {
		t.Errorf("got %d notes, want 5: %q", len(notes), notes)
	}
	// Both real jobs remain, newest first, and only the honest line is left.
	if len(d.Experience) != 2 || d.Experience[0].Ref != "E1" || len(d.Experience[1].Bullets) != 1 {
		t.Errorf("experience = %+v", d.Experience)
	}
	if strings.Join(d.Skills, ",") != "go" {
		t.Errorf("skills = %q", d.Skills)
	}
}
