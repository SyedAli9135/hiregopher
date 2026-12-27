package mail

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

const plainAlert = `Your job alert for go developer
2 new jobs match your preferences.

Senior Go Developer
Example Ltd
Berlin, Germany

This company is actively hiring
View job: https://www.linkedin.com/comm/jobs/view/4000000001?trk=abc

-----------------------------------------

AI Engineer
Sample GmbH
European Union (Remote)
View job: https://www.linkedin.com/comm/jobs/view/4000000002/?trk=abc

See all jobs: https://www.linkedin.com/comm/jobs/search?x=1
`

const htmlAlert = `<html><head><title>Alert</title><style>.a{}</style></head><body><p>Your job alert</p>
<a href="https://www.linkedin.com/comm/jobs/view/4000000001?trk=logo"><img src="x"></a>
<a href="https://www.linkedin.com/comm/jobs/view/4000000001?trk=title">Senior Go &amp; Developer</a><p>Example Ltd · Berlin, Germany</p><p>Actively recruiting</p>
<a href="https://www.linkedin.com/comm/jobs/view/4000000002">AI Engineer</a><p>Sample GmbH · Remote</p>
<a href="https://evil.example/jobs/view/4000000003">Fake</a></body></html>`

func email(from, contentType, encoding, body string) string {
	return fmt.Sprintf("From: %s\r\nSubject: Jobs\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\nContent-Transfer-Encoding: %s\r\n\r\n%s", from, contentType, encoding, body)
}

const sender = "LinkedIn <jobs@linkedin.com>"

func TestParse(t *testing.T) {
	both := "--b\r\nContent-Type: text/plain\r\n\r\nNothing here\r\n--b\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + htmlAlert + "\r\n--b--\r\n"
	for name, tt := range map[string]struct{ message, title string }{
		"plain text": {email(sender, "text/plain", "7bit", plainAlert), "Senior Go Developer"},
		"base64":     {email(sender, "text/plain", "base64", base64.StdEncoding.EncodeToString([]byte(plainAlert))), "Senior Go Developer"},
		"only HTML":  {email(sender, `multipart/alternative; boundary="b"`, "7bit", both), "Senior Go & Developer"},
	} {
		t.Run(name, func(t *testing.T) {
			jobs, err := Parse(strings.NewReader(tt.message))
			if err != nil || len(jobs) != 2 {
				t.Fatalf("Parse() = %+v, %v; want 2 jobs", jobs, err)
			}
			got := jobs[0]
			if got.Title != tt.title || got.Company != "Example Ltd" || got.Location != "Berlin, Germany" ||
				got.URL != "https://www.linkedin.com/jobs/view/4000000001/" || got.Source != job.SourceLinkedIn {
				t.Errorf("first job = %+v", got)
			}
			if jobs[1].Title != "AI Engineer" || jobs[1].Company != "Sample GmbH" {
				t.Errorf("second job = %+v", jobs[1])
			}
			for _, j := range jobs {
				if err := j.Validate(); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	for _, from := range []string{"a@example.com", "LinkedIn <a@notlinkedin.com>", "a@linkedin.com.example.com", `"x@linkedin.com" <a@example.com>`} {
		if _, err := Parse(strings.NewReader(email(from, "text/plain", "7bit", plainAlert))); !errors.Is(err, ErrNotAlert) {
			t.Errorf("sender %s: %v, want ErrNotAlert", from, err)
		}
	}
	if _, err := Parse(strings.NewReader(email(sender, "text/plain", "7bit", "Welcome"))); !errors.Is(err, ErrNoJobs) {
		t.Errorf("no jobs: %v, want ErrNoJobs", err)
	}
	nested := "text/plain"
	body := plainAlert
	for i := range maxDepth + 2 {
		body = fmt.Sprintf("--b%d\r\nContent-Type: %s\r\n\r\n%s\r\n--b%d--\r\n", i, nested, body, i)
		nested = fmt.Sprintf("multipart/mixed; boundary=b%d", i)
	}
	if _, err := Parse(strings.NewReader(email(sender, nested, "7bit", body))); err == nil {
		t.Error("deeply nested parts were accepted")
	}
}

func FuzzParse(f *testing.F) {
	f.Add(email(sender, "text/plain", "7bit", plainAlert))
	f.Add(email(sender, "text/html", "7bit", htmlAlert))
	f.Fuzz(func(t *testing.T, message string) {
		jobs, _ := Parse(strings.NewReader(message))
		for _, j := range jobs {
			if !strings.HasPrefix(j.URL, "https://www.linkedin.com/jobs/view/") {
				t.Errorf("unsafe link %q", j.URL)
			}
		}
	})
}

// serve plays a mail server and returns the commands it received.
func serve(t *testing.T, conn net.Conn, answer func(command string) string) <-chan []string {
	t.Helper()
	received := make(chan []string, 1)
	go func() {
		defer conn.Close()
		var commands []string
		fmt.Fprint(conn, "* OK ready\r\n")
		lines := bufio.NewScanner(conn)
		for lines.Scan() {
			tag, command, _ := strings.Cut(lines.Text(), " ")
			commands = append(commands, command)
			fmt.Fprint(conn, strings.ReplaceAll(answer(command), "TAG", tag))
			if command == "LOGOUT" {
				break
			}
		}
		received <- commands
	}()
	return received
}

func TestFetch(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	alert := email(sender, "text/plain", "7bit", plainAlert)
	received := serve(t, server, func(command string) string {
		switch {
		case strings.HasPrefix(command, "UID SEARCH"):
			return "* SEARCH 7 8 9\r\nTAG OK done\r\n"
		case strings.HasPrefix(command, "UID FETCH 7"):
			return fmt.Sprintf("* 1 FETCH (UID 7 BODY[] {%d}\r\n%s)\r\nTAG OK done\r\n", len(alert), alert)
		case strings.HasPrefix(command, "UID FETCH 8"):
			other := email("a@example.com", "text/plain", "7bit", "TAG OK is only text here")
			return fmt.Sprintf("* 2 FETCH (UID 8 BODY[] {%d}\r\n%s)\r\nTAG OK done\r\n", len(other), other)
		}
		return "TAG OK done\r\n" // email 9 was deleted meanwhile
	})
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	got, err := fetch(client, Account{User: "me", Password: `a"b\c`, Folder: "job alerts"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Jobs) != 2 || got.Emails != 2 || got.Ignored != 1 || len(got.Failed) != 0 {
		t.Errorf("fetch() = %+v", got)
	}
	want := []string{`LOGIN "me" "a\"b\\c"`, `EXAMINE "job alerts"`, "UID SEARCH SINCE 13-Dec-2026",
		"UID FETCH 7 (BODY.PEEK[])", "UID FETCH 8 (BODY.PEEK[])", "UID FETCH 9 (BODY.PEEK[])", "LOGOUT"}
	if commands := <-received; strings.Join(commands, "\n") != strings.Join(want, "\n") {
		t.Errorf("commands:\n%s", strings.Join(commands, "\n"))
	}
}

func TestSignInErrorHidesPassword(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	serve(t, server, func(command string) string { return "TAG NO bad " + command + "\r\n" })
	_, err := fetch(client, Account{User: "me", Password: "secret", Folder: "x"}, time.Now())
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v", err)
	}
	if _, err := quote("x\r\nDELETE everything"); err == nil {
		t.Error("a line break was accepted")
	}
}
