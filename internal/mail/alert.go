// Package mail turns job alert emails into jobs. It only ever reads email.
package mail

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

const (
	maxEmail = 5 << 20 // 5 MiB
	maxDepth = 5       // of parts inside parts
)

var (
	// ErrNotAlert means that an email is not from LinkedIn.
	ErrNotAlert = errors.New("not an email from LinkedIn")
	// ErrNoJobs means that LinkedIn sent it, but no job could be read.
	ErrNoJobs = errors.New("no jobs found in this email; its layout may have changed")

	jobLink = regexp.MustCompile(`linkedin\.com/(?:comm/)?jobs/view/(?:[^/?\s]*-)?(\d{6,})`)
	// Lines and buttons around a job that do not describe it.
	noise = regexp.MustCompile(`(?i)^(?:view (?:job|all jobs).*|see all jobs.*|apply(?: now| with .*)?|easy apply|actively (?:hiring|recruiting)|this company is actively .*|be an early applicant|promoted|fast growing|new|save|\d+\+? .*(?:connection|alum|applicant|school|new jobs?).*|[-=_*·•\s]+)$`)
)

// Parse returns the jobs in a LinkedIn job alert. The sender can be faked, so
// links are rebuilt from the job number and never copied from the email.
func Parse(r io.Reader) ([]job.Job, error) {
	m, err := mail.ReadMessage(io.LimitReader(r, maxEmail))
	if err != nil {
		return nil, fmt.Errorf("read email: %w", err)
	}
	from, err := mail.ParseAddress(m.Header.Get("From"))
	if err != nil || !fromLinkedIn(from.Address) {
		return nil, ErrNotAlert
	}
	var text, page strings.Builder
	if err := collect(m.Header.Get("Content-Type"), m.Header.Get("Content-Transfer-Encoding"), m.Body, &text, &page, 0); err != nil {
		return nil, fmt.Errorf("read email: %w", err)
	}
	jobs := fromText(text.String())
	if len(jobs) == 0 {
		jobs = fromHTML(page.String())
	}
	if len(jobs) == 0 {
		return nil, ErrNoJobs
	}
	return jobs, nil
}

func fromLinkedIn(address string) bool {
	_, domain, _ := strings.Cut(strings.ToLower(address), "@")
	return domain == "linkedin.com" || strings.HasSuffix(domain, ".linkedin.com")
}

// collect gathers the plain text and HTML parts of an email.
func collect(contentType, encoding string, body io.Reader, text, page *strings.Builder, depth int) error {
	if depth > maxDepth {
		return errors.New("too many nested parts")
	}
	kind, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		kind = "text/plain" // the default for emails
	}
	if strings.HasPrefix(kind, "multipart/") {
		parts := multipart.NewReader(body, params["boundary"])
		for {
			p, err := parts.NextRawPart()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := collect(p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"), p, text, page, depth+1); err != nil {
				return err
			}
		}
	}
	var out *strings.Builder
	switch kind {
	case "text/plain":
		out = text
	case "text/html":
		out = page
	default:
		return nil // attachments and pictures
	}
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	}
	data, err := io.ReadAll(body)
	out.WriteString(strings.ToValidUTF8(string(data), "") + "\n")
	return err
}

// fromText reads the plain text part. Each job is a block of lines with the
// title, company and place, followed by its link.
func fromText(text string) []job.Job {
	var jobs []job.Job
	var block []string
	ended := false // an empty line was seen after the block
	for line := range strings.Lines(text) {
		line = clean(line)
		if id := jobLink.FindStringSubmatch(line); id != nil {
			jobs = add(jobs, id[1], block)
			block = nil
			continue
		}
		if line == "" {
			ended = true
			continue
		}
		if noise.MatchString(line) || strings.Contains(line, "://") {
			continue
		}
		if ended {
			block, ended = nil, false
		}
		block = append(block, line)
	}
	return jobs
}

// fromHTML reads the HTML part. The text of a job's first link is its title,
// and the text after it names the company and place.
func fromHTML(page string) []job.Job {
	var jobs []job.Job
	var id string
	var block []string
	finish := func() {
		if id != "" {
			jobs = add(jobs, id, block)
		}
		block = nil
	}
	hidden := 0 // greater than zero inside <style>, <script> or <title>
	tokens := html.NewTokenizer(strings.NewReader(page))
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			finish()
			return jobs
		}
		token := tokens.Token()
		skipped := slices.Contains([]string{"style", "script", "title"}, token.Data)
		switch kind {
		case html.StartTagToken:
			if skipped {
				hidden++
			}
			for _, a := range token.Attr {
				if token.Data != "a" || a.Key != "href" {
					continue
				}
				if found := jobLink.FindStringSubmatch(a.Val); found != nil && found[1] != id {
					finish()
					id = found[1]
				}
			}
		case html.EndTagToken:
			if skipped {
				hidden = max(0, hidden-1)
			}
		case html.TextToken:
			if line := clean(token.Data); hidden == 0 && id != "" && line != "" && !noise.MatchString(line) {
				block = append(block, line)
			}
		}
	}
}

// add saves a job unless it is repeated or has no title. The company and place
// can share a line, as in "Example Ltd · Berlin, Germany".
func add(jobs []job.Job, id string, block []string) []job.Job {
	if len(block) == 0 || slices.ContainsFunc(jobs, func(j job.Job) bool { return j.ExternalID == id }) {
		return jobs
	}
	j := job.Job{Source: job.SourceLinkedIn, ExternalID: id, URL: "https://www.linkedin.com/jobs/view/" + id + "/", Title: block[0]}
	if len(block) > 1 {
		company, place, together := strings.Cut(block[1], " · ")
		j.Company = company
		if together {
			j.Location = place
		} else if len(block) > 2 {
			j.Location = block[2]
		}
	}
	return append(jobs, j)
}

// clean returns one tidy line without invisible characters.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == '\u00a0':
			return ' '
		case r < ' ' || r == 0x7f || (r >= 0x80 && r < 0xa0) || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2060 && r <= 0x2069) || r == 0xfeff || r == 0x34f || r == 0xad:
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
