package job

import "testing"

func TestClosedTo(t *testing.T) {
	tests := []struct {
		location, country string
		want              bool
	}{
		{"US Only", "Kenya", true},
		{"US Only", "USA", false},
		{"USA, Canada, USA timezones", "Kenya", true},
		{"Remote - European Union", "Kenya", true},
		{"Remote - European Union", "Spain", false},
		{"Europe", "UK", false},
		{"EMEA", "Kenya", false},
		{"Americas or Africa", "Kenya", false},
		{"Latin America (LATAM), Western Asia (Middle East)", "Kenya", true},
		{"Remote, Netherlands", "Kenya", true},
		{"US-Remote", "Kenya", true},
		{"United States - Remote", "Kenya", true},
		{"Remote in US; Remote in Canada", "Kenya", true},
		{"Remote France; Remote Germany", "Kenya", true},
		{"Remote - USA, CAN, MEX", "Kenya", true},
		{"Republic of Ireland (Remote)", "Ireland", false},
		{"Home based - Americas, EMEA", "Kenya", false},
		{"Home based - Americas", "Kenya", true},
		{"Worldwide", "Kenya", false},
		{"Anywhere in the World", "Kenya", false},
		{"USA, Worldwide", "Kenya", false},
		{"Springfield", "Kenya", false}, // unknown places are kept
		{"", "Kenya", false},
		{"US Only", "", false}, // no country set
	}
	for _, tt := range tests {
		if got := closedTo(tt.location, tt.country); got != tt.want {
			t.Errorf("closedTo(%q, %q) = %v, want %v", tt.location, tt.country, got, tt.want)
		}
	}
}

func TestRelevance(t *testing.T) {
	s := Search{Roles: []string{"Go Developer", "Back-end Engineer"}}
	for title, want := range map[string]int{
		"Senior Golang Engineer (Remote)": 2,
		"Backend Developer":               2,
		"Software Engineer":               1,
		"Senior Accountant":               0,
		"Google Ads Manager":              0, // "go" must be a whole word
	} {
		if got := s.Relevance(Job{Title: title}); got != want {
			t.Errorf("Relevance(%q) = %d, want %d", title, got, want)
		}
	}
	if (Search{}).Relevance(Job{Title: "Anything"}) == 0 {
		t.Error("without roles, every job should be relevant")
	}
	if got := (Search{Roles: []string{"Senior Go Developer"}}).Relevance(Job{Title: "Senior Accountant"}); got != 0 {
		t.Errorf("sharing only a seniority word = %d, want 0", got)
	}
}

func TestSelect(t *testing.T) {
	jobs := []Job{
		{Source: "a", Title: "Accountant", Company: "One"},
		{Source: "a", Title: "Go Developer", Company: "Two"},
		{Source: "b", Title: "Golang Developer", Company: "TWO"}, // duplicate
		{Source: "a", Title: "Go Developer", Company: "Two"},     // same source, kept
		{Source: "a", Title: "Go Intern", Company: "Three"},
		{Source: "a", Title: "Go Developer", Company: "Four", Location: "US Only"},
	}
	s := Search{Roles: []string{"Go Developer"}, Country: "Kenya", ExcludeKeywords: []string{"intern"}}
	got := s.Select(jobs)
	if len(got.Jobs) != 3 || got.Mismatched != 2 || got.Duplicates != 1 {
		t.Fatalf("Select() = %+v", got)
	}
	if got.Jobs[2].Title != "Accountant" {
		t.Errorf("the least relevant job should be last: %+v", got.Jobs)
	}
	// Excluded words match whole words only.
	if s.Mismatch(Job{Title: "Internal Tools Engineer"}) != "" {
		t.Error("intern should not match Internal")
	}
}
