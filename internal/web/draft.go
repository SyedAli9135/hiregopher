package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/resume"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

// section is a draft section joined with the facts from the master resume.
type section struct {
	Heading string // copied from the master
	Dates   string
	Link    string
	Lines   []line
}

type line struct {
	Field    string // name of the form field
	Original string
	Text     string
}

func sections(r resume.Resume, d resume.Draft) (jobs, projects []section) {
	lines := func(s resume.Section) []line {
		var out []line
		for i, b := range s.Bullets {
			original, _ := r.Original(b.Source)
			out = append(out, line{Field: fieldName(s.Ref, i), Original: original, Text: b.Text})
		}
		return out
	}
	for _, s := range d.Experience {
		if e, ok := r.Job(s.Ref); ok {
			jobs = append(jobs, section{Heading: e.Title + ", " + e.Company, Dates: dateRange(e.Start, e.End), Lines: lines(s)})
		}
	}
	for _, s := range d.Projects {
		if p, ok := r.Project(s.Ref); ok {
			projects = append(projects, section{Heading: p.Name, Link: p.Link, Lines: lines(s)})
		}
	}
	return jobs, projects
}

func fieldName(ref string, i int) string { return ref + "." + strconv.Itoa(i) }

func dateRange(start, end string) string {
	if start == "" || end == "" {
		return start + end
	}
	return start + " – " + end
}

// documents loads everything needed to show the documents of one job.
func (s *server) documents(r *http.Request) (job.Job, store.SavedDraft, resume.Resume, error) {
	j, err := s.jobFor(r)
	if err != nil {
		return job.Job{}, store.SavedDraft{}, resume.Resume{}, err
	}
	d, err := s.app.DB.LatestDraft(r.Context(), j.ID)
	if err != nil {
		return job.Job{}, store.SavedDraft{}, resume.Resume{}, err
	}
	master, err := s.app.Resume()
	return j, d, master, err
}

func (s *server) editDraft(w http.ResponseWriter, r *http.Request) error {
	j, d, master, err := s.documents(r)
	if err != nil {
		return err
	}
	jobs, projects := sections(master, d.Draft)
	return s.render(w, http.StatusOK, "draft.html", map[string]any{
		"Title": "Documents for " + j.Title, "Job": j, "Draft": d, "Jobs": jobs, "Projects": projects,
		"Warnings": d.Draft.Check(master, resume.Posting{Title: j.Title, Company: j.Company, Description: j.Description}),
		"CanEdit":  j.Status == job.StatusDrafted || j.Status.CanMoveTo(job.StatusDrafted),
		"Saved":    r.URL.Query().Has("saved"),
	})
}

func (s *server) saveDraft(w http.ResponseWriter, r *http.Request) error {
	j, saved, master, err := s.documents(r)
	if err != nil {
		return err
	}
	if err := r.ParseForm(); err != nil {
		return userError{"The form could not be read."}
	}
	// A new version may have been drafted in another tab.
	if r.PostFormValue("draft_id") != fmt.Sprint(saved.ID) {
		return userError{"There is a newer version of these documents. Go back, copy your changes and reload the page."}
	}

	d := saved.Draft
	text := func(name, old string) string {
		if !r.PostForm.Has(name) {
			return old
		}
		return strings.TrimSpace(strings.ReplaceAll(r.PostForm.Get(name), "\r\n", "\n"))
	}
	d.Summary = text("summary", d.Summary)
	d.CoverLetter = text("cover_letter", d.CoverLetter)
	for _, list := range [][]resume.Section{d.Experience, d.Projects} {
		for i, sec := range list {
			var kept []resume.Bullet
			for k, b := range sec.Bullets {
				b.Text = strings.Join(strings.Fields(text(fieldName(sec.Ref, k), b.Text)), " ")
				if b.Text != "" { // an emptied line is removed
					kept = append(kept, b)
				}
			}
			list[i].Bullets = kept
		}
	}
	for i := range d.Answers {
		d.Answers[i].Answer = text("answer."+strconv.Itoa(i), d.Answers[i].Answer)
	}
	if r.PostForm.Has("skills") {
		d.Skills = nil
		for skill := range strings.SplitSeq(r.PostForm.Get("skills"), ",") {
			if skill = strings.TrimSpace(skill); skill != "" {
				d.Skills = append(d.Skills, skill)
			}
		}
	}
	if notes := d.Repair(master); len(notes) > 0 {
		return userError{strings.Join(notes, " ") + " Add it to your master resume first, then go back and save again."}
	}
	if err := s.app.EditDraft(r.Context(), j.ID, saved.ID, d); err != nil {
		return err
	}
	return redirect(w, r, jobPath(j.ID)+"/draft?saved")
}

func (s *server) printResume(w http.ResponseWriter, r *http.Request) error {
	j, d, master, err := s.documents(r)
	if err != nil {
		return err
	}
	jobs, projects := sections(master, d.Draft)
	return s.render(w, http.StatusOK, "resume.html", map[string]any{
		// Browsers suggest the title as the file name of the PDF.
		"Title": master.Name + " - Resume - " + j.Company, "Master": master, "Draft": d.Draft, "Jobs": jobs, "Projects": projects,
	})
}

func (s *server) printLetter(w http.ResponseWriter, r *http.Request) error {
	j, d, master, err := s.documents(r)
	if err != nil {
		return err
	}
	return s.render(w, http.StatusOK, "letter.html", map[string]any{
		"Title": master.Name + " - Cover Letter - " + j.Company, "Master": master, "Job": j,
		"Paragraphs": strings.Split(d.Draft.CoverLetter, "\n\n"), "Today": time.Now(),
	})
}
