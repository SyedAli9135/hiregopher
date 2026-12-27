# HireGopher plan

## Goal

Spend less time searching and rewriting, and more time on good applications.
HireGopher finds suitable remote jobs, explains the match, prepares honest
application documents and tracks the outcome. The user makes every final decision.

## Principles

1. **Human approval.** Nothing is submitted, sent or posted without the user.
2. **Truth only.** Drafts use facts from the master resume. Gaps are shown, not hidden.
3. **Local first.** Personal data stays outside the repository.
4. **Untrusted input.** Job posts and emails are data, never instructions.
5. **Respect the source.** Use public feeds and official APIs within their limits.
6. **Keep it simple.** Prefer the standard library and code that is easy to explain.

## Milestones

Each milestone ends with passing tests, a working demo, updated docs and a review.
It must also meet the targets for its area in [docs/QUALITY.md](docs/QUALITY.md).

### 1. Foundation

- [x] Go module, command-line entry point and configuration
- [x] GitHub checks on every pull request and on `main`: formatting, vet, lint, race tests and vulnerabilities
- [x] Structured logs that never contain private data
- [x] SQLite database with migrations
- [x] Shared source interface
- [x] Remotive, RemoteOK and We Work Remotely sources
- [x] Filters for region, exclusions and obvious mismatches
- [x] Duplicate protection within each source
- [x] Duplicate detection across sources
- [x] Request limits and source credit, following [docs/SOURCES.md](docs/SOURCES.md)
- [x] `init` and `check` commands
- [x] `fetch` and `list` commands

**Done when:** `fetch` saves real jobs, a second run adds no duplicates, and one
failing source does not stop the others.

### Early experiments

Short, throwaway tests of the biggest unknowns. Do them after milestone 1 and before
milestone 4. Record each result in [docs/decisions](docs/decisions/README.md).

| ID | Question | If the answer is no |
|---|---|---|
| E1 | Can the app read only alert emails, with read-only access that keeps working for weeks? | Import saved email files by hand |
| E2 | Do real alert emails reliably contain title, company, location and link? | Use alerts as links only and paste the details |
| E3 | Can a personal developer app sign in and publish one approved post? | Copy the draft and post it by hand |

### 2. AI

- [x] Claude Code runner with no tools, timeouts, usage caps and validated JSON
- [x] Master resume import and validation
- [x] Evaluation set of 30 sample jobs with expected results
- [x] Job scoring with reasons, matching evidence and gaps
- [x] Prompt version and model saved with every result
- [x] Tailored resume, cover letter and application answers
- [x] Checks for changed employers, titles, dates and degrees, and for new numbers or skills
- [x] `resume` and `score` commands
- [x] `draft` command

**Done when:** a real job can be scored and drafted, and tests prove that an invented
employer or number is flagged.

### 3. Dashboard

- [x] Local web server with ranked jobs, search and filters
- [x] Job page with score, evidence, gaps and source link
- [x] Printable resume and cover letter, saved as PDF with selectable text
- [x] Side-by-side draft review and editing
- [x] Approve, skip with a reason, mark applied, and later statuses
- [x] Add a job manually from any site
- [x] Notes, contacts and follow-up dates
- [x] Export all data, and delete a job, a contact or everything

**Done when:** a job can go from new to applied without using the terminal.

### 4. LinkedIn

Details and limits are in [docs/LINKEDIN.md](docs/LINKEDIN.md). Each part ships separately.

#### 4A. Profile and drafts (no API needed)

- [x] Import the user's LinkedIn data export
- [x] Profile review: headline, About, experience and skills, with before and after
- [x] Draft connection notes and recruiter replies for the user to send
- [x] Track recruiters and LinkedIn applications

**Done when:** a real export produces useful profile suggestions based only on real facts.

#### 4B. Job alert emails

- [ ] Connect to the mailbox using the method chosen in experiment E1
- [ ] Turn alert emails into jobs, marked when a description is missing
- [x] Report emails that could not be read instead of ignoring them

The code for the open items is built and tested with sample emails. It still needs a real
mailbox and real alerts.

**Done when:** real alert emails create the right jobs, with no duplicates.

#### 4C. Sign-in and posts

- [ ] Official LinkedIn sign-in, with a clear prompt to reconnect when access expires
- [ ] Draft posts and publish each one only after approval
- [ ] Prevent a retry from publishing the same post twice

**Done when:** one approved test post is published exactly once through the official API.

### 5. Automation

- [x] Scheduled fetching and scoring with usage limits
- [ ] Scheduled checks for new alert emails
- [x] Linux user service
- [x] Follow-up reminders
- [x] Run history and clear error reporting
- [x] Database backup and restore, tested by restoring a real backup
- [x] Automatic cleanup following the data rules in [SECURITY.md](SECURITY.md)

**Done when:** it runs unattended for a week and recovers after a restart.

### 6. Discovery

- [x] Greenhouse, Lever and Ashby company boards (built early, because the feeds had few suitable jobs)
- [ ] Company watch list with suggestions from jobs already found
- [ ] Related roles suggested from the master resume, approved by the user
- [ ] Wildcard jobs outside the usual titles
- [ ] Weekly web search using a skills summary without personal details
- [ ] Skip reasons and applications used to improve scoring

**Done when:** it regularly finds relevant jobs that a title search would miss.

### 7. Release

- [ ] Installation and user guides with screenshots using sample data
- [ ] Optional form-filling guide using Claude in Chrome, with the user submitting
- [ ] Versioned builds and a changelog

**Done when:** a new user can install it and score a first job using only the docs.

## Main risks

| Risk | Response |
|---|---|
| A feed or email layout changes | Separate adapters, saved test samples and clear errors |
| Claude exaggerates experience | Evidence links, automatic checks and human review |
| A job post contains hidden instructions | Claude runs without tools and its output is validated |
| Claude usage grows too quickly | Cheap filters first, then a cap on every run |
| A prompt or model change lowers quality | Evaluation set run before the change is accepted |
| Claude Code changes its options or login | One runner package, a startup check and a replaceable interface |
| Personal data is committed | Data lives outside the repo, with `.gitignore` as backup |
| LinkedIn or Gmail access is limited | Imports and manual entry work without either API |

## Out of scope

- Automatic submission of applications
- LinkedIn scraping, browser bots or automated messages
- Solving CAPTCHAs or avoiding bot detection
- Hosting other people's data
