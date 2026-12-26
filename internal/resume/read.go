package resume

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

const maxFileSize = 10 << 20 // 10 MiB

// ReadFile returns the text of a resume in PDF, Markdown or plain text.
func ReadFile(ctx context.Context, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("open resume: %w", err)
	}
	if info.Size() > maxFileSize {
		return "", errors.New("the resume file is larger than 10 MB")
	}

	var data []byte
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md":
		data, err = os.ReadFile(path)
	case ".pdf":
		// An absolute path cannot be mistaken for an option.
		if path, err = filepath.Abs(path); err != nil {
			return "", err
		}
		data, err = exec.CommandContext(ctx, "pdftotext", "-layout", path, "-").Output()
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("reading a PDF needs pdftotext; install poppler-utils, or use a .txt or .md file")
		}
	default:
		return "", errors.New("use a .pdf, .md or .txt file")
	}
	if err != nil {
		return "", fmt.Errorf("read resume: %w", err)
	}
	text := strings.TrimSpace(string(data))
	if len(text) < 100 {
		return "", errors.New("the resume has almost no text; a scanned PDF must be converted to text first")
	}
	return text, nil
}

// NotIn lists facts in the resume that do not appear in the original text.
// Claude reads the original, so this catches anything it changed or invented.
func (r Resume) NotIn(original string) []string {
	facts := []string{r.Name, r.Email, r.Phone, r.Location, r.Summary}
	facts = append(facts, r.Links...)
	facts = append(facts, r.Skills...)
	facts = append(facts, r.Other...)
	for _, e := range r.Experience {
		facts = append(facts, e.Company, e.Title, e.Start, e.End)
		facts = append(facts, e.Bullets...)
	}
	for _, p := range r.Projects {
		facts = append(facts, p.Name, p.Link)
		facts = append(facts, p.Bullets...)
	}
	for _, e := range r.Education {
		facts = append(facts, e.School, e.Degree, e.Start, e.End)
	}

	source := letters(original)
	var missing []string
	for _, fact := range facts {
		if !strings.Contains(source, letters(fact)) {
			missing = append(missing, fact)
		}
	}
	return missing
}

// letters keeps only letters and digits, so that line breaks, hyphenation and
// punctuation do not matter when comparing.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' || r == '%' {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}
