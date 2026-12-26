# 0003: Claude Code for AI work

**Status:** Accepted, 2026-12-26

## Context
Scoring and drafting need a language model. The owner already uses Claude Code.

## Decision
Run `claude -p` with no tools, a time limit and a required JSON format, behind a small
Go interface. A manual test on 2026-12-26 returned valid structured output in about
two seconds.

## Rejected options
- **Claude API:** better for a hosted product, but needs a separate key and billing.
- **Local model:** more private, but needs strong hardware and may score less accurately.
- **Rules only:** cheap and predictable, but cannot judge fit or write documents.

## Consequences
No API key is needed, but every user must have Claude Code installed and logged in, and
the work counts toward their usage. Command options may change, so the app checks them
at startup. Reconsider if other people will use a hosted version.
