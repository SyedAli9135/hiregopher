package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/SyedAli9135/hiregopher/internal/app"
)

const listLength = 30

func runFetch(ctx context.Context, stdout io.Writer) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()

	failed := 0
	results, err := a.Fetch(ctx)
	if err != nil {
		return err
	}
	for _, r := range results {
		switch {
		case r.Err != nil:
			failed++
			fmt.Fprintf(stdout, "%s: failed: %v\n", r.Source, r.Err)
		case !r.WaitTil.IsZero():
			fmt.Fprintf(stdout, "%s: already checked, next check after %s\n", r.Source, r.WaitTil.Local().Format("Mon 15:04"))
		default:
			fmt.Fprintf(stdout, "%s: %d jobs, %d new\n", r.Source, r.Found, r.Added)
			if r.Invalid > 0 {
				fmt.Fprintf(stdout, "%s: ignored %d incomplete postings\n", r.Source, r.Invalid)
			}
		}
	}
	if failed == len(results) {
		return errors.New("every source failed")
	}
	return nil
}

func runList(ctx context.Context, stdout io.Writer) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	jobs, selection, err := a.NewJobs(ctx)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		fmt.Fprintln(stdout, "No suitable new jobs. Run \"hiregopher fetch\" to look for more.")
		return nil
	}

	shown := jobs[:min(listLength, len(jobs))]
	table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tSCORE\tTITLE\tCOMPANY\tLOCATION\tSOURCE")
	for _, j := range shown {
		score := "-"
		if j.Score != nil {
			score = fmt.Sprintf("%d %s", j.Score.Value, j.Score.Verdict())
		}
		fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\t%s\n",
			j.ID, score, shorten(j.Title, 50), shorten(j.Company, 25), shorten(j.Location, 25), j.Source)
	}
	if err := table.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "\nShowing %d of %d suitable new jobs. Hidden: %d mismatches, %d duplicates.\n",
		len(shown), len(jobs), selection.Mismatched, selection.Duplicates)
	return nil
}

// shorten limits s to n characters.
func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func runAlerts(ctx context.Context, stdout io.Writer, files []string) error {
	a, err := app.Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	var alerts app.Alerts
	if len(files) == 1 {
		alerts, err = a.ImportAlerts(ctx, files[0])
	} else {
		cfg, cfgErr := a.Config()
		if cfgErr != nil {
			return cfgErr
		}
		if cfg.Mail.User == "" {
			return errors.New("no mailbox is set up; follow docs/LINKEDIN.md, or give an email saved as .eml")
		}
		alerts, err = a.FetchAlerts(ctx)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Read %d emails and found %d new jobs.\n", alerts.Emails, alerts.Added)
	if alerts.Ignored > 0 {
		fmt.Fprintf(stdout, "Skipped %d emails that LinkedIn did not send.\n", alerts.Ignored)
	}
	for _, failure := range alerts.Failed {
		fmt.Fprintf(stdout, "Could not read %v\n", failure)
	}
	if alerts.Added > 0 {
		fmt.Fprintln(stdout, "Alert emails have no description. Open a job in the dashboard to paste it.")
	}
	return nil
}
