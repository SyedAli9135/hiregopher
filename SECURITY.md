# Security and privacy

These are the rules the project is built to follow. It is in the planning stage, so
they are requirements, not yet tested guarantees.

## Rules

- Keep resumes, databases, exports, tokens and secrets out of the repository.
- Treat job posts, emails and web pages as untrusted data.
- Run Claude without tools when it reads job text or personal data.
- Validate Claude's output before saving it, and escape all content shown in the dashboard.
- Listen on localhost only, and protect every action from cross-site requests.
- Request the smallest permissions available, and never log tokens or resume text.
- Require approval before publishing anything.

## What leaves the computer

| Destination | Data |
|---|---|
| Claude | Resume, profile, job or message text needed for the requested task |
| Job sources | Normal web requests, without resume data |
| Web search | Skills summary without name or contact details |
| LinkedIn | Sign-in, and posts the user has approved |
| Your mail server | Sign-in and requests that only read the alert folder, if enabled |

## Data lifecycle

| Data | Kept | Removed |
|---|---|---|
| Jobs never applied to | Full text for 90 days by default | By `hiregopher run`: text is deleted; the link stays to prevent duplicates |
| Applications and drafts | Until the user deletes them | With the job |
| Recruiter contacts and drafted messages | Until the user deletes them; received messages are not stored | Individually, or with everything |
| Alert emails | Not stored; only the job details are kept | Not applicable |
| LinkedIn export | Only the imported fields | When the user deletes the profile |
| Mail app password | In its own private file, never in backups | When the user deletes the file |
| Tokens | Until disconnected or expired | On disconnect |
| Logs and run history | 30 days by default | Automatically |

- The user can export everything in a readable format, or delete everything, from the dashboard.
- Backups contain private data, so they use the same file permissions. They never include
  tokens. Deleting data does not change old backups, and the app must say so.
- Text already sent to Claude or published on LinkedIn follows those services' own policies.

## Reporting a problem

Use **Report a vulnerability** on the repository's Security tab if it is available.
Otherwise open an issue asking for a private contact, without including the details.
Never include real resumes, tokens or personal data.
