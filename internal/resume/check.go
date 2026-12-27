package resume

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Warning points at a claim that the master resume does not support.
type Warning struct {
	Where string // for example "Cover letter"
	Text  string // the sentence or line to check
	Words []string
}

// Posting is the part of a job post used when checking a draft.
type Posting struct {
	Title, Company, Description string
}

var (
	checkToken  = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{N}+#.%'’-]*`)
	sentenceEnd = regexp.MustCompile(`[.!?:]\s+|\n+`)
	firstPerson = regexp.MustCompile(`(?i)\b(?:i|my|me|we|our)\b`)
	hasDigit    = regexp.MustCompile(`\d`)
)

var numberWords = map[string]string{
	"two": "2", "three": "3", "four": "4", "five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9",
	"ten": "10", "eleven": "11", "twelve": "12", "fifteen": "15", "twenty": "20", "thirty": "30", "fifty": "50",
	"hundred": "100", "hundreds": "100", "thousand": "1000", "thousands": "1000", "million": "1000000",
	"millions": "1000000", "dozen": "12", "dozens": "12", "double": "2x", "doubled": "2x", "tripled": "3x",
}

// claimWords are lower-case words that claim a rank, degree or certificate.
var claimWords = []string{
	"senior", "lead", "led", "principal", "staff", "head", "manager", "managed", "architect", "director", "founder",
	"expert", "certified", "certification", "degree", "bachelor", "bachelors", "bsc", "master",
	"masters", "msc", "mba", "phd", "doctorate", "graduate", "award", "awards",
}

// plainWords are capitalized without being a claim.
var plainWords = []string{"i", "i'm", "i've", "i'd", "i'll", "dear", "hello", "hi", "hiring", "team", "english"}

// Check returns every statement in the draft with a number, name, rank or
// technology that the master resume does not contain. It cannot notice every
// exaggeration, so the user must still read the draft.
func (d Draft) Check(r Resume, p Posting) []Warning {
	facts := tokenSet(r.Text() + " " + r.Name)
	jobNames := tokenSet(p.Company + " " + p.Title)
	jobTerms := namesIn(p.Description)
	jobText := tokenSet(p.Description)

	var warnings []Warning
	check := func(where, text string, allowed ...map[string]bool) {
		for _, sentence := range splitSentences(text) {
			if words := unsupported(sentence, jobTerms, allowed...); len(words) > 0 {
				warnings = append(warnings, Warning{Where: where, Text: sentence, Words: words})
			}
		}
	}

	check("Summary", d.Summary, facts)
	for _, s := range slices.Concat(d.Experience, d.Projects) {
		// A line may only use numbers and names from its own job or project,
		// so a result cannot move from one employer to another.
		original, _ := r.bullets(s.Ref)
		own := tokenSet(strings.Join(original, " "))
		where := "Project"
		if e, ok := r.Job(s.Ref); ok {
			own = tokenSet(strings.Join(original, " ") + " " + e.Company + " " + e.Title)
			where = e.Company
		} else if p, ok := r.Project(s.Ref); ok {
			own = tokenSet(strings.Join(original, " ") + " " + p.Name)
			where = p.Name
		}
		for _, b := range s.Bullets {
			check(where, b.Text, own)
		}
	}
	for _, sentence := range splitSentences(d.CoverLetter) {
		if firstPerson.MatchString(sentence) {
			check("Cover letter", sentence, facts, jobNames)
		} else {
			// This sentence is about the employer, so it may repeat the post.
			check("Cover letter", sentence, facts, jobNames, jobText)
		}
	}
	for _, a := range d.Answers {
		if !strings.Contains(a.Answer, "TODO") { // the user must still write these
			check("Answer", a.Answer, facts, jobNames)
		}
	}
	return warnings
}

// CheckText does the same for any text about the user, such as a message.
func (r Resume) CheckText(where, text string, p Posting) []Warning {
	facts, jobNames := tokenSet(r.Text()+" "+r.Name), tokenSet(p.Company+" "+p.Title)
	jobTerms := namesIn(p.Description)
	var warnings []Warning
	for _, sentence := range splitSentences(text) {
		if words := unsupported(sentence, jobTerms, facts, jobNames); len(words) > 0 {
			warnings = append(warnings, Warning{Where: where, Text: sentence, Words: words})
		}
	}
	return warnings
}

// unsupported returns the words of a sentence that make a claim and are in
// none of the allowed sets.
func unsupported(sentence string, jobTerms map[string]bool, allowed ...map[string]bool) []string {
	var found []string
	for i, raw := range checkToken.FindAllString(sentence, -1) {
		raw = strings.TrimRight(raw, ".'’-") // the end of a sentence
		word := normalToken(raw)
		_, isNumber := numberWords[strings.ToLower(raw)]
		name := isName(raw) && (i > 0 || hasInnerCapital(raw))
		claim := isNumber || hasDigit.MatchString(raw) || name || slices.Contains(claimWords, word) || jobTerms[word]
		if !claim || slices.Contains(plainWords, word) || slices.Contains(found, raw) {
			continue
		}
		if !slices.ContainsFunc(allowed, func(set map[string]bool) bool { return set[word] }) {
			found = append(found, raw)
		}
	}
	return found
}

// namesIn returns the names and technologies in a job post, which are the
// words most likely to be copied into a draft without evidence.
func namesIn(text string) map[string]bool {
	names := map[string]bool{}
	for _, sentence := range splitSentences(text) {
		tokens := checkToken.FindAllString(sentence, -1)
		if isHeading(tokens) {
			continue
		}
		for i, raw := range tokens {
			if isName(raw) && (i > 0 || hasInnerCapital(raw)) {
				names[normalToken(raw)] = true
			}
		}
	}
	return names
}

// isHeading recognizes titles such as "What You Will Do", where capital
// letters do not mark names.
func isHeading(tokens []string) bool {
	capitals := 0
	for _, t := range tokens {
		if isName(t) {
			capitals++
		}
	}
	return len(tokens) > 1 && capitals*2 > len(tokens)
}

func tokenSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, raw := range checkToken.FindAllString(text, -1) {
		set[normalToken(raw)] = true
		// "Go-based" also supports "Go", and "CI/CD" is already two tokens.
		for part := range strings.SplitSeq(raw, "-") {
			set[normalToken(part)] = true
		}
	}
	return set
}

func normalToken(s string) string {
	s = strings.ToLower(strings.ReplaceAll(strings.TrimRight(s, ".'’-"), "’", "'"))
	if n, ok := numberWords[s]; ok {
		return n
	}
	return strings.TrimSuffix(s, "'s")
}

func splitSentences(text string) []string {
	var out []string
	for _, s := range sentenceEnd.Split(text, -1) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func isName(s string) bool { return unicode.IsUpper([]rune(s)[0]) || hasInnerCapital(s) }

func hasInnerCapital(s string) bool {
	return strings.ContainsFunc(string([]rune(s)[1:]), unicode.IsUpper)
}
