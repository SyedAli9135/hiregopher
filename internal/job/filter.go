package job

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Search describes the jobs the user wants. Empty values mean "no preference".
type Search struct {
	Roles           []string `json:"roles"`
	YearsExperience int      `json:"years_experience"`
	Country         string   `json:"country"`
	TimeZone        string   `json:"time_zone"`
	RelocateTo      []string `json:"relocate_to"`    // countries or areas, if the company helps
	MinSalaryUSD    int      `json:"min_salary_usd"` // per year, for remote work
	ExcludeKeywords []string `json:"exclude_keywords"`
}

var (
	wordPattern = regexp.MustCompile(`[\p{L}\p{N}+#]+`)

	// These let different spellings of a job title match each other.
	sameWord = map[string]string{
		"golang": "go", "developer": "engineer", "programmer": "engineer", "dev": "engineer",
		"sr": "senior", "jr": "junior",
	}
	samePhrase = strings.NewReplacer(" back end ", " backend ", " front end ", " frontend ", " full stack ", " fullstack ")

	// Sharing only one of these words does not make two titles related.
	commonWords = []string{"senior", "junior", "lead", "staff", "principal", "mid", "remote", "a", "and", "of", "the"}
)

// normalize lists the words of s in one standard form, with a space around each.
func normalize(s string) string {
	list := wordPattern.FindAllString(strings.ToLower(s), -1)
	for i, w := range list {
		if same, ok := sameWord[w]; ok {
			list[i] = same
		}
	}
	return samePhrase.Replace(" " + strings.Join(list, " ") + " ")
}

// Mismatch explains why a job clearly does not suit the search. It returns ""
// if the job should be kept.
func (s Search) Mismatch(j Job) string {
	if j.Source == SourceManual {
		return "" // the user chose this job
	}
	title := normalize(j.Title)
	for _, keyword := range s.ExcludeKeywords {
		phrase := normalize(keyword)
		if strings.TrimSpace(phrase) != "" && strings.Contains(title, phrase) {
			return "title contains " + keyword
		}
	}
	if j.Source == SourceLinkedIn {
		return "" // the user chose the places in the alert
	}
	if (j.OnSite() || closedTo(j.Location, s.Country)) && !s.canRelocateFor(j) {
		if j.OnSite() {
			return "on-site"
		}
		return "not open to " + s.Country
	}
	return ""
}

// Relevance is a quick guess, from the title alone, used to decide which jobs
// to look at first: 2 matches a role, 1 is related and 0 is unrelated.
func (s Search) Relevance(j Job) int {
	if j.Source == SourceManual {
		return 2
	}
	if len(s.Roles) == 0 {
		return 1
	}
	title := normalize(j.Title)
	best := 0
	for _, role := range s.Roles {
		all, some := true, false
		for _, w := range strings.Fields(normalize(role)) {
			has := strings.Contains(title, " "+w+" ")
			all = all && has
			some = some || (has && !slices.Contains(commonWords, w))
		}
		if all && some {
			return 2
		}
		if some {
			best = 1
		}
	}
	return best
}

// Selection is the result of filtering jobs.
type Selection struct {
	Jobs       []Job // the most relevant first
	Mismatched int
	Duplicates int // the same job from another source
}

// Select removes clear mismatches and repeated jobs, then sorts the rest. It
// runs on stored jobs, so a changed setting takes effect at once.
func (s Search) Select(jobs []Job) Selection {
	var out Selection
	first := map[string]int{} // where each job is in the result
	for _, j := range jobs {
		if s.Mismatch(j) != "" {
			out.Mismatched++
			continue
		}
		// One source may list a job several times for different places, so only
		// the same job from a different source counts as a duplicate.
		if j.Company != "" {
			key := normalize(j.Company) + "|" + normalize(j.Title)
			at, seen := first[key]
			if seen && out.Jobs[at].Source != j.Source {
				out.Duplicates++
				if out.Jobs[at].NoText && !j.NoText {
					out.Jobs[at] = j // keep the one that can be read
				}
				continue
			}
			first[key] = len(out.Jobs)
		}
		out.Jobs = append(out.Jobs, j)
	}
	// Work this out once per job, because sorting compares each job many times.
	type rated struct {
		job       Job
		relevance int
	}
	list := make([]rated, len(out.Jobs))
	for i, j := range out.Jobs {
		list[i] = rated{j, s.Relevance(j)}
	}
	slices.SortStableFunc(list, func(a, b rated) int {
		return cmp.Or(cmp.Compare(b.relevance, a.relevance), b.job.PostedAt.Compare(a.job.PostedAt))
	})
	for i, r := range list {
		out.Jobs[i] = r.job
	}
	return out
}
