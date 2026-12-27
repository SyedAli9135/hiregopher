package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/SyedAli9135/hiregopher/internal/mail"
)

// Alerts is the result of reading alert emails.
type Alerts struct {
	Emails  int
	Added   int
	Ignored int // from other senders
	Failed  []error
}

// FetchAlerts gets jobs from the mail folder in the settings. It does nothing
// if no mailbox is set up.
func (a *App) FetchAlerts(ctx context.Context) (Alerts, error) {
	cfg, err := a.Config()
	if err != nil || cfg.Mail.User == "" {
		return Alerts{}, err
	}
	file := a.Paths.MailPasswordFile()
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Alerts{}, fmt.Errorf("save your mail app password in %s first", file)
	}
	if err != nil {
		return Alerts{}, fmt.Errorf("open mail password: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return Alerts{}, fmt.Errorf("other users can read your mail password; run: chmod 600 %s", file)
	}
	password, err := os.ReadFile(file)
	if err != nil {
		return Alerts{}, fmt.Errorf("open mail password: %w", err)
	}
	found, err := mail.Fetch(ctx, mail.Account{
		Server: cfg.Mail.Server, User: cfg.Mail.User, Folder: cfg.Mail.Folder,
		// Google shows app passwords in groups of four letters.
		Password: strings.ReplaceAll(strings.TrimSpace(string(password)), " ", ""),
	})
	if err != nil {
		return Alerts{}, err
	}
	return a.saveAlerts(ctx, found)
}

// ImportAlerts gets jobs from an email saved as .eml, or a folder of them.
func (a *App) ImportAlerts(ctx context.Context, path string) (Alerts, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Alerts{}, fmt.Errorf("open emails: %w", err)
	}
	files := []string{path}
	if info.IsDir() {
		if files, err = filepath.Glob(filepath.Join(path, "*.eml")); err != nil {
			return Alerts{}, err
		}
	}
	if len(files) == 0 {
		return Alerts{}, errors.New("the folder has no .eml files")
	}
	var found mail.Result
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			return Alerts{}, fmt.Errorf("open email: %w", err)
		}
		found.Add(filepath.Base(file), f)
		f.Close()
	}
	return a.saveAlerts(ctx, found)
}

func (a *App) saveAlerts(ctx context.Context, found mail.Result) (Alerts, error) {
	added, err := a.DB.AddJobs(ctx, found.Jobs)
	return Alerts{Emails: found.Emails, Added: added, Ignored: found.Ignored, Failed: found.Failed}, err
}
