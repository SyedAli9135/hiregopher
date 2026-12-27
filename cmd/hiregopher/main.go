// Command hiregopher is a local-first remote job search assistant.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/SyedAli9135/hiregopher/internal/app"
	"github.com/SyedAli9135/hiregopher/internal/config"
	"github.com/SyedAli9135/hiregopher/internal/store"
	"github.com/SyedAli9135/hiregopher/internal/web"
)

const usage = `HireGopher helps you find and prepare for remote jobs.

Usage:
  hiregopher <command>

Commands:
  init    Create your private folders, settings and database
  check   Check that your settings and database are ready
  fetch   Get new jobs from every source
  list    Show the jobs that suit you best
  resume <file>
          Create your master resume from a PDF, Markdown or text file
  score   Ask Claude how well the best jobs match your resume
  draft <ID>
          Prepare a tailored resume and cover letter for one job
  alerts [file or folder]
          Get jobs from LinkedIn alert emails, in your mailbox or saved as .eml
  linkedin <file>
          Import your LinkedIn profile from its PDF or data export
  serve   Open the dashboard on this computer
  run     Do the daily work: get new jobs, score them and clean up
  schedule on|off
          Start or stop doing the daily work every morning
  backup  Save a copy of your data and settings
  restore <file>
          Go back to a backup
  help    Show this help
`

func main() {
	// Ctrl+C cancels ctx, so work in progress can stop cleanly.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// run holds the program logic. Keeping it apart from main lets tests call it.
// Results go to stdout and logs go to stderr.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return nil
	}
	switch {
	case args[0] == "resume" && len(args) == 2:
		return runResume(ctx, stdout, args[1])
	case args[0] == "draft" && len(args) == 2:
		return runDraft(ctx, stdout, args[1])
	case args[0] == "alerts" && len(args) <= 2:
		return runAlerts(ctx, stdout, args[1:])
	case args[0] == "linkedin" && len(args) == 2:
		return runLinkedIn(ctx, stdout, args[1])
	case args[0] == "schedule" && len(args) == 2:
		return runSchedule(ctx, stdout, args[1])
	case args[0] == "restore" && len(args) == 2:
		return runRestore(ctx, stdout, args[1])
	case slices.Contains([]string{"resume", "draft", "linkedin", "schedule", "restore"}, args[0]):
		return fmt.Errorf("%s needs one value; run \"hiregopher help\"", args[0])
	}
	if len(args) > 1 {
		return fmt.Errorf("%q does not take extra arguments", args[0])
	}

	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	case "init":
		return runInit(ctx, stdout)
	case "check":
		return runCheck(ctx, stdout, stderr)
	case "serve":
		return runServe(ctx, stdout, stderr)
	case "fetch":
		return runFetch(ctx, stdout)
	case "list":
		return runList(ctx, stdout)
	case "score":
		return runScore(ctx, stdout)
	case "run":
		return runDaily(ctx, stdout)
	case "backup":
		return runBackup(ctx, stdout)
	default:
		return fmt.Errorf("unknown command %q; run \"hiregopher help\"", args[0])
	}
}

func runInit(ctx context.Context, stdout io.Writer) error {
	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	created, err := config.Init(paths)
	if err != nil {
		return err
	}

	db, err := store.Open(ctx, paths.DatabaseFile())
	if err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("close database: %w", err)
	}

	status := "Kept your existing settings"
	if created {
		status = "Created your settings"
	}
	fmt.Fprintf(stdout, "%s: %s\nDatabase: %s\n", status, paths.ConfigFile(), paths.DatabaseFile())
	return nil
}

func runCheck(ctx context.Context, stdout, stderr io.Writer) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	cfg, err := a.Config()
	if err != nil {
		return err
	}

	// Never log setting values: they describe the user.
	newLogger(stderr, cfg.LogLevel).Debug("settings loaded")
	n, err := a.DB.CountJobs(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Settings are valid.\nDatabase is ready. Jobs saved: %d\n", n)
	return nil
}

func runServe(ctx context.Context, stdout, stderr io.Writer) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	cfg, err := a.Config()
	if err != nil {
		return err
	}
	return web.Serve(ctx, a, newLogger(stderr, cfg.LogLevel), cfg.Port, func(url string) {
		fmt.Fprintf(stdout, "Dashboard: %s\nPress Ctrl+C to stop.\n", url)
	})
}

func newLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}
