// Package config manages the user's settings and private folders.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"time"
)

const (
	privateDir  fs.FileMode = 0o700 // only the user can open the folder
	privateFile fs.FileMode = 0o600 // only the user can read or write the file
)

// Config contains all user settings.
type Config struct {
	LogLevel slog.Level `json:"log_level"`
	Search   Search     `json:"search"`
}

// Search describes the jobs the user wants. Empty values mean "no preference".
type Search struct {
	Roles           []string `json:"roles"`
	YearsExperience int      `json:"years_experience"`
	Country         string   `json:"country"`
	TimeZone        string   `json:"time_zone"`
	MinSalaryUSD    int      `json:"min_salary_usd"` // per year
	ExcludeKeywords []string `json:"exclude_keywords"`
}

// Default returns the settings written by the init command.
func Default() Config {
	return Config{
		LogLevel: slog.LevelInfo,
		Search:   Search{Roles: []string{}, ExcludeKeywords: []string{}},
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
