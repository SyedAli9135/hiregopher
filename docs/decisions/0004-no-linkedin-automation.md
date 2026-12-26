# 0004: No LinkedIn bot

**Status:** Accepted, 2026-12-26

## Context
LinkedIn is important for job searching, but has no open API for job search, applying or
personal messages.

## Decision
Use the official API for sign-in and approved posts, the user's own data export for the
profile, and alert emails for jobs. The user applies and sends messages by hand.

## Rejected options
- **Browser bot or scraping:** risks the user's account and breaks when pages change.
- **Unofficial APIs:** carry the same account risk and need the user's login session.
- **No LinkedIn support:** safe, but misses a major part of the job search.

## Consequences
Some steps stay manual, and alert emails may lack full descriptions. The user's account
is not controlled by a bot.
