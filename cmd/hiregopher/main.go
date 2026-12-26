// Command hiregopher is a local-first remote job search assistant.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/SyedAli9135/hiregopher/internal/config"
	"github.com/SyedAli9135/hiregopher/internal/store"
)

const usage = `HireGopher helps you find and prepare for remote jobs.

Usage:
  hiregopher <command>

Commands:
  init    Create your private folders, settings and database
  check   Check that your settings and database are ready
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
	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	cfg, err := config.Load(paths.ConfigFile())
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("no settings found; run \"hiregopher init\" first")
	}
	if err != nil {
		return err
	}

	// Never log setting values: they describe the user.
	newLogger(stderr, cfg.LogLevel).Debug("settings loaded", "path", paths.ConfigFile())
	fmt.Fprintln(stdout, "Settings are valid.")

	// Opening would create a missing database, so look for the file first.
	if _, err := os.Stat(paths.DatabaseFile()); errors.Is(err, fs.ErrNotExist) {
		return errors.New("no database found; run \"hiregopher init\" first")
	}
	db, err := store.Open(ctx, paths.DatabaseFile())
	if err != nil {
		return err
	}
	defer db.Close()
	n, err := db.CountJobs(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Database is ready. Jobs saved: %d\n", n)
	return nil
}

func newLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}
