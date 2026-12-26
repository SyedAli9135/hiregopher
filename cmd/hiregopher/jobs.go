package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"text/tabwriter"

	"github.com/SyedAli9135/hiregopher/internal/source"
)

const listLength = 30

func runFetch(ctx context.Context, stdout io.Writer) error {
	_, db, err := openApp(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	failed := 0
	results := source.FetchAll(ctx, http.DefaultClient, db, source.All())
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
	cfg, db, err := openApp(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	jobs, err := db.ListJobs(ctx)
	if err != nil {
		return err
	}
	if len(jobs) == 0 {
		fmt.Fprintln(stdout, "No jobs yet. Run \"hiregopher fetch\" first.")
		return nil
	}

	selected := cfg.Search.Select(jobs)
	shown := selected.Jobs[:min(listLength, len(selected.Jobs))]
	table := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tTITLE\tCOMPANY\tLOCATION\tSOURCE")
	for _, j := range shown {
		fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\n",
			j.ID, shorten(j.Title, 50), shorten(j.Company, 25), shorten(j.Location, 25), j.Source)
	}
	if err := table.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "\nShowing %d of %d suitable jobs. Hidden: %d mismatches, %d duplicates.\n",
		len(shown), len(selected.Jobs), selected.Mismatched, selected.Duplicates)
	return nil
}

// shorten limits s to n characters.
func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
