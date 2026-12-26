# Architecture

This describes the intended design. Update it when the code changes.

```text
Job feeds, company boards, alert emails, manual entry
                        |
                        v
              sources -> filters
                        |
                        v
SQLite <--> application service <--> local dashboard <--> user
                        |
                        v
                 Claude Code (no tools)
```

HireGopher is one Go program. It fetches and filters jobs itself, and starts Claude
Code only for work that needs judgment.

## Packages

| Package | Responsibility |
|---|---|
| `cmd/hiregopher` | Commands and startup |
| `internal/config` | Settings and file locations |
| `internal/job` | Core types, filters and status rules |
| `internal/source` | One adapter per job source |
| `internal/store` | SQLite queries and migrations |
| `internal/ai` | Claude Code runner, prompts and output checks |
| `internal/resume` | Master resume, fact checks and PDF export |
| `internal/linkedin` | Data import, sign-in and approved posts |
| `internal/mail` | Read-only access to job alert emails |
| `internal/web` | Dashboard |

Packages are added when their milestone starts, not before.

## Job status

```text
new -> scored -> drafted -> approved -> applied -> interview -> offer
```

A job can be skipped before it is applied to, and rejected after. **Approved** means
the documents are ready. It does not mean the application was submitted.

## Data model

| Table | Purpose |
|---|---|
| `jobs` | Posting, source, link, description and status |
| `scores` | Score, reasons, evidence, gaps, prompt version and model |
| `drafts` | Versions of resumes, cover letters and answers |
| `events` | Status changes, notes and skip reasons |
| `contacts` | Recruiters and other people linked to jobs |
| `companies` | Watch list and job board details |
| `posts` | LinkedIn drafts, approval and publishing result |
| `runs` | Background work, usage and errors |

## File locations

| Data | Default location |
|---|---|
| Settings and tokens | `~/.config/hiregopher` |
| Database, master resume and exports | `~/.local/share/hiregopher` |

Folders are readable only by the user (`0700`), as are private files (`0600`).

## Failure handling

- Each source runs separately, so one failure does not stop the others.
- Database changes use transactions, so a crash cannot leave half-saved work.
- Interrupted work is marked as failed at the next start and can be run again safely.
- A failed source is tried again on a later run, within its request limit. If the server
  was never reached, it can be tried again at once.
- Publishing is never retried automatically when the result is unknown. The user checks first.

## Key decisions

The reasons and rejected options are in [decisions](decisions/README.md).


- **Claude Code instead of the API:** personal use works through the existing login.
  Calls go through one interface so this can change later.
- **No Claude tools for job text:** a malicious post cannot make Claude run commands or
  read files. Weekly discovery is separate and gets web search only.
- **SQLite:** one local file, with no server to manage.
- **Server-rendered pages:** Go templates and little JavaScript.
- **Localhost only:** the dashboard also checks the request host and origin, so other
  websites cannot trigger actions.
