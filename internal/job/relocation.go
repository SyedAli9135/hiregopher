package job

import (
	"regexp"
	"slices"
	"strings"
)

// onSite marks the location of a job that needs office days.
const onSite = "On-site: "

// OnSiteLocation describes where the office of a job is.
func OnSiteLocation(place string) string { return onSite + place }

// OnSite reports whether the job needs office days.
func (j Job) OnSite() bool { return strings.HasPrefix(j.Location, onSite) }

// Each pattern stays within one sentence, so unrelated words do not combine.
var (
	relocationOffer = regexp.MustCompile(`(?i)\b(?:visas?|immigration|relocation|work permits?)\b[^.\n]{0,60}\b(?:sponsor\w*|support\w*|assist\w*|packages?|help|provided|available|offer\w*|cover\w*|bonus|allowance|budget)\b` +
		`|\b(?:sponsor\w*|support|assist\w*|help|offer|provide|cover)\b[^.\n]{0,40}\b(?:visas?|relocation|work permits?|relocat(?:e|ing))\b`)
	relocationRefusal = regexp.MustCompile(`(?i)(?:\b(?:not|no|unable|cannot|without|neither)\b|n['’]t\b)[^.\n]{0,70}\b(?:sponsor\w*|visas?|relocation)\b` +
		`|\b(?:sponsorship|visas?|relocation)\b[^.\n]{0,50}(?:\b(?:not|unavailable)\b|n['’]t\b)`)
)

// OffersRelocation reports whether a job post offers help with a visa or with
// moving. It is a guess from the words used. A refusal anywhere wins, because
// a wrong yes costs the user more time than a missed job.
func OffersRelocation(description string) bool {
	return relocationOffer.MatchString(description) && !relocationRefusal.MatchString(description)
}

// canRelocateFor reports whether the user would move for this job and the
// company offers to help.
func (s Search) canRelocateFor(j Job) bool {
	if len(s.RelocateTo) == 0 {
		return false
	}
	named := countriesNamed(strings.TrimPrefix(j.Location, onSite))
	if named == nil {
		return OffersRelocation(j.Description) // an unknown place, such as a city, may be fine
	}
	for _, place := range s.RelocateTo {
		for _, country := range countriesIn(placeName(place)) {
			if slices.Contains(named, country) {
				return OffersRelocation(j.Description)
			}
		}
	}
	return false
}

// countriesNamed returns every country a location clearly includes.
func countriesNamed(location string) []string {
	var all []string
	for _, place := range placesIn(location) {
		all = append(all, countriesIn(place)...)
	}
	return all
}
