package source

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

var remotive = Source{
	Name:     "remotive",
	URL:      "https://remotive.com/api/remote-jobs",
	Interval: 6 * time.Hour,
	Parse:    parseRemotive,
}

func parseRemotive(data []byte) ([]job.Job, error) {
	var feed struct {
		Jobs []struct {
			ID          int64  `json:"id"`
			URL         string `json:"url"`
			Title       string `json:"title"`
			Company     string `json:"company_name"`
			Location    string `json:"candidate_required_location"`
			Salary      string `json:"salary"`
			Description string `json:"description"`
			Published   string `json:"publication_date"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &feed); err != nil {
		return nil, err
	}
	var jobs []job.Job
	for _, p := range feed.Jobs {
		// The date has no time zone, so it is treated as UTC.
		posted, _ := time.Parse("2006-01-02T15:04:05", p.Published)
		jobs = append(jobs, job.Job{
			ExternalID: strconv.FormatInt(p.ID, 10), URL: p.URL,
			Title: cleanLine(p.Title), Company: cleanLine(p.Company),
			Location: cleanLine(p.Location), Salary: cleanLine(p.Salary),
			Description: htmlToText(p.Description), PostedAt: posted,
		})
	}
	return jobs, nil
}

var remoteOK = Source{
	Name:     "remoteok",
	URL:      "https://remoteok.com/api",
	Interval: 6 * time.Hour,
	Parse:    parseRemoteOK,
}

func parseRemoteOK(data []byte) ([]job.Job, error) {
	// The first item is a legal notice. It has no ID, so it is skipped below.
	var feed []struct {
		ID          string `json:"id"`
		URL         string `json:"url"`
		Title       string `json:"position"`
		Company     string `json:"company"`
		Location    string `json:"location"`
		Description string `json:"description"`
		Epoch       int64  `json:"epoch"`
		SalaryMin   int    `json:"salary_min"`
		SalaryMax   int    `json:"salary_max"`
	}
	if err := json.Unmarshal(data, &feed); err != nil {
		return nil, err
	}
	var jobs []job.Job
	for _, p := range feed {
		if p.ID == "" {
			continue
		}
		j := job.Job{
			ExternalID: p.ID, URL: p.URL,
			Title: cleanLine(fixEncoding(p.Title)), Company: cleanLine(fixEncoding(p.Company)),
			Location:    cleanLine(fixEncoding(p.Location)),
			Description: htmlToText(fixEncoding(p.Description)),
		}
		if p.SalaryMin > 0 && p.SalaryMax > 0 {
			j.Salary = fmt.Sprintf("$%d - $%d", p.SalaryMin, p.SalaryMax)
		}
		if p.Epoch > 0 {
			j.PostedAt = time.Unix(p.Epoch, 0).UTC()
		}
		jobs = append(jobs, j)
	}
	return jobs, nil
}

var weWorkRemotely = Source{
	Name:     "weworkremotely",
	URL:      "https://weworkremotely.com/remote-jobs.rss",
	Interval: 6 * time.Hour,
	Parse:    parseWeWorkRemotely,
}

func parseWeWorkRemotely(data []byte) ([]job.Job, error) {
	var feed struct {
		Items []struct {
			Title       string `xml:"title"` // "Company: Job title"
			Region      string `xml:"region"`
			Description string `xml:"description"`
			Published   string `xml:"pubDate"`
			GUID        string `xml:"guid"` // link to the posting
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, err
	}
	var jobs []job.Job
	for _, p := range feed.Items {
		company, title, ok := strings.Cut(p.Title, ": ")
		if !ok {
			company, title = "", p.Title
		}
		posted, _ := time.Parse(time.RFC1123Z, p.Published)
		jobs = append(jobs, job.Job{
			ExternalID: p.GUID, URL: p.GUID,
			Title: cleanLine(title), Company: cleanLine(company),
			Location:    cleanLine(p.Region),
			Description: htmlToText(p.Description), PostedAt: posted.UTC(),
		})
	}
	return jobs, nil
}
