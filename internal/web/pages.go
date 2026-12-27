package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/app"
	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/source"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

const pageSize = 50

// tabs are the groups on the start page. New jobs are filtered, the others
// always show everything.
var tabs = []struct {
	Key, Name string
	Statuses  []job.Status
}{
	{"new", "New", []job.Status{job.StatusNew}},
	{"preparing", "Preparing", []job.Status{job.StatusDrafted, job.StatusApproved}},
	{"applied", "Applied", []job.Status{job.StatusApplied, job.StatusInterview, job.StatusOffer}},
	{"closed", "Closed", []job.Status{job.StatusRejected, job.StatusSkipped}},
}

var skipReasons = []string{"Not interesting", "Too senior", "Too junior", "Wrong skills", "Location or time zone", "Pay too low", "Looks suspicious"}

func sourceName(name string) string {
	names := map[string]string{"remotive": "Remotive", "remoteok": "Remote OK", "weworkremotely": "We Work Remotely", job.SourceManual: "Added by you", job.SourceLinkedIn: "LinkedIn alert"}
	if board, _, ok := strings.Cut(name, ":"); ok { // a company's own careers page
		return "Company page on " + cmp.Or(map[string]string{"greenhouse": "Greenhouse", "lever": "Lever", "ashby": "Ashby"}[board], board)
	}
	return cmp.Or(names[name], name)
}

// actionName is the text on the button that moves a job to a status.
func actionName(from, to job.Status) string {
	switch {
	case to == job.StatusApproved && from == job.StatusDrafted:
		return "Approve documents"
	case to == job.StatusApplied && (from == job.StatusNew || from == job.StatusApproved):
		return "Mark as applied"
	case to == job.StatusInterview && from == job.StatusApplied:
		return "Got an interview"
	case to == job.StatusOffer:
		return "Got an offer"
	case to == job.StatusRejected:
		return "Rejected"
	default:
		return "Undo: back to " + string(to)
	}
}

func (s *server) list(w http.ResponseWriter, r *http.Request) error {
	query := r.URL.Query()
	at := max(0, slices.IndexFunc(tabs, func(t struct {
		Key, Name string
		Statuses  []job.Status
	}) bool {
		return t.Key == query.Get("tab")
	}))
	tab := tabs[at]

	all, err := s.app.DB.ListJobs(r.Context())
	if err != nil {
		return err
	}
	today := time.Now().Format(time.DateOnly)
	counts := map[string]int{}
	var due, jobs []job.Job
	for _, j := range all {
		for _, t := range tabs {
			if slices.Contains(t.Statuses, j.Status) {
				counts[t.Key]++
			}
		}
		if slices.Contains(tab.Statuses, j.Status) {
			jobs = append(jobs, j)
		}
		if (j.Status == job.StatusApplied || j.Status == job.StatusInterview) && j.FollowUp != "" && j.FollowUp <= today {
			due = append(due, j)
		}
	}

	var ranked []app.Ranked
	var hidden job.Selection
	if tab.Key == "new" {
		ranked, hidden, err = s.app.NewJobs(r.Context())
		counts["new"] = len(ranked)
	} else {
		ranked, err = s.app.Rank(r.Context(), jobs)
	}
	if err != nil {
		return err
	}
	unscored := 0
	for _, j := range ranked {
		if j.Score == nil {
			unscored++
		}
	}

	search := strings.TrimSpace(query.Get("q"))
	if search != "" {
		ranked = slices.DeleteFunc(ranked, func(j app.Ranked) bool {
			text := strings.ToLower(j.Title + " " + j.Company + " " + j.Location)
			return !strings.Contains(text, strings.ToLower(search))
		})
	}
	total := len(ranked)
	page, _ := strconv.Atoi(query.Get("page"))
	page = min(max(page, 0), max(0, (total-1)/pageSize))
	ranked = ranked[page*pageSize : min(total, (page+1)*pageSize)]

	_, resumeErr := s.app.Resume()
	return s.render(w, http.StatusOK, "list.html", map[string]any{
		"Title": tab.Name + " jobs", "Tabs": tabs, "Tab": tab.Key, "Counts": counts, "Jobs": ranked, "Total": total,
		"Hidden": hidden, "Unscored": unscored, "Due": due, "Search": search, "ResumeProblem": resumeErr,
		"Page": page, "HasNext": (page+1)*pageSize < total,
	})
}

func (s *server) job(w http.ResponseWriter, r *http.Request) error {
	id, err := jobID(r)
	if err != nil {
		return err
	}
	j, err := s.app.DB.Job(r.Context(), id)
	if err != nil {
		return err
	}
	ranked, err := s.app.Rank(r.Context(), []job.Job{j})
	if err != nil {
		return err
	}
	events, err := s.app.DB.Events(r.Context(), id)
	if err != nil {
		return err
	}
	_, draftErr := s.app.DB.LatestDraft(r.Context(), id)
	if draftErr != nil && !errors.Is(draftErr, store.ErrNotFound) {
		return draftErr
	}

	messages, err := s.app.DB.Messages(r.Context(), id)
	if err != nil {
		return err
	}
	var actions []job.Status
	for _, next := range j.Status.Moves() {
		// Drafting and skipping have their own forms.
		if next != job.StatusSkipped && (next != job.StatusDrafted || j.Status == job.StatusApproved) {
			actions = append(actions, next)
		}
	}
	return s.render(w, http.StatusOK, "job.html", map[string]any{
		"Title": j.Title, "Job": ranked[0], "Events": events, "HasDraft": draftErr == nil, "Actions": actions,
		"CanDraft": j.Status == job.StatusDrafted || j.Status.CanMoveTo(job.StatusDrafted),
		"CanSkip":  j.Status.CanMoveTo(job.StatusSkipped), "SkipReasons": skipReasons, "Messages": messages,
	})
}

func (s *server) setStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := jobID(r)
	if err != nil {
		return err
	}
	to := job.Status(r.PostFormValue("to"))
	if to == job.StatusApproved || to == job.StatusDrafted {
		if _, err := s.app.DB.LatestDraft(r.Context(), id); err != nil {
			return err
		}
	}
	if err := s.app.DB.SetStatus(r.Context(), id, to, strings.TrimSpace(r.PostFormValue("detail"))); err != nil {
		return err
	}
	if to == job.StatusSkipped {
		return redirect(w, r, "/")
	}
	return redirect(w, r, jobPath(id))
}

func (s *server) setTracking(w http.ResponseWriter, r *http.Request) error {
	id, err := jobID(r)
	if err != nil {
		return err
	}
	followUp := r.PostFormValue("follow_up")
	if _, err := time.Parse(time.DateOnly, followUp); followUp != "" && err != nil {
		return userError{"The follow-up date is not valid."}
	}
	if err := s.app.DB.SetTracking(r.Context(), id, strings.TrimSpace(r.PostFormValue("notes")),
		strings.TrimSpace(r.PostFormValue("contact")), followUp); err != nil {
		return err
	}
	return redirect(w, r, jobPath(id))
}

func (s *server) setDescription(w http.ResponseWriter, r *http.Request) error {
	id, err := jobID(r)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(strings.ReplaceAll(r.PostFormValue("description"), "\r\n", "\n"))
	if text == "" {
		return userError{"Paste the description from the original post."}
	}
	if err := s.app.DB.SetDescription(r.Context(), id, text); err != nil {
		return err
	}
	return redirect(w, r, jobPath(id))
}

func (s *server) newJob(w http.ResponseWriter, _ *http.Request) error {
	return s.render(w, http.StatusOK, "new.html", map[string]any{"Title": "Add a job", "Job": job.Job{}})
}

func (s *server) addJob(w http.ResponseWriter, r *http.Request) error {
	field := func(name string) string { return strings.TrimSpace(r.PostFormValue(name)) }
	j := job.Job{
		URL: field("url"), Title: field("title"), Company: field("company"), Location: field("location"),
		Salary: field("salary"), Description: strings.ReplaceAll(field("description"), "\r\n", "\n"),
	}
	check := j
	check.Source, check.ExternalID = job.SourceManual, j.URL
	if check.Validate() != nil || j.Description == "" {
		return s.render(w, http.StatusBadRequest, "new.html", map[string]any{
			"Title": "Add a job", "Job": j, "Problem": "Add a full link that starts with https://, a title and a description.",
		})
	}
	id, err := s.app.DB.AddManualJob(r.Context(), j)
	if err != nil {
		return err
	}
	return redirect(w, r, jobPath(id))
}

func (s *server) fetch(w http.ResponseWriter, r *http.Request) error {
	err := s.tasks.start("Looking for new jobs…", "/", func(ctx context.Context, _ func(string)) (string, error) {
		results, err := s.app.Fetch(ctx)
		if err != nil {
			return "", err
		}
		for _, r := range results {
			if r.Err != nil {
				s.log.Warn("source failed", "source", r.Source, "error", r.Err)
			}
		}
		alerts, alertErr := s.app.FetchAlerts(ctx)
		message, err := fetchMessage(results)
		if err != nil {
			return "", err
		}
		return message + alertMessage(alerts, alertErr), nil
	})
	if err != nil {
		return err
	}
	return redirect(w, r, "/progress")
}

func alertMessage(a app.Alerts, err error) string {
	switch {
	case err != nil:
		return " Alert emails failed: " + err.Error() + "."
	case len(a.Failed) > 0:
		return fmt.Sprintf(" Alert emails: %d new jobs, but %d emails could not be read.", a.Added, len(a.Failed))
	case a.Emails > 0:
		return fmt.Sprintf(" Alert emails: %d new jobs.", a.Added)
	}
	return ""
}

// fetchMessage sums up the results, because there can be dozens of sources.
func fetchMessage(results []source.Result) (string, error) {
	added, waiting := 0, 0
	var next time.Time
	var failed []string
	for _, r := range results {
		added += r.Added
		if r.Err != nil {
			failed = append(failed, r.Source)
		}
		if !r.WaitTil.IsZero() {
			waiting++
			if next.IsZero() || r.WaitTil.Before(next) {
				next = r.WaitTil
			}
		}
	}
	message := fmt.Sprintf("Found %d new jobs.", added)
	if waiting > 0 {
		message += fmt.Sprintf(" %d sources were checked recently. The next one is ready after %s.", waiting, next.Local().Format("Mon 15:04"))
	}
	if len(failed) > 0 {
		message += " These sources failed: " + strings.Join(failed, ", ") + "."
	}
	if len(failed) == len(results) {
		return "", errors.New(message)
	}
	return message, nil
}

func (s *server) scoreNew(w http.ResponseWriter, r *http.Request) error {
	err := s.tasks.start("Claude is reading new jobs…", "/", func(ctx context.Context, progress func(string)) (string, error) {
		done, waiting, err := s.app.ScoreNew(ctx, func(_ job.Job, _ job.Score, done, total int) {
			progress(fmt.Sprintf("Claude is reading new jobs: %d of %d done", done, total))
		})
		if err != nil {
			return "", fmt.Errorf("stopped after %d jobs, which are saved: %w", done, err)
		}
		if done == 0 {
			return "No relevant new jobs are waiting for a score.", nil
		}
		return fmt.Sprintf("Scored %d jobs. Still waiting: %d.", done, waiting), nil
	})
	if err != nil {
		return err
	}
	return redirect(w, r, "/progress")
}

func (s *server) scoreJob(w http.ResponseWriter, r *http.Request) error {
	j, err := s.jobFor(r)
	if err != nil {
		return err
	}
	err = s.tasks.start("Claude is reading "+j.Title+"…", jobPath(j.ID), func(ctx context.Context, _ func(string)) (string, error) {
		score, err := s.app.ScoreOne(ctx, j.ID)
		return fmt.Sprintf("%s: %d, %s", j.Title, score.Value, score.Verdict()), err
	})
	if err != nil {
		return err
	}
	return redirect(w, r, "/progress")
}

func (s *server) writeDraft(w http.ResponseWriter, r *http.Request) error {
	j, err := s.jobFor(r)
	if err != nil {
		return err
	}
	err = s.tasks.start("Claude is preparing your documents for "+j.Title+"…", jobPath(j.ID)+"/draft",
		func(ctx context.Context, _ func(string)) (string, error) {
			_, err := s.app.Draft(ctx, j.ID)
			return "Your documents for " + j.Title + " are ready to review.", err
		})
	if err != nil {
		return err
	}
	return redirect(w, r, "/progress")
}

func (s *server) jobFor(r *http.Request) (job.Job, error) {
	id, err := jobID(r)
	if err != nil {
		return job.Job{}, err
	}
	return s.app.DB.Job(r.Context(), id)
}

// progress is the only page that reloads itself. Others could lose text that
// the user is typing.
func (s *server) progress(w http.ResponseWriter, r *http.Request) error {
	task := s.tasks.current()
	if !task.Running {
		return redirect(w, r, cmp.Or(task.Link, "/"))
	}
	return s.render(w, http.StatusOK, "progress.html", map[string]any{"Title": "Working on it", "Refresh": true})
}
