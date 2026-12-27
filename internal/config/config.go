// Package config manages the user's settings and private folders.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
	"github.com/SyedAli9135/hiregopher/internal/source"
)

const (
	privateDir  fs.FileMode = 0o700 // only the user can open the folder
	privateFile fs.FileMode = 0o600 // only the user can read or write the file
)

// Config contains all user settings.
type Config struct {
	LogLevel slog.Level `json:"log_level"`
	Port     int        `json:"port"` // where the dashboard is opened
	Search   job.Search `json:"search"`

	// Companies are links to careers pages on Greenhouse, Lever or Ashby.
	Companies []string `json:"companies"`

	AI AI `json:"ai"`

	Mail Mail `json:"mail"`
}

// Mail is where job alert emails arrive. It is off while User is empty. The
// password is kept apart, in the file named by Paths.MailPasswordFile.
type Mail struct {
	Server string `json:"server"` // host and port
	User   string `json:"user"`
	Folder string `json:"folder"` // a folder or label with job alerts only
}

// AI controls how Claude is used.
type AI struct {
	Model           string `json:"model"`              // a Claude Code model name
	MaxScoresPerRun int    `json:"max_scores_per_run"` // limits usage
}

// Default returns the settings written by the init command.
func Default() Config {
	return Config{
		LogLevel: slog.LevelInfo,
		Port:     8787,
		Search:   job.Search{Roles: []string{}, RelocateTo: []string{}, ExcludeKeywords: []string{}},
		// A start for the user's own list. Each had remote engineering jobs open
		// to several regions on 2026-12-26.
		Companies: []string{
			"https://job-boards.greenhouse.io/canonical",
			"https://job-boards.greenhouse.io/consensys",
			"https://job-boards.greenhouse.io/gitlab",
			"https://job-boards.greenhouse.io/mozilla",
			"https://job-boards.greenhouse.io/planetscale",
			"https://job-boards.greenhouse.io/sourcegraph91",
			"https://job-boards.greenhouse.io/twilio",
			"https://job-boards.greenhouse.io/wikimedia",
			"https://jobs.lever.co/offchainlabs",
			"https://jobs.lever.co/smart-working-solutions",
			"https://jobs.lever.co/xsolla",
			"https://jobs.ashbyhq.com/buffer",
			"https://jobs.ashbyhq.com/posthog",
			"https://jobs.ashbyhq.com/railway",
			"https://jobs.ashbyhq.com/supabase",
			"https://jobs.ashbyhq.com/zapier",
		},
		AI:   AI{Model: "sonnet", MaxScoresPerRun: 25},
		Mail: Mail{Server: "imap.gmail.com:993", Folder: "job-alerts"},
	}
}

// Validate reports every invalid setting at once.
func (c Config) Validate() error {
	var errs []error
	if c.Search.YearsExperience < 0 {
		errs = append(errs, errors.New("search.years_experience cannot be negative"))
	}
	if c.Search.MinSalaryUSD < 0 {
		errs = append(errs, errors.New("search.min_salary_usd cannot be negative"))
	}
	if _, err := time.LoadLocation(c.Search.TimeZone); err != nil {
		errs = append(errs, errors.New("search.time_zone must be a name such as Europe/London"))
	}
	if c.Port < 1024 || c.Port > 65535 {
		errs = append(errs, errors.New("port must be between 1024 and 65535"))
	}
	if c.AI.Model == "" || strings.HasPrefix(c.AI.Model, "-") {
		errs = append(errs, errors.New("ai.model must be a Claude model name such as sonnet"))
	}
	if c.AI.MaxScoresPerRun < 1 || c.AI.MaxScoresPerRun > 200 {
		errs = append(errs, errors.New("ai.max_scores_per_run must be between 1 and 200"))
	}
	if c.Search.Country != "" && !job.KnownCountry(c.Search.Country) {
		errs = append(errs, errors.New("search.country is not recognized; use the full English name, or leave it empty"))
	}
	for _, place := range c.Search.RelocateTo {
		if !job.KnownPlace(place) {
			errs = append(errs, fmt.Errorf("search.relocate_to: %q is not recognized; use a country or an area such as Europe", place))
		}
	}
	if c.Mail.User != "" {
		if _, _, err := net.SplitHostPort(c.Mail.Server); err != nil {
			errs = append(errs, errors.New("mail.server must be a host and port such as imap.gmail.com:993"))
		}
		if c.Mail.Folder == "" || strings.EqualFold(c.Mail.Folder, "inbox") {
			errs = append(errs, errors.New("mail.folder must be a separate folder for job alerts, not the inbox"))
		}
	}
	for _, page := range c.Companies {
		if _, err := source.Board(page); err != nil {
			errs = append(errs, fmt.Errorf("companies: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Load reads and validates the settings file. Unknown settings are rejected so
// that spelling mistakes are not silently ignored.
func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open settings: %w", err)
	}
	defer f.Close()

	cfg := Default()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("read settings in %s: %w", path, err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("read settings in %s: unexpected content after the settings", path)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("check settings in %s: %w", path, err)
	}
	return cfg, nil
}

// Init creates the private folders and a default settings file. Existing
// settings are kept, so it is safe to run again. It reports whether a new
// settings file was created.
func Init(p Paths) (created bool, err error) {
	for _, dir := range []string{p.ConfigDir, p.DataDir} {
		if err := os.MkdirAll(dir, privateDir); err != nil {
			return false, fmt.Errorf("create folder: %w", err)
		}
		// MkdirAll does not change a folder that already exists.
		if err := os.Chmod(dir, privateDir); err != nil {
			return false, fmt.Errorf("protect folder: %w", err)
		}
	}

	data, err := json.MarshalIndent(Default(), "", "  ")
	if err != nil {
		return false, fmt.Errorf("encode settings: %w", err)
	}

	// O_EXCL makes this fail, rather than overwrite, if the file exists.
	f, err := os.OpenFile(p.ConfigFile(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, privateFile)
	if errors.Is(err, fs.ErrExist) {
		if err := os.Chmod(p.ConfigFile(), privateFile); err != nil {
			return false, fmt.Errorf("protect settings: %w", err)
		}
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create settings: %w", err)
	}
	_, writeErr := f.Write(append(data, '\n'))
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return false, fmt.Errorf("write settings: %w", err)
	}
	return true, nil
}
