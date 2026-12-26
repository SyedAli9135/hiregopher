// Package resume holds the master resume: every fact the user is willing to
// share with employers. It is the only source of facts for applications.
package resume

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Resume is the master resume. Dates are kept as the user wrote them.
type Resume struct {
	Name       string       `json:"name"`
	Email      string       `json:"email"`
	Phone      string       `json:"phone"`
	Location   string       `json:"location"`
	Links      []string     `json:"links"`
	Summary    string       `json:"summary"`
	Experience []Experience `json:"experience"`
	Projects   []Project    `json:"projects"`
	Education  []Education  `json:"education"`
	Skills     []string     `json:"skills"`
	Other      []string     `json:"other"` // certificates, languages, awards
}

// Experience is one job.
type Experience struct {
	Company string   `json:"company"`
	Title   string   `json:"title"`
	Start   string   `json:"start"`
	End     string   `json:"end"`
	Bullets []string `json:"bullets"`
}

// Project is work done outside a job.
type Project struct {
	Name    string   `json:"name"`
	Link    string   `json:"link"`
	Bullets []string `json:"bullets"`
}

// Education is one degree or course.
type Education struct {
	School string `json:"school"`
	Degree string `json:"degree"`
	Start  string `json:"start"`
	End    string `json:"end"`
}

// Validate checks that the resume can be used for an application.
func (r Resume) Validate() error {
	var errs []error
	if r.Name == "" {
		errs = append(errs, errors.New("name is missing"))
	}
	if len(r.Experience)+len(r.Projects) == 0 {
		errs = append(errs, errors.New("add at least one job or project"))
	}
	for i, e := range r.Experience {
		if e.Company == "" || e.Title == "" {
			errs = append(errs, fmt.Errorf("experience %d needs a company and a title", i+1))
		}
	}
	return errors.Join(errs...)
}

// Text returns the resume for Claude to read. It leaves out the name and
// contact details, which are not needed to judge or write anything. The
// numbers, such as E1.2, let answers point to an exact line.
func (r Resume) Text() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	bullets := func(id string, list []string) {
		for i, text := range list {
			line("%s.%d %s", id, i+1, text)
		}
	}

	line("Location: %s", r.Location)
	line("Summary: %s", r.Summary)
	for i, e := range r.Experience {
		id := fmt.Sprintf("E%d", i+1)
		line("%s Job: %s at %s (%s to %s)", id, e.Title, e.Company, e.Start, e.End)
		bullets(id, e.Bullets)
	}
	for i, p := range r.Projects {
		id := fmt.Sprintf("P%d", i+1)
		line("%s Project: %s", id, p.Name)
		bullets(id, p.Bullets)
	}
	for _, e := range r.Education {
		line("Education: %s, %s (%s to %s)", e.Degree, e.School, e.Start, e.End)
	}
	line("Skills: %s", strings.Join(r.Skills, ", "))
	for _, o := range r.Other {
		line("Other: %s", o)
	}
	return b.String()
}

// Load reads the master resume.
func Load(path string) (Resume, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Resume{}, errors.New("no master resume yet; run \"hiregopher resume <file>\" first")
	}
	if err != nil {
		return Resume{}, fmt.Errorf("open master resume: %w", err)
	}
	var r Resume
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields() // notice spelling mistakes after manual edits
	if err := dec.Decode(&r); err != nil {
		return Resume{}, fmt.Errorf("read master resume in %s: %w", path, err)
	}
	if err := r.Validate(); err != nil {
		return Resume{}, fmt.Errorf("check master resume in %s: %w", path, err)
	}
	return r, nil
}

// Save writes the master resume. An existing one is kept under a new name,
// which is returned.
func Save(path string, r Resume) (backup string, err error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}

	// Write to a temporary file first, so a crash cannot leave half a resume.
	// CreateTemp makes a file that only the user can read.
	f, err := os.CreateTemp(filepath.Dir(path), "resume-*.tmp")
	if err != nil {
		return "", fmt.Errorf("save master resume: %w", err)
	}
	_, writeErr := f.Write(append(data, '\n'))
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return "", fmt.Errorf("save master resume: %w", err)
	}

	if _, err := os.Stat(path); err == nil {
		backup = strings.TrimSuffix(path, ".json") + time.Now().Format("-20060102-150405.000") + ".json"
		if err := os.Rename(path, backup); err != nil {
			return "", fmt.Errorf("keep the old master resume: %w", err)
		}
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return backup, fmt.Errorf("save master resume: %w", err)
	}
	return backup, nil
}

// Delete removes the master resume and the older versions kept by Save.
func Delete(path string) error {
	files, err := filepath.Glob(strings.TrimSuffix(path, ".json") + "-*.json")
	if err != nil {
		return fmt.Errorf("find old resumes: %w", err)
	}
	for _, file := range append(files, path) {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("delete resume: %w", err)
		}
	}
	return nil
}
