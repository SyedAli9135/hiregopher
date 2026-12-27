package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/SyedAli9135/hiregopher/internal/app"
	"github.com/SyedAli9135/hiregopher/internal/config"
)

const (
	serviceFile = "hiregopher.service"
	timerFile   = "hiregopher.timer"
)

const timerUnit = `[Unit]
Description=Find and score new jobs every morning

[Timer]
OnCalendar=*-*-* 09:00
# Catch up after the computer was off.
Persistent=true

[Install]
WantedBy=timers.target
`

func runDaily(ctx context.Context, stdout io.Writer) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	fmt.Fprintln(stdout, "Getting new jobs, then scoring the best ones. This can take a few minutes.")
	added, scored, err := a.RunDaily(ctx)
	fmt.Fprintf(stdout, "Found %d new jobs and scored %d.\n", added, scored)
	return err
}

func runBackup(ctx context.Context, stdout io.Writer) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	path, err := a.Backup(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Saved: %s\nIt contains private details, so store copies safely.\n", path)
	return nil
}

func runRestore(ctx context.Context, stdout io.Writer, file string) error {
	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	previous, err := app.Restore(ctx, paths, file)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Restored your data. What it replaced is saved in %s\nRestart the dashboard if it is open.\n", previous)
	return nil
}

// runSchedule adds or removes a systemd timer that belongs to this user only.
func runSchedule(ctx context.Context, stdout io.Writer, choice string) error {
	if choice != "on" && choice != "off" {
		return errors.New("use \"hiregopher schedule on\" or \"hiregopher schedule off\"")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return errors.New("scheduling needs Linux with systemd; on other systems, run \"hiregopher run\" from your own scheduler")
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(configDir, "systemd", "user")

	if choice == "off" {
		if err := systemctl(ctx, "disable", "--now", timerFile); err != nil {
			return err
		}
		if err := errors.Join(os.Remove(filepath.Join(dir, timerFile)), os.Remove(filepath.Join(dir, serviceFile))); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "The daily run is off.")
		return systemctl(ctx, "daemon-reload")
	}

	program, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, content := range map[string]string{serviceFile: serviceUnit(program, os.Getenv("PATH")), timerFile: timerUnit} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	if err := errors.Join(systemctl(ctx, "daemon-reload"), systemctl(ctx, "enable", "--now", timerFile)); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "New jobs will be found and scored every day at 09:00, using your Claude plan.\nSee the results in the dashboard under \"Your data\". Stop with: hiregopher schedule off")
	return nil
}

// serviceUnit needs the user's PATH, because Claude Code is often installed in
// the home folder, where systemd does not look.
func serviceUnit(program, path string) string {
	quote := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(s) + `"`
	}
	return "[Unit]\nDescription=HireGopher daily run\n\n[Service]\nType=oneshot\n" +
		"Environment=" + quote("PATH="+path) + "\nExecStart=" + strings.ReplaceAll(quote(program), "$", "$$") + " run\n"
}

func systemctl(ctx context.Context, args ...string) error {
	out, err := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
