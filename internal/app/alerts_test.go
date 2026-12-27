package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const alertEmail = "From: jobs@linkedin.com\r\nContent-Type: text/plain\r\n\r\nGo Developer\nExample Ltd\nBerlin, Germany\n" +
	"View job: https://www.linkedin.com/comm/jobs/view/4000000001?x=1\n"

func TestImportAlerts(t *testing.T) {
	a, _ := testApp(t, `{"search":{"country":"Pakistan"}}`)
	dir := t.TempDir()
	for name, content := range map[string]string{
		"1.eml": alertEmail, "2.eml": alertEmail, // the same job twice
		"3.eml": "From: jobs@linkedin.com\r\n\r\nWelcome", "4.eml": "From: a@example.com\r\n\r\nHello",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := a.ImportAlerts(t.Context(), dir)
	if err != nil || got.Emails != 4 || got.Added != 1 || got.Ignored != 1 || len(got.Failed) != 1 {
		t.Fatalf("ImportAlerts() = %+v, %v", got, err)
	}
	if again, err := a.ImportAlerts(t.Context(), dir); err != nil || again.Added != 0 {
		t.Errorf("second import = %+v, %v", again, err)
	}

	// The alert's place is kept, and Claude waits for a description.
	jobs, _, err := a.NewJobs(t.Context())
	if err != nil || len(jobs) != 1 || !jobs[0].NoText {
		t.Fatalf("NewJobs() = %+v, %v", jobs, err)
	}
	id := jobs[0].ID
	if _, err := a.ScoreOne(t.Context(), id); !errors.Is(err, ErrNoText) {
		t.Errorf("score without text: %v", err)
	}
	if _, err := a.Draft(t.Context(), id); !errors.Is(err, ErrNoText) {
		t.Errorf("draft without text: %v", err)
	}
	if err := a.DB.SetDescription(t.Context(), id, "Write Go"); err != nil {
		t.Fatal(err)
	}
	if err := a.DB.SetDescription(t.Context(), id, "Replaced"); err == nil {
		t.Error("an existing description was replaced")
	}
	if j, err := a.DB.Job(t.Context(), id); err != nil || j.NoText || j.Description != "Write Go" {
		t.Errorf("job = %+v, %v", j, err)
	}
}

func TestMailPasswordMustBePrivate(t *testing.T) {
	a, _ := testApp(t, `{"mail":{"user":"me","server":"127.0.0.1:1"}}`)
	if _, err := a.FetchAlerts(t.Context()); err == nil || !strings.Contains(err.Error(), "app password") {
		t.Errorf("without a password: %v", err)
	}
	if err := os.WriteFile(a.Paths.MailPasswordFile(), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(a.Paths.MailPasswordFile(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.FetchAlerts(t.Context()); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("with a readable password: %v", err)
	}
}
