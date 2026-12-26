# HireGopher

A local-first remote job search assistant written in Go and powered by Claude Code.
It finds jobs, scores them against your resume, drafts tailored applications and
tracks your progress. **You review and submit every application.**

> **Status: early development.** It can collect jobs, score them against your resume and draft
> tailored applications. The dashboard is next.
> See [PLAN.md](PLAN.md).

## Try it

```bash
go run ./cmd/hiregopher init    # create private folders, settings and database
go run ./cmd/hiregopher check   # check that everything is ready
go run ./cmd/hiregopher fetch   # get new jobs
go run ./cmd/hiregopher resume my-resume.pdf   # create your master resume
go run ./cmd/hiregopher score   # ask Claude how well the best jobs match
go run ./cmd/hiregopher list    # show the best jobs first
go run ./cmd/hiregopher draft 12   # prepare an application for job 12
```

## Planned features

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
