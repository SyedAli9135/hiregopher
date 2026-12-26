# Contributing

The project follows [PLAN.md](PLAN.md). Open an issue before starting a large change.

## Workflow

1. Create a short-lived branch such as `feat/remotive-source` or `fix/duplicate-jobs`.
2. Make one focused change with tests.
3. Run the checks below. GitHub also runs lint and vulnerability checks.
4. Update the docs and tick finished tasks in `PLAN.md`.
5. Open a pull request explaining what changed and why.

```bash
gofmt -l .
go vet ./...
go test -race ./...
```

Use commit messages such as `feat: add Remotive source` or `docs: explain setup`.

## Code guidelines

- Changes to prompts or models must include evaluation results. See [docs/QUALITY.md](docs/QUALITY.md).
- New sources must be added to [docs/SOURCES.md](docs/SOURCES.md) first.
- Record important design choices in [docs/decisions](docs/decisions/README.md).
- Prefer the standard library. Explain why any new dependency is needed.
- Pass `context.Context` to network, database and Claude calls, and set timeouts.
- Return errors with useful context, without private data.
- Tests must not call live job sites, LinkedIn, Gmail or Claude. Use saved samples.
- Use invented people and companies in samples, never real personal data.

Changes that add automatic applying, LinkedIn scraping or automated messaging will not
be accepted.
