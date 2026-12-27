package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const appName = "hiregopher"

// Paths holds the private folders used by HireGopher.
type Paths struct {
	ConfigDir string // settings and tokens
	DataDir   string // database, master resume and exports
}

// DefaultPaths returns the user's standard folders. It respects XDG_CONFIG_HOME
// and XDG_DATA_HOME, which Linux uses to relocate them.
func DefaultPaths() (Paths, error) {
	configHome, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("find config folder: %w", err)
	}

	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, fmt.Errorf("find home folder: %w", err)
		}
		dataHome = filepath.Join(home, ".local", "share")
	}
	if !filepath.IsAbs(dataHome) {
		return Paths{}, errors.New("XDG_DATA_HOME must be an absolute path")
	}

	return Paths{
		ConfigDir: filepath.Join(configHome, appName),
		DataDir:   filepath.Join(dataHome, appName),
	}, nil
}

// ConfigFile returns the location of the settings file.
func (p Paths) ConfigFile() string {
	return filepath.Join(p.ConfigDir, "config.json")
}

// ResumeFile returns the location of the master resume.
func (p Paths) ResumeFile() string {
	return filepath.Join(p.DataDir, "resume.json")
}

// LinkedInFile returns the location of the imported LinkedIn profile.
func (p Paths) LinkedInFile() string {
	return filepath.Join(p.DataDir, "linkedin.json")
}

// MailPasswordFile returns the location of the mail password, which the user
// creates.
func (p Paths) MailPasswordFile() string {
	return filepath.Join(p.ConfigDir, "mail-password")
}

// DatabaseFile returns the location of the database.
func (p Paths) DatabaseFile() string {
	return filepath.Join(p.DataDir, "hiregopher.db")
}
