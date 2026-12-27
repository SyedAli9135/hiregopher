# 0006: Read alert emails over IMAP

**Status:** Accepted, 2026-12-27

## Context
LinkedIn job alerts arrive by email. The app needs to read them every day without asking
the user to sign in again.

## Decision
Use IMAP with an app password, and open one folder that holds only job alerts. Commands
that cannot change the mailbox are used, so emails stay unread. The part of the protocol
that is needed is small, so it uses only the standard library. Saved `.eml` files work
without any mailbox access.

## Rejected options
- **Gmail API with OAuth:** allows read-only access, but reports say that sign-in expires
  after 7 days for a personal app in testing mode. It also works with Gmail only.
- **An IMAP library:** a new dependency for five commands.

## Consequences
It works with most mail providers. An app password can open the whole mailbox, so the
read-only limit is kept by this program, not by the mail provider. The password is stored
in a separate private file, is never logged or backed up, and can be revoked at any time.
