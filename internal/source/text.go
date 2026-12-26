package source

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// htmlToText keeps the readable text of an HTML description. Scripts, links
// and formatting are dropped.
func htmlToText(s string) string {
	var out strings.Builder
	hidden := 0 // greater than zero inside <script> or <style>
	tokens := html.NewTokenizer(strings.NewReader(s))
	for {
		switch tokens.Next() {
		case html.ErrorToken: // end of the text
			return cleanLines(out.String())
		case html.TextToken:
			if hidden == 0 {
				out.Write(tokens.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			switch name, _ := tokens.TagName(); string(name) {
			case "script", "style":
				hidden++
			case "li":
				out.WriteString("\n- ")
			case "p", "div", "br", "ul", "ol", "h1", "h2", "h3", "h4", "h5", "h6", "tr":
				out.WriteString("\n")
			}
		case html.EndTagToken:
			switch name, _ := tokens.TagName(); string(name) {
			case "script", "style":
				hidden = max(0, hidden-1)
			case "p", "div", "ul", "ol", "h1", "h2", "h3", "h4", "h5", "h6":
				out.WriteString("\n")
			}
		}
	}
}

// cleanLines tidies each line and removes empty ones.
func cleanLines(s string) string {
	var lines []string
	for line := range strings.SplitSeq(s, "\n") {
		if line = cleanLine(line); line != "" && line != "-" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// cleanLine returns s as one tidy line. It removes invisible characters, which
// could change the terminal or hide text from the reader.
func cleanLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.In(r, unicode.Cc, unicode.Cf) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// fixEncoding repairs text that was encoded as UTF-8 twice, which turns ’ into
// "â" and two invisible characters. Correct text is returned unchanged.
func fixEncoding(s string) string {
	var out strings.Builder
	var run []byte // consecutive characters that may be raw UTF-8 bytes
	flush := func() {
		if utf8.Valid(run) {
			out.Write(run)
		} else {
			for _, b := range run {
				out.WriteRune(rune(b))
			}
		}
		run = run[:0]
	}
	for _, r := range s {
		if r >= 0x80 && r <= 0xFF {
			run = append(run, byte(r))
			continue
		}
		flush()
		out.WriteRune(r)
	}
	flush()
	return out.String()
}
