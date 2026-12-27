// Package linkedin reads the profile that the user downloads from LinkedIn. It
// never contacts LinkedIn.
package linkedin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/resume"
)

const maxCSV = 10 << 20 // 10 MiB

// Profile is the text of the user's LinkedIn profile, with its latest review.
type Profile struct {
	Text       string    `json:"text"`
	ImportedAt time.Time `json:"imported_at"`
	Review     *Review   `json:"review"`
}

// Review contains suggestions that the user can copy into LinkedIn.
type Review struct {
	Headline   string     `json:"headline"`
	About      string     `json:"about"`
	Experience []Position `json:"experience"`
	Skills     []string   `json:"skills"`     // to add, from the master resume
	Mismatches []string   `json:"mismatches"` // between the profile and the resume
	Tips       []string   `json:"tips"`

	Model         string    `json:"model"`
	PromptVersion string    `json:"prompt_version"`
	ReviewedAt    time.Time `json:"reviewed_at"`
}

// Position is a better description for one job.
type Position struct {
	Ref  string `json:"ref"` // the job in the master resume, such as "E1"
	Text string `json:"text"`
}

// exported lists the parts of the data export that are used. Everything else,
// such as messages and connections, is never read.
var exported = []struct {
	file    string
	columns []string
}{
	{"Profile.csv", []string{"Headline", "Summary", "Industry", "Geo Location"}},
	{"Positions.csv", []string{"Title", "Company Name", "Location", "Started On", "Finished On", "Description"}},
	{"Projects.csv", []string{"Title", "Started On", "Finished On", "Description"}},
	{"Education.csv", []string{"School Name", "Degree Name", "Start Date", "End Date", "Notes"}},
	{"Certifications.csv", []string{"Name", "Authority", "Started On", "Finished On"}},
	{"Languages.csv", []string{"Name", "Proficiency"}},
	{"Skills.csv", []string{"Name"}},
}

// Contact details are not needed to review a profile.
var contactDetails = regexp.MustCompile(`(?i)[\w.+-]+@[\w-]+\.[\w.-]+|\+\d[\d\s().-]{7,}\d`)

// ReadFile returns the profile text from the ZIP file of LinkedIn's data export
// or from a profile saved as PDF.
func ReadFile(ctx context.Context, path string) (Profile, error) {
	var text string
	var err error
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		text, err = readExport(path)
	} else {
		text, err = resume.ReadFile(ctx, path)
	}
	if err != nil {
		return Profile{}, fmt.Errorf("read LinkedIn profile: %w", err)
	}
	return Profile{Text: contactDetails.ReplaceAllString(text, "(removed)"), ImportedAt: time.Now()}, nil
}

func readExport(path string) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()
	var out strings.Builder
	for _, part := range exported {
		at := slices.IndexFunc(z.File, func(f *zip.File) bool { return filepath.Base(f.Name) == part.file })
		if at < 0 {
			continue // an export has only the parts the user has filled in
		}
		rows, err := readCSV(z.File[at], part.columns)
		if err != nil {
			return "", fmt.Errorf("%s: %w", part.file, err)
		}
		fmt.Fprintf(&out, "%s\n%s\n", strings.ToUpper(strings.TrimSuffix(part.file, ".csv")), strings.Join(rows, "\n"))
	}
	if out.Len() == 0 {
		return "", errors.New("the file has no profile data; request the export again and include your profile")
	}
	return out.String(), nil
}

func readCSV(f *zip.File, columns []string) ([]string, error) {
	in, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	data, err := io.ReadAll(io.LimitReader(in, maxCSV+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxCSV {
		return nil, errors.New("the file is too large")
	}
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}
	var rows []string
	for _, record := range records[1:] {
		var parts []string
		for _, column := range columns {
			// Columns are found by name, because LinkedIn may add or move them.
			at := slices.Index(records[0], column)
			if at >= 0 && at < len(record) && strings.TrimSpace(record[at]) != "" {
				parts = append(parts, column+": "+strings.TrimSpace(record[at]))
			}
		}
		rows = append(rows, "- "+strings.Join(parts, "; "))
	}
	return rows, nil
}

// ErrNoProfile means that no profile has been imported.
var ErrNoProfile = errors.New("no LinkedIn profile yet; run \"hiregopher linkedin <file>\" first")

// Load reads the imported profile, or returns ErrNoProfile.
func Load(path string) (Profile, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Profile{}, ErrNoProfile
	}
	if err != nil {
		return Profile{}, fmt.Errorf("open LinkedIn profile: %w", err)
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return Profile{}, fmt.Errorf("read LinkedIn profile: %w", err)
	}
	return p, nil
}

// Save replaces the imported profile.
func Save(path string, p Profile) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	// Write a temporary file first, so a crash cannot leave half a profile.
	// CreateTemp makes a file that only the user can read.
	f, err := os.CreateTemp(filepath.Dir(path), "linkedin-*.tmp")
	if err != nil {
		return fmt.Errorf("save LinkedIn profile: %w", err)
	}
	_, writeErr := f.Write(append(data, '\n'))
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return fmt.Errorf("save LinkedIn profile: %w", err)
	}
	return os.Rename(f.Name(), path)
}
