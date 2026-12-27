package web

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/linkedin"
	"github.com/SyedAli9135/hiregopher/internal/resume"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

// deleteWord must be typed before everything is deleted.
const deleteWord = "DELETE"

func (s *server) data(w http.ResponseWriter, r *http.Request) error {
	runs, err := s.app.DB.Runs(r.Context())
	if err != nil {
		return err
	}
	return s.render(w, http.StatusOK, "data.html", map[string]any{"Title": "Your data", "Paths": s.app.Paths, "Word": deleteWord, "Runs": runs})
}

func (s *server) export(w http.ResponseWriter, r *http.Request) error {
	content := struct {
		ExportedAt time.Time
		Resume     *resume.Resume
		LinkedIn   *linkedin.Profile
		Jobs       []store.ExportedJob
	}{ExportedAt: time.Now()}

	master, err := s.app.Resume()
	if err == nil {
		content.Resume = &master
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	profile, err := linkedin.Load(s.app.Paths.LinkedInFile())
	if err == nil {
		content.LinkedIn = &profile
	} else if !errors.Is(err, linkedin.ErrNoProfile) {
		return err
	}
	if content.Jobs, err = s.app.DB.Export(r.Context()); err != nil {
		return err
	}
	data, err := json.MarshalIndent(content, "", "  ")
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="hiregopher-`+time.Now().Format(time.DateOnly)+`.json"`)
	_, _ = w.Write(data) // an error here means the browser has left
	return nil
}

func (s *server) deleteJob(w http.ResponseWriter, r *http.Request) error {
	id, err := jobID(r)
	if err != nil {
		return err
	}
	if r.PostFormValue("sure") != "yes" {
		return userError{"Tick the box to confirm that you want to delete this job."}
	}
	if err := s.app.DB.DeleteJob(r.Context(), id); err != nil {
		return err
	}
	return redirect(w, r, "/")
}

func (s *server) deleteEverything(w http.ResponseWriter, r *http.Request) error {
	if r.PostFormValue("word") != deleteWord {
		return userError{"Nothing was deleted. Type " + deleteWord + " in capital letters to confirm."}
	}
	// A running task could save something again after the deletion.
	if s.tasks.current().Running {
		return userError{"Nothing was deleted, because a task is still running. Please try again when it is finished."}
	}
	if err := s.app.DB.DeleteAllJobs(r.Context()); err != nil {
		return err
	}
	if err := resume.Delete(s.app.Paths.ResumeFile()); err != nil {
		return err
	}
	if err := os.Remove(s.app.Paths.LinkedInFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return redirect(w, r, "/")
}
