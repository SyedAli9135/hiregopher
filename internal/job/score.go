package job

// Score explains how well a job suits the user.
type Score struct {
	Value    int      `json:"score"` // 0 to 100
	Summary  string   `json:"summary"`
	Matches  []Match  `json:"matches"`
	Gaps     []string `json:"gaps"`
	Concerns []string `json:"concerns"`

	// How the score was made, so that results can be compared later.
	Model         string `json:"-"`
	PromptVersion string `json:"-"`
}

// Match links a job requirement to evidence in the resume.
type Match struct {
	Requirement string `json:"requirement"`
	Evidence    string `json:"evidence"`
}

// Verdict turns the number into one of three simple answers. The limits must
// match the scoring prompt.
func (s Score) Verdict() string {
	switch {
	case s.Value >= 70:
		return "strong"
	case s.Value >= 45:
		return "possible"
	default:
		return "poor"
	}
}
