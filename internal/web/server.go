// Package web is the dashboard. It is made for one user on their own computer
// and must never be reachable from outside.
package web

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/app"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

const maxFormSize = 1 << 20 // 1 MiB

//go:embed templates/*.html style.css
var files embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"date":       func(t time.Time) string { return t.Local().Format("2 Jan 2006") },
	"dateTime":   func(t time.Time) string { return t.Local().Format("2 Jan 2006, 15:04") },
	"sourceName": sourceName,
	"action":     actionName,
	"add":        func(a, b int) int { return a + b },
	"join":       func(s []string) string { return strings.Join(s, ", ") },
}).ParseFS(files, "templates/*.html"))

type server struct {
	app   *app.App
	log   *slog.Logger
	tasks *tasks
}

// Serve runs the dashboard until ctx ends. It calls ready with the address.
func Serve(ctx context.Context, a *app.App, log *slog.Logger, port int, ready func(url string)) error {
	// 127.0.0.1 accepts connections from this computer only.
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("start dashboard: %w", err)
	}
	background, stopTasks := context.WithCancel(context.WithoutCancel(ctx))
	defer stopTasks()
	s := &server{app: a, log: log, tasks: &tasks{ctx: background}}
	httpServer := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}

	stopped := make(chan error, 1)
	go func() { stopped <- httpServer.Serve(listener) }()
	ready("http://" + listener.Addr().String())

	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
	}
	stopTasks()
	s.tasks.wait()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdown)
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	page := func(pattern string, h func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if err := h(w, r); err != nil {
				s.fail(w, r, err)
			}
		})
	}
	page("GET /{$}", s.list)
	page("GET /jobs/new", s.newJob)
	page("POST /jobs", s.addJob)
	page("GET /jobs/{id}", s.job)
	page("POST /jobs/{id}/status", s.setStatus)
	page("POST /jobs/{id}/tracking", s.setTracking)
	page("POST /jobs/{id}/score", s.scoreJob)
	page("POST /jobs/{id}/draft", s.writeDraft)
	page("GET /jobs/{id}/draft", s.editDraft)
	page("POST /jobs/{id}/draft/save", s.saveDraft)
	page("GET /jobs/{id}/resume", s.printResume)
	page("GET /jobs/{id}/letter", s.printLetter)
	page("POST /jobs/{id}/delete", s.deleteJob)
	page("GET /data", s.data)
	page("GET /data/export", s.export)
	page("POST /data/delete", s.deleteEverything)
	page("POST /fetch", s.fetch)
	page("POST /score", s.scoreNew)
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, files, "style.css")
	})
	return protect(mux)
}

// protect keeps other websites open in the same browser away from the
// dashboard.
func protect(next http.Handler) http.Handler {
	next = http.NewCrossOriginProtection().Handler(next) // blocks actions sent by other sites
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Another site can point its own domain name at 127.0.0.1. The browser
		// then sends that name as the host, so accept only our own names.
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		h := w.Header()
		// No scripts, images or frames, so text from a job post cannot do anything.
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, maxFormSize)
		next.ServeHTTP(w, r)
	})
}

// userError is a problem the user can fix.
type userError struct{ message string }

func (e userError) Error() string { return e.message }

func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, message := http.StatusInternalServerError, err.Error()
	var user userError
	switch {
	case errors.Is(err, store.ErrNotFound):
		status, message = http.StatusNotFound, "This page or job does not exist."
	case errors.As(err, &user):
		status = http.StatusBadRequest
	case errors.Is(err, store.ErrNotAllowed), errors.Is(err, app.ErrAlreadyApplied):
		status = http.StatusConflict
	default:
		s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	if renderErr := s.render(w, status, "error.html", map[string]any{"Title": "Something went wrong", "Message": message}); renderErr != nil {
		s.log.Error("error page failed", "error", renderErr)
	}
}

// render builds the whole page first, so an error cannot leave half a page.
func (s *server) render(w http.ResponseWriter, status int, name string, data map[string]any) error {
	data["Task"] = s.tasks.current()
	var page bytes.Buffer
	if err := templates.ExecuteTemplate(&page, name, data); err != nil {
		return fmt.Errorf("build page: %w", err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = page.WriteTo(w) // an error here means the browser has left
	return nil
}

func jobID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func redirect(w http.ResponseWriter, r *http.Request, path string) error {
	http.Redirect(w, r, path, http.StatusSeeOther)
	return nil
}

func jobPath(id int64) string { return "/jobs/" + strconv.FormatInt(id, 10) }

// back returns to the page that sent the form, if it is one of ours.
func back(w http.ResponseWriter, r *http.Request) error {
	from, err := url.Parse(r.Referer())
	if err != nil || from.Host != r.Host || !strings.HasPrefix(from.Path, "/") || strings.HasPrefix(from.Path, "//") {
		return redirect(w, r, "/")
	}
	return redirect(w, r, from.RequestURI())
}
