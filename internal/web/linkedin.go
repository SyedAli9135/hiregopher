package web

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/SyedAli9135/hiregopher/internal/ai"
	"github.com/SyedAli9135/hiregopher/internal/linkedin"
	"github.com/SyedAli9135/hiregopher/internal/resume"
)

func (s *server) linkedIn(w http.ResponseWriter, _ *http.Request) error {
	p, err := linkedin.Load(s.app.Paths.LinkedInFile())
	if errors.Is(err, linkedin.ErrNoProfile) {
		return s.render(w, http.StatusOK, "linkedin.html", map[string]any{"Title": "LinkedIn"})
	}
	if err != nil {
		return err
	}
	data := map[string]any{"Title": "LinkedIn", "Profile": p}
	if p.Review != nil {
		master, err := s.app.Resume()
		if err != nil {
			return err
		}
		type position struct{ Heading, Text string }
		var positions []position
		text := []string{p.Review.Headline, p.Review.About}
		for _, e := range p.Review.Experience {
			if original, ok := master.Job(e.Ref); ok {
				positions = append(positions, position{original.Title + ", " + original.Company, e.Text})
				text = append(text, e.Text)
			}
		}
		data["Positions"] = positions
		data["Warnings"] = master.CheckText("LinkedIn", strings.Join(text, "\n"), resume.Posting{})
	}
	return s.render(w, http.StatusOK, "linkedin.html", data)
}

func (s *server) reviewLinkedIn(w http.ResponseWriter, r *http.Request) error {
	err := s.tasks.start("Claude is reading your LinkedIn profile…", "/linkedin", func(ctx context.Context, _ func(string)) (string, error) {
		return "Your LinkedIn suggestions are ready.", s.app.ReviewLinkedIn(ctx)
	})
	if err != nil {
		return err
	}
	return redirect(w, r, "/progress")
}

func (s *server) writeMessage(w http.ResponseWriter, r *http.Request) error {
	j, err := s.jobFor(r)
	if err != nil {
		return err
	}
	kind, received := r.PostFormValue("kind"), strings.TrimSpace(r.PostFormValue("received"))
	switch {
	case kind != ai.MessageNote && kind != ai.MessageReply:
		return userError{"Choose what to write."}
	case kind == ai.MessageReply && received == "":
		return userError{"Paste the message you received, so Claude can answer it."}
	}
	err = s.tasks.start("Claude is writing a message about "+j.Title+"…", jobPath(j.ID)+"#messages",
		func(ctx context.Context, _ func(string)) (string, error) {
			return "Your message is ready. Read it, then send it yourself.", s.app.WriteMessage(ctx, j.ID, kind, received)
		})
	if err != nil {
		return err
	}
	return redirect(w, r, "/progress")
}
