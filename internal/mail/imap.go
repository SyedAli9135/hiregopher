package mail

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SyedAli9135/hiregopher/internal/job"
)

const (
	mailTimeout = 2 * time.Minute
	lookBack    = 14 * 24 * time.Hour // alerts seen before add nothing new
	maxEmails   = 100
	maxReply    = 1 << 20 // of a reply line; emails have their own limit
)

// Account is a mailbox. Folder should contain job alerts only.
type Account struct {
	Server   string // host and port
	User     string
	Password string
	Folder   string
}

// Result is what a mailbox or a set of files contained.
type Result struct {
	Jobs    []job.Job
	Emails  int
	Ignored int     // from other senders
	Failed  []error // emails from LinkedIn that could not be read
}

// Add reads one email.
func (r *Result) Add(name string, email io.Reader) {
	r.Emails++
	jobs, err := Parse(email)
	switch {
	case errors.Is(err, ErrNotAlert):
		r.Ignored++
	case err != nil:
		r.Failed = append(r.Failed, fmt.Errorf("%s: %w", name, err))
	default:
		r.Jobs = append(r.Jobs, jobs...)
	}
}

// Fetch reads the recent emails in the account's folder. It opens the folder
// with EXAMINE and reads with BODY.PEEK, so nothing in the mailbox changes, and
// emails stay unread.
func Fetch(ctx context.Context, a Account) (Result, error) {
	host, _, err := net.SplitHostPort(a.Server)
	if err != nil {
		return Result{}, fmt.Errorf("mail server: %w", err)
	}
	dialer := tls.Dialer{Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(ctx, "tcp", a.Server)
	if err != nil {
		return Result{}, fmt.Errorf("connect to mail server: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := conn.SetDeadline(time.Now().Add(mailTimeout)); err != nil {
		return Result{}, err
	}
	return fetch(conn, a, time.Now())
}

func fetch(conn io.ReadWriter, a Account, now time.Time) (Result, error) {
	c := &imap{r: bufio.NewReader(conn), w: conn}
	if greeting, err := c.line(); err != nil || !strings.HasPrefix(greeting, "* OK") {
		return Result{}, errors.Join(errors.New("the mail server refused the connection"), err)
	}
	user, err1 := quote(a.User)
	password, err2 := quote(a.Password)
	folder, err3 := quote(a.Folder)
	if err := errors.Join(err1, err2, err3); err != nil {
		return Result{}, err
	}
	// The reply is left out of the error, because it can repeat private data.
	if _, _, err := c.do("LOGIN " + user + " " + password); err != nil {
		return Result{}, errors.New("the mail server rejected the sign-in; check mail.user and the app password")
	}
	if _, _, err := c.do("EXAMINE " + folder); err != nil {
		return Result{}, fmt.Errorf("open mail folder %q: %w", a.Folder, err)
	}
	lines, _, err := c.do("UID SEARCH SINCE " + now.Add(-lookBack).Format("2-Jan-2006"))
	if err != nil {
		return Result{}, fmt.Errorf("search mail: %w", err)
	}
	var ids []string
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "* SEARCH"); ok {
			for _, id := range strings.Fields(rest) {
				if _, err := strconv.ParseUint(id, 10, 32); err == nil {
					ids = append(ids, id)
				}
			}
		}
	}
	ids = ids[max(0, len(ids)-maxEmails):] // the newest are last

	var result Result
	for _, id := range ids {
		_, email, err := c.do("UID FETCH " + id + " (BODY.PEEK[])")
		if err != nil {
			return result, fmt.Errorf("read mail: %w", err)
		}
		if email != nil { // it may have been deleted meanwhile
			result.Add("email "+id, bytes.NewReader(email))
		}
	}
	_, _, _ = c.do("LOGOUT") // everything has been read already
	return result, nil
}

// imap speaks the small part of the protocol (RFC 3501) that is needed here.
type imap struct {
	r    *bufio.Reader
	w    io.Writer
	last int
}

var literal = regexp.MustCompile(`\{(\d+)\}$`)

// do sends a command and returns the lines and the last block of data sent
// back.
func (c *imap) do(command string) (lines []string, data []byte, err error) {
	c.last++
	tag := "a" + strconv.Itoa(c.last)
	if _, err := io.WriteString(c.w, tag+" "+command+"\r\n"); err != nil {
		return nil, nil, err
	}
	for {
		line, err := c.line()
		if err != nil {
			return nil, nil, err
		}
		if status, ok := strings.CutPrefix(line, tag+" "); ok {
			if !strings.HasPrefix(status, "OK") {
				return nil, nil, fmt.Errorf("the mail server answered %q", status)
			}
			return lines, data, nil
		}
		if size := literal.FindStringSubmatch(line); size != nil {
			n, err := strconv.Atoi(size[1])
			if err != nil {
				return nil, nil, err
			}
			kept, err := io.ReadAll(io.LimitReader(c.r, int64(min(n, maxEmail))))
			if err != nil {
				return nil, nil, err
			}
			if _, err := io.CopyN(io.Discard, c.r, int64(n-len(kept))); err != nil {
				return nil, nil, err
			}
			data = kept
		}
		lines = append(lines, line)
	}
}

func (c *imap) line() (string, error) {
	var line []byte
	for {
		part, err := c.r.ReadSlice('\n')
		line = append(line, part...)
		if err == nil {
			return strings.TrimRight(string(line), "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
		if len(line) > maxReply {
			return "", errors.New("the mail server sent a line that is too long")
		}
	}
}

// quote makes a safe argument. A line break could add another command.
func quote(s string) (string, error) {
	for _, r := range s {
		if r < ' ' || r > '~' {
			return "", errors.New("mail settings can only contain plain English letters, digits and symbols")
		}
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`, nil
}
