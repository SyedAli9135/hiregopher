package job

import "testing"

func TestValidate(t *testing.T) {
	valid := Job{Source: "example", ExternalID: "1", Title: "Go Developer", URL: "https://example.com/1"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid job rejected: %v", err)
	}

	tests := map[string]func(*Job){
		"no source":      func(j *Job) { j.Source = "" },
		"no external ID": func(j *Job) { j.ExternalID = "" },
		"no title":       func(j *Job) { j.Title = "" },
		"no URL":         func(j *Job) { j.URL = "" },
		"relative URL":   func(j *Job) { j.URL = "/jobs/1" },
		"script URL":     func(j *Job) { j.URL = "javascript:alert(1)" },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			j := valid
			change(&j)
			if j.Validate() == nil {
				t.Error("invalid job accepted")
			}
		})
	}
}
