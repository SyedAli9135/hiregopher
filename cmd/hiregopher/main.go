// Command hiregopher is a local-first remote job search assistant.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"

	"github.com/SyedAli9135/hiregopher/internal/config"
)

const usage = `HireGopher helps you find and prepare for remote jobs.

Usage:
  hiregopher <command>

Commands:
  init    Create your private folders and settings file
  check   Check that your settings are valid
  help    Show this help
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// run holds the program logic. Keeping it apart from main lets tests call it.
// Results go to stdout and logs go to stderr.
func run(args []string, stdout, stderr io.Writer) error {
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
		return runInit(stdout)
	case "check":
		return runCheck(stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q; run \"hiregopher help\"", args[0])
	}
}

func runInit(stdout io.Writer) error {
	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	created, err := config.Init(paths)
	if err != nil {
		return err
	}

	status := "Kept your existing settings"
	if created {
		status = "Created your settings"
	}
	fmt.Fprintf(stdout, "%s: %s\nData folder: %s\n", status, paths.ConfigFile(), paths.DataDir)
	return nil
}

func runCheck(stdout, stderr io.Writer) error {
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
	return nil
}

func newLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}
