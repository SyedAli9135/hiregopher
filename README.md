# HireGopher

A local-first remote job search assistant written in Go and powered by Claude Code.
It finds jobs, scores them against your resume, drafts tailored applications and
tracks your progress. **You review and submit every application.**

> **Status: early development.** Finding, scoring, drafting and tracking work, in the terminal
> and in a local dashboard. LinkedIn support and automation come next. See [PLAN.md](PLAN.md).

## Try it

```bash
go install ./cmd/hiregopher     # build the program and add it to your Go bin folder
hiregopher init                 # create private folders, settings and database
hiregopher resume my-resume.pdf # create your master resume, then check the result
hiregopher serve                # open the dashboard at http://127.0.0.1:8787
```

Set your target roles, years of experience, country and time zone in
`~/.config/hiregopher/config.json`. Add companies you like to
`companies` by pasting their Greenhouse, Lever or Ashby careers page. Changes work without a restart. If you would move for
a job, add places such as `"United States"` or `"Europe"` to `relocate_to`. Jobs there are shown
only if the post offers help with a visa or moving. In the dashboard, choose
**Get new jobs** and then **Score with Claude**. Run `hiregopher help` for the same actions in
the terminal.

To improve your LinkedIn profile, save it as PDF (**More**, then **Save to PDF**) or download your
data export, and run `hiregopher linkedin <file>`. The suggestions are on the LinkedIn page of the
dashboard. HireGopher never signs in to LinkedIn or changes anything there.

To add jobs from your LinkedIn alert emails, follow [docs/LINKEDIN.md](docs/LINKEDIN.md#job-alerts).

To do the daily work automatically every morning on Linux, run `hiregopher schedule on`. It uses
your Claude plan, up to `max_scores_per_run` jobs a day. `hiregopher backup` saves a copy of your
data, and `hiregopher restore <file>` brings it back.

## Features and plans

- Collect remote jobs from public feeds, company boards and LinkedIn alert emails
- Score each job against your resume, with reasons and gaps
- Tailor resumes and cover letters using only facts from your master resume
- Review, edit, approve and track everything in a local dashboard
- Improve your LinkedIn profile and draft posts, connection notes and replies
- Discover related roles and companies you did not know to search for

## What it will not do

- Submit applications or send messages for you
- Scrape LinkedIn or control your LinkedIn account with a bot
- Invent experience, skills or numbers

## Requirements

- Go 1.27.5 or newer (recent Go versions download it automatically)
- [Claude Code](https://claude.com/claude-code), installed and logged in
- Linux first; other systems may work but are not a goal yet

## Privacy

Your resume, database and tokens stay on your computer, outside this repository.
Text needed for scoring and drafting is sent to Claude through your own Claude Code
login. See [SECURITY.md](SECURITY.md).

## Documentation

| File | Contents |
|---|---|
| [PLAN.md](PLAN.md) | Milestones, tasks and progress |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Components, data model and key decisions |
| [docs/QUALITY.md](docs/QUALITY.md) | Targets, testing and AI evaluation |
| [docs/SOURCES.md](docs/SOURCES.md) | Rules for each job source |
| [docs/decisions](docs/decisions/README.md) | Design decisions and rejected options |
| [docs/LINKEDIN.md](docs/LINKEDIN.md) | What LinkedIn support covers, and its limits |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Development workflow |
| [SECURITY.md](SECURITY.md) | Security and privacy rules |

## License

[MIT](LICENSE)

HireGopher is an independent project. It is not affiliated with LinkedIn, Anthropic,
Google or any job board.
