package resume

import (
	"fmt"
	"slices"
	"strings"
)

// Draft is an application prepared for one job. It only refers to jobs and
// projects in the master resume, by number. Employers, titles, dates and
// degrees are always copied from the master, so a draft cannot change them.
type Draft struct {
	Summary     string    `json:"summary"`
	Experience  []Section `json:"experience"`
	Projects    []Section `json:"projects"`
	Skills      []string  `json:"skills"`
	CoverLetter string    `json:"cover_letter"`
	Answers     []Answer  `json:"answers"`
	Gaps        []string  `json:"gaps"` // advice for the user, never sent
}

// Section is the tailored text for one job or project.
type Section struct {
	Ref     string   `json:"ref"` // for example "E1" or "P2"
	Bullets []Bullet `json:"bullets"`
}

// Bullet is one rewritten line and the master line it came from.
type Bullet struct {
	Source string `json:"source"` // for example "E1.2"
	Text   string `json:"text"`
}

// Answer replies to a question asked in the job post.
type Answer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Original returns the master line behind a reference such as "E1.2".
func (r Resume) Original(ref string) (string, bool) {
	section, _, _ := strings.Cut(ref, ".")
	bullets, ok := r.bullets(section)
	if !ok {
		return "", false
	}
	for i, text := range bullets {
		if ref == fmt.Sprintf("%s.%d", section, i+1) {
			return text, true
		}
	}
	return "", false
}

// Job returns the experience behind a reference such as "E1".
func (r Resume) Job(ref string) (Experience, bool) {
	for i, e := range r.Experience {
		if ref == fmt.Sprintf("E%d", i+1) {
			return e, true
		}
	}
	return Experience{}, false
}

// Project returns the project behind a reference such as "P1".
func (r Resume) Project(ref string) (Project, bool) {
	for i, p := range r.Projects {
		if ref == fmt.Sprintf("P%d", i+1) {
			return p, true
		}
	}
	return Project{}, false
}

func (r Resume) bullets(ref string) ([]string, bool) {
	if e, ok := r.Job(ref); ok {
		return e.Bullets, true
	}
	if p, ok := r.Project(ref); ok {
		return p.Bullets, true
	}
	return nil, false
}

// Repair fixes the structure of a draft so that it is safe to show. Lines that
// do not come from the right place in the master are removed, and every job is
// kept in its original order so that no gap appears in the work history. It
// returns a note for each change.
func (d *Draft) Repair(r Resume) (notes []string) {
	fix := func(sections []Section, kind string) []Section {
		var kept []Section
		seen := map[string]bool{}
		for _, s := range sections {
			if _, ok := r.bullets(s.Ref); !ok || !strings.HasPrefix(s.Ref, kind) || seen[s.Ref] {
				notes = append(notes, "Removed a section that is not in your master resume: "+s.Ref)
				continue
			}
			seen[s.Ref] = true
			s.Bullets = slices.DeleteFunc(s.Bullets, func(b Bullet) bool {
				_, ok := r.Original(b.Source)
				bad := !ok || !strings.HasPrefix(b.Source, s.Ref+".")
				if bad {
					notes = append(notes, "Removed a line that is not based on your master resume: "+b.Text)
				}
				return bad
			})
			kept = append(kept, s)
		}
		return kept
	}
	d.Experience = fix(d.Experience, "E")
	d.Projects = fix(d.Projects, "P")

	var history []Section
	for i := range r.Experience {
		ref := fmt.Sprintf("E%d", i+1)
		at := slices.IndexFunc(d.Experience, func(s Section) bool { return s.Ref == ref })
		if at >= 0 {
			history = append(history, d.Experience[at])
		} else {
			history = append(history, Section{Ref: ref})
		}
	}
	d.Experience = history

	d.Skills = slices.DeleteFunc(d.Skills, func(skill string) bool {
		known := slices.ContainsFunc(r.Skills, func(s string) bool { return letters(s) == letters(skill) })
		if !known {
			notes = append(notes, "Removed a skill that is not in your master resume: "+skill)
		}
		return !known
	})
	return notes
}
