package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/SyedAli9135/hiregopher/internal/ai"
	"github.com/SyedAli9135/hiregopher/internal/app"
	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/linkedin"
	"github.com/SyedAli9135/hiregopher/internal/resume"
)

func runResume(ctx context.Context, stdout io.Writer, file string) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	cfg, err := a.Config()
	if err != nil {
		return err
	}
	text, err := resume.ReadFile(ctx, file)
	if err != nil {
		return err
	}

	fmt.Fprintln(stdout, "Claude is reading your resume. This can take a minute.")
	r, unsure, err := ai.ImportResume(ctx, a.NewAsker(cfg), text)
	if err != nil {
		return err
	}
	backup, err := resume.Save(a.Paths.ResumeFile(), r)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "Saved your master resume: %s\n", a.Paths.ResumeFile())
	fmt.Fprintf(stdout, "Found %d jobs, %d projects, %d education entries and %d skills.\n",
		len(r.Experience), len(r.Projects), len(r.Education), len(r.Skills))
	if backup != "" {
		fmt.Fprintf(stdout, "Your previous one is kept: %s\n", backup)
	}
	if len(unsure) > 0 {
		fmt.Fprintln(stdout, "\nPlease check these values. They do not match your file exactly:")
		for _, fact := range unsure {
			fmt.Fprintf(stdout, "  - %s\n", shorten(fact, 100))
		}
	}
	fmt.Fprintln(stdout, "\nReview the file before you use it, and add anything that is missing.")
	return nil
}

func runScore(ctx context.Context, stdout io.Writer) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()

	fmt.Fprintln(stdout, "Claude is reading the most relevant new jobs.")
	done, waiting, err := a.ScoreNew(ctx, func(j job.Job, s job.Score, done, total int) {
		fmt.Fprintf(stdout, "%2d of %d  %3d %-8s  %s, %s\n", done, total, s.Value, s.Verdict(), shorten(j.Title, 50), shorten(j.Company, 30))
	})
	fmt.Fprintf(stdout, "Scored %d jobs. Still waiting: %d\n", done, waiting)
	return err
}

func runDraft(ctx context.Context, stdout io.Writer, idText string) error {
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil {
		return errors.New("the job ID must be a number from \"hiregopher list\"")
	}
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()

	fmt.Fprint(stdout, "Claude is preparing your application. This can take a minute.\n\n")
	saved, err := a.Draft(ctx, id)
	if err != nil {
		return err
	}
	r, err := a.Resume()
	if err != nil {
		return err
	}
	j, err := a.DB.Job(ctx, id)
	if err != nil {
		return err
	}
	printDraft(stdout, r, j, saved.Draft, saved.Notes)
	return nil
}

func printDraft(stdout io.Writer, r resume.Resume, j job.Job, d resume.Draft, notes []string) {
	fmt.Fprintf(stdout, "SUMMARY\n%s\n", d.Summary)
	for _, s := range d.Experience {
		e, _ := r.Job(s.Ref)
		fmt.Fprintf(stdout, "\n%s, %s (%s to %s)\n", e.Title, e.Company, e.Start, e.End)
		printBullets(stdout, s)
	}
	for _, s := range d.Projects {
		p, _ := r.Project(s.Ref)
		fmt.Fprintf(stdout, "\nProject: %s\n", p.Name)
		printBullets(stdout, s)
	}
	fmt.Fprintf(stdout, "\nCOVER LETTER\n%s\n", d.CoverLetter)
	for _, a := range d.Answers {
		fmt.Fprintf(stdout, "\nQUESTION: %s\n%s\n", a.Question, a.Answer)
	}
	for _, gap := range d.Gaps {
		fmt.Fprintf(stdout, "\nGap (not in your documents): %s", gap)
	}
	fmt.Fprintln(stdout)

	warnings := d.Check(r, resume.Posting{Title: j.Title, Company: j.Company, Description: j.Description})
	for _, w := range warnings {
		fmt.Fprintf(stdout, "\nCHECK %q in %s: %s", w.Words, w.Where, w.Text)
	}
	for _, note := range notes {
		fmt.Fprintf(stdout, "\nNOTE %s", note)
	}
	fmt.Fprintln(stdout, "\nSaved. Read everything before you use it.")
}

func printBullets(stdout io.Writer, s resume.Section) {
	for _, b := range s.Bullets {
		fmt.Fprintf(stdout, "  - %s\n", b.Text)
	}
}

func runLinkedIn(ctx context.Context, stdout io.Writer, file string) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	p, err := linkedin.ReadFile(ctx, file)
	if err != nil {
		return err
	}
	if err := linkedin.Save(a.Paths.LinkedInFile(), p); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Imported your LinkedIn profile. Claude is comparing it with your resume.")
	if err := a.ReviewLinkedIn(ctx); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Your suggestions are ready. Run \"hiregopher serve\" and open LinkedIn in the menu.")
	return nil
}
