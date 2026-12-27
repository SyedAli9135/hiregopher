package job

import "testing"

func TestOffersRelocation(t *testing.T) {
	for text, want := range map[string]bool{
		"We offer visa sponsorship and a relocation package.":              true,
		"Relocation support is provided.":                                  true,
		"We can sponsor work permits for the right person.":                true,
		"We will help you relocate to Berlin.":                             true,
		"We do sponsor visas! However, it depends on the role.":            true,
		"We are unable to sponsor visas.":                                  false,
		"Visa sponsorship is not available for this role.":                 false,
		"We don’t offer visa sponsorship.":                                 false,
		"Candidates must be authorized to work without sponsorship.":       false,
		"We offer relocation help. We cannot provide visa sponsorship.":    false,
		"Travel visas are your own task.\nWe support open source projects": false,
		"Build great software.":                                            false,
	} {
		if got := OffersRelocation(text); got != want {
			t.Errorf("OffersRelocation(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestMismatchWithRelocation(t *testing.T) {
	const helps, refuses = "We offer visa sponsorship.", "We cannot sponsor visas."
	tests := []struct {
		location, description string
		relocate              []string
		keep                  bool
	}{
		{"US Only", helps, []string{"United States"}, true},
		{"US Only", refuses, []string{"United States"}, false},
		{"US Only", "", []string{"United States"}, false}, // the post does not say
		{"US Only", helps, nil, false},
		{"On-site: Berlin, Germany", helps, []string{"Europe"}, true},
		{"On-site: Berlin, Germany", helps, []string{"United States"}, false},
		{"On-site: Berlin", helps, []string{"United States"}, true}, // unknown city
		{"On-site: Nairobi, Kenya", "", nil, false},                 // the user wants remote work
		{"Worldwide", refuses, nil, true},                           // no move needed
	}
	for _, tt := range tests {
		s := Search{Country: "Kenya", RelocateTo: tt.relocate}
		got := s.Mismatch(Job{Source: "a", Title: "Go Developer", Location: tt.location, Relocation: OffersRelocation(tt.description)})
		if (got == "") != tt.keep {
			t.Errorf("%q, %q, move to %v: mismatch %q, want kept = %v", tt.location, tt.description, tt.relocate, got, tt.keep)
		}
	}
}
