package source

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

const boardInterval = 12 * time.Hour

var (
	boardID    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	remoteText = regexp.MustCompile(`(?i)\b(?:remote|anywhere|worldwide|global|distributed|home[ -]based)\b`)
)

// Board returns the source for a company's careers page. It supports pages
// hosted by Greenhouse, Lever and Ashby, which offer public job lists. It keeps
// remote jobs, and office jobs whose post offers help with a visa or moving.
func Board(page string) (Source, error) {
	u, err := url.Parse(strings.TrimSpace(page))
	if err != nil || u.Scheme != "https" {
		return Source{}, fmt.Errorf("%q must be a full link that starts with https://", page)
	}
	id, _, _ := strings.Cut(strings.Trim(u.Path, "/"), "/") // a link to a single job works too
	if !boardID.MatchString(id) {
		return Source{}, fmt.Errorf("%q does not name a company", page)
	}

	s := Source{Interval: boardInterval, MayBeEmpty: true}
	switch strings.ToLower(u.Host) {
	case "boards.greenhouse.io", "job-boards.greenhouse.io":
		s.Name = "greenhouse:" + id
		s.URL = "https://boards-api.greenhouse.io/v1/boards/" + id + "/jobs?content=true"
		s.Parse = parseGreenhouse
	case "jobs.lever.co":
		s.Name = "lever:" + id
		s.URL = "https://api.lever.co/v0/postings/" + id + "?mode=json"
		s.Parse = func(data []byte) ([]job.Job, error) { return parseLever(data, companyName(id)) }
	case "jobs.ashbyhq.com":
		s.Name = "ashby:" + id
		s.URL = "https://api.ashbyhq.com/posting-api/job-board/" + id + "?includeCompensation=true"
		s.Parse = func(data []byte) ([]job.Job, error) { return parseAshby(data, companyName(id)) }
	default:
		return Source{}, fmt.Errorf("%q is not a Greenhouse, Lever or Ashby careers page", page)
	}
	return s, nil
}

// companyName makes a readable name from a board ID, because Lever and Ashby
// do not send one.
func companyName(id string) string {
	words := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

func parseGreenhouse(data []byte) ([]job.Job, error) {
	var board struct {
		Jobs []struct {
			ID       int64  `json:"id"`
			URL      string `json:"absolute_url"`
			Title    string `json:"title"`
			Company  string `json:"company_name"`
			Location struct {
				Name string `json:"name"`
			} `json:"location"`
			Published string `json:"first_published"`
			Content   string `json:"content"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &board); err != nil {
		return nil, err
	}
	if board.Jobs == nil {
		return nil, errors.New("the job list is missing")
	}
	var jobs []job.Job
	for _, p := range board.Jobs {
		// The HTML is escaped once more, as text inside HTML.
		description := htmlToText(htmlToText(p.Content))
		location := cleanLine(p.Location.Name)
		// There is no field for remote work, so the words have to show it.
		if !remoteText.MatchString(p.Location.Name + " " + p.Title) {
			if !job.OffersRelocation(description) {
				continue
			}
			location = job.OnSiteLocation(location)
		}
		posted, _ := time.Parse(time.RFC3339, p.Published)
		jobs = append(jobs, job.Job{
			ExternalID: strconv.FormatInt(p.ID, 10), URL: p.URL, Title: cleanLine(p.Title),
			Company: cleanLine(p.Company), Location: location,
			Description: description, PostedAt: posted.UTC(),
		})
	}
	return jobs, nil
}

func parseLever(data []byte, company string) ([]job.Job, error) {
	var postings []struct {
		ID         string `json:"id"`
		URL        string `json:"hostedUrl"`
		Title      string `json:"text"`
		Workplace  string `json:"workplaceType"`
		Country    string `json:"country"`
		CreatedAt  int64  `json:"createdAt"` // milliseconds
		Intro      string `json:"description"`
		Additional string `json:"additional"`
		Categories struct {
			Location     string   `json:"location"`
			AllLocations []string `json:"allLocations"`
		} `json:"categories"`
		Lists []struct {
			Heading string `json:"text"`
			Content string `json:"content"`
		} `json:"lists"`
		Salary struct {
			Min      float64 `json:"min"`
			Max      float64 `json:"max"`
			Currency string  `json:"currency"`
			Interval string  `json:"interval"`
		} `json:"salaryRange"`
	}
	if err := json.Unmarshal(data, &postings); err != nil {
		return nil, err
	}
	var jobs []job.Job
	for _, p := range postings {
		parts := []string{htmlToText(p.Intro)}
		for _, l := range p.Lists {
			parts = append(parts, cleanLine(l.Heading), htmlToText(l.Content))
		}
		parts = append(parts, htmlToText(p.Additional))
		description := joinLines(parts)
		remote := p.Workplace == "remote"
		if !remote && !job.OffersRelocation(description) {
			continue
		}
		salary := ""
		if p.Salary.Max > 0 {
			salary = strings.TrimSpace(fmt.Sprintf("%s %.0f - %.0f %s", p.Salary.Currency, p.Salary.Min, p.Salary.Max,
				strings.ReplaceAll(p.Salary.Interval, "-", " ")))
		}
		locations := p.Categories.AllLocations
		if len(locations) == 0 {
			locations = []string{p.Categories.Location}
		}
		jobs = append(jobs, job.Job{
			ExternalID: p.ID, URL: p.URL, Title: cleanLine(p.Title), Company: company,
			Location: boardLocation(remote, locations, []string{p.Country}), Salary: salary,
			Description: description, PostedAt: time.UnixMilli(p.CreatedAt).UTC(),
		})
	}
	return jobs, nil
}

func parseAshby(data []byte, company string) ([]job.Job, error) {
	type address struct {
		Postal struct {
			Country string `json:"addressCountry"`
		} `json:"postalAddress"`
	}
	var board struct {
		Jobs []struct {
			ID        string  `json:"id"`
			URL       string  `json:"jobUrl"`
			Title     string  `json:"title"`
			Listed    bool    `json:"isListed"`
			Remote    bool    `json:"isRemote"`
			Workplace string  `json:"workplaceType"`
			Location  string  `json:"location"`
			Address   address `json:"address"`
			Others    []struct {
				Location string  `json:"location"`
				Address  address `json:"address"`
			} `json:"secondaryLocations"`
			Published    string `json:"publishedAt"`
			Description  string `json:"descriptionHtml"`
			Compensation struct {
				Summary string `json:"compensationTierSummary"`
			} `json:"compensation"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &board); err != nil {
		return nil, err
	}
	if board.Jobs == nil {
		return nil, errors.New("the job list is missing")
	}
	var jobs []job.Job
	for _, p := range board.Jobs {
		// Hybrid jobs can be marked as remote too, but they need office days.
		remote := p.Remote && (p.Workplace == "" || p.Workplace == "Remote")
		description := htmlToText(p.Description)
		if !p.Listed || (!remote && !job.OffersRelocation(description)) {
			continue
		}
		locations, countries := []string{p.Location}, []string{p.Address.Postal.Country}
		for _, o := range p.Others {
			locations = append(locations, o.Location)
			countries = append(countries, o.Address.Postal.Country)
		}
		posted, _ := time.Parse(time.RFC3339, p.Published)
		jobs = append(jobs, job.Job{
			ExternalID: p.ID, URL: p.URL, Title: cleanLine(p.Title), Company: company,
			Location: boardLocation(remote, locations, countries), Salary: cleanLine(p.Compensation.Summary),
			Description: description, PostedAt: posted.UTC(),
		})
	}
	return jobs, nil
}

// boardLocation describes where a remote job is open, or where the office is.
func boardLocation(remote bool, locations, countries []string) string {
	if remote {
		return remoteLocation(locations, countries)
	}
	var places []string
	for i, location := range locations {
		place := cleanLine(location)
		if i < len(countries) {
			if country := countryName(countries[i]); country != "" && !strings.Contains(place, country) {
				place = strings.TrimPrefix(place+", "+country, ", ")
			}
		}
		if place != "" && !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	return job.OnSiteLocation(strings.Join(places, "; "))
}

// remoteLocation describes where a remote job is open. A bare city or office
// name says little, so its country is used instead when it is known.
func remoteLocation(locations, countries []string) string {
	var places []string
	for i, location := range locations {
		place := cleanLine(location)
		if i < len(countries) && !remoteText.MatchString(place) && !job.KnownPlace(place) {
			place = cmp.Or(countryName(countries[i]), place)
		}
		if place != "" && !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	return strings.Join(places, "; ")
}

// countryName returns the full name of a country, which can be a common code.
func countryName(s string) string {
	codes := map[string]string{"US": "United States", "GB": "United Kingdom", "CA": "Canada", "DE": "Germany", "FR": "France",
		"ES": "Spain", "NL": "Netherlands", "PL": "Poland", "PT": "Portugal", "IE": "Ireland", "IN": "India", "PK": "Pakistan",
		"BR": "Brazil", "MX": "Mexico", "AU": "Australia", "SG": "Singapore", "JP": "Japan",
		"AE": "United Arab Emirates", "AM": "Armenia", "AZ": "Azerbaijan", "CY": "Cyprus", "KR": "South Korea",
		"MY": "Malaysia", "PH": "Philippines", "RO": "Romania", "RS": "Serbia", "RU": "Russia", "UA": "Ukraine"}
	s = cleanLine(s)
	if len(s) == 2 {
		return codes[strings.ToUpper(s)] // empty if unknown, so the city is shown
	}
	return s
}

func joinLines(parts []string) string {
	parts = slices.DeleteFunc(parts, func(s string) bool { return s == "" })
	return strings.Join(parts, "\n")
}
