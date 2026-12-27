package job

import (
	"regexp"
	"slices"
	"strings"
)

// regions lists the countries in each area that job posts commonly name.
// Unknown places are never used to reject a job, so gaps here are harmless.
var regions = map[string][]string{
	"north america": {"united states", "canada", "mexico"},
	"latam": {"mexico", "brazil", "argentina", "chile", "colombia", "peru", "uruguay", "ecuador", "bolivia",
		"paraguay", "venezuela", "costa rica", "panama", "guatemala", "dominican republic"},
	"eu": {"austria", "belgium", "bulgaria", "croatia", "cyprus", "czech republic", "denmark", "estonia",
		"finland", "france", "germany", "greece", "hungary", "ireland", "italy", "latvia", "lithuania",
		"luxembourg", "malta", "netherlands", "poland", "portugal", "romania", "slovakia", "slovenia", "spain", "sweden"},
	"other europe": {"united kingdom", "switzerland", "norway", "iceland", "ukraine", "serbia", "albania",
		"north macedonia", "bosnia and herzegovina", "montenegro", "moldova", "turkey"},
	"middle east": {"united arab emirates", "saudi arabia", "qatar", "kuwait", "bahrain", "oman", "jordan",
		"lebanon", "israel", "iraq", "turkey", "egypt"},
	"africa": {"south africa", "nigeria", "kenya", "ghana", "egypt", "morocco", "tunisia", "algeria",
		"ethiopia", "uganda", "tanzania", "rwanda", "senegal"},
	"south asia": {"pakistan", "india", "bangladesh", "sri lanka", "nepal"},
	"other asia": {"china", "japan", "south korea", "taiwan", "hong kong", "singapore", "malaysia", "indonesia",
		"philippines", "vietnam", "thailand", "kazakhstan", "uzbekistan", "armenia"},
	"oceania": {"australia", "new zealand"},
}

// groups are larger areas made from the regions above.
var groups = map[string][]string{
	"americas": {"north america", "latam"},
	"europe":   {"eu", "other europe"},
	"asia":     {"south asia", "other asia", "middle east"},
	"apac":     {"south asia", "other asia", "oceania"},
	"emea":     {"eu", "other europe", "middle east", "africa"},
}

var aliases = map[string]string{
	"us": "united states", "usa": "united states", "u.s.": "united states", "united states of america": "united states",
	"uk": "united kingdom", "great britain": "united kingdom", "england": "united kingdom", "scotland": "united kingdom",
	"uae": "united arab emirates", "czechia": "czech republic", "korea": "south korea", "türkiye": "turkey",
	"european union": "eu", "latin america": "latam", "south america": "latam", "western asia": "middle east",
	"asia pacific": "apac", "amer": "americas", "na": "north america", "can": "canada", "mex": "mexico",
	"ksa": "saudi arabia", "bosnia": "bosnia and herzegovina", "the netherlands": "netherlands", "republic of ireland": "ireland", "asia-pacific": "apac",
}

func placeName(s string) string {
	s = strings.Trim(strings.ToLower(s), " -:")
	if full, ok := aliases[s]; ok {
		return full
	}
	return s
}

// countriesIn returns the countries in a place, or nil if it is unknown.
func countriesIn(place string) []string {
	if members, ok := groups[place]; ok {
		var all []string
		for _, region := range members {
			all = append(all, regions[region]...)
		}
		return all
	}
	if members, ok := regions[place]; ok {
		return members
	}
	if KnownCountry(place) {
		return []string{place}
	}
	return nil
}

// KnownCountry reports whether region filtering understands the country.
func KnownCountry(country string) bool {
	country = placeName(country)
	for _, members := range regions {
		if slices.Contains(members, country) {
			return true
		}
	}
	return false
}

// KnownPlace reports whether region filtering understands a place, which can be
// a country or an area such as EMEA.
func KnownPlace(place string) bool { return countriesIn(placeName(place)) != nil }

var (
	placeSeparator = regexp.MustCompile(`[,;/|()]|\s+(?:and|or|&)\s+`)
	placeNoise     = regexp.MustCompile(`(?i)\b(?:only|in|remote|home[ -]based|timezones?|time zones?)\b|\s-\s|-\s*$|^\s*-`)
)

// placesIn splits a location into the places it names.
func placesIn(location string) []string {
	var places []string
	for _, part := range placeSeparator.Split(location, -1) {
		if place := placeName(placeNoise.ReplaceAllString(part, " ")); place != "" {
			places = append(places, place)
		}
	}
	return places
}

// closedTo reports whether a job's location clearly excludes the country. Any
// place it does not recognize, such as a city, gets the benefit of the doubt.
func closedTo(location, country string) bool {
	country = placeName(country)
	if country == "" {
		return false
	}
	found := false
	for _, place := range placesIn(location) {
		countries := countriesIn(place)
		if countries == nil || slices.Contains(countries, country) {
			return false
		}
		found = true
	}
	return found
}
